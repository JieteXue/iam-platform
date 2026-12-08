package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/scim"
	"github.com/JieteXue/iam-platform/internal/store"
)

// The SCIM 2.0 surface is a thin translation layer:
//
//	HTTP (handlers_scim*.go)  →  scim.Service (protocol rules, mapping)
//	                         →  scimStore   (owner of *store.Store)
//
// Keep protocol rules in internal/scim so they can be tested with a fake store.
// This file holds the assembly: service wiring, metadata endpoints, protocol
// helpers, the store adapter's shared fields and the mapping/ID helpers. User
// endpoints live in handlers_scim_users.go, group endpoints in
// handlers_scim_groups.go.

func (s *Server) scimService() *scim.Service {
	return scim.NewService(&scimStore{st: s.store})
}

// --- metadata ---------------------------------------------------------------

func (s *Server) scimServiceProviderConfig(w http.ResponseWriter, _ *http.Request) {
	writeSCIM(w, http.StatusOK, scim.ServiceProviderConfigDocument())
}

func (s *Server) scimResourceTypes(w http.ResponseWriter, _ *http.Request) {
	writeSCIM(w, http.StatusOK, scim.ResourceTypesDocument(scim.BasePath))
}

func (s *Server) scimSchemas(w http.ResponseWriter, _ *http.Request) {
	writeSCIM(w, http.StatusOK, scim.SchemasDocument(scim.BasePath))
}

// --- protocol helpers -------------------------------------------------------

func scimListRequest(r *http.Request) (scim.ListRequest, error) {
	q := r.URL.Query()
	req := scim.ListRequest{StartIndex: 1, Count: 100}
	if raw := strings.TrimSpace(q.Get("startIndex")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return req, scim.BadRequest("startIndex must be a positive integer")
		}
		req.StartIndex = v
	}
	if raw := strings.TrimSpace(q.Get("count")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return req, scim.BadRequest("count must be a non-negative integer")
		}
		if v > scimMaxPage {
			v = scimMaxPage // clamp: RFC 7644 allows returning fewer results than requested
		}
		req.Count = v
	}
	f, err := scim.ParseFilter(q.Get("filter"))
	if err != nil {
		return req, err
	}
	req.Filter = f
	return req, nil
}

func writeSCIM(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", scim.MediaType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeSCIMError(w http.ResponseWriter, err error) {
	var se *scim.Error
	if errors.As(err, &se) {
		writeSCIM(w, se.Status, se)
		return
	}
	log.Printf("scim error: %v", err)
	writeSCIM(w, http.StatusInternalServerError, scim.NewError(http.StatusInternalServerError, "", "internal server error"))
}

func decodeSCIM(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		writeSCIMError(w, scim.BadRequest("request body must be valid SCIM JSON"))
		return false
	}
	return true
}

// --- PostgreSQL adapter -----------------------------------------------------

// scimStore adapts *store.Store to the SCIM persistence contract.
type scimStore struct {
	st *store.Store
}

const scimMaxPage = 200
const scimMaxScan = 10 // pages of 200 while resolving an equality filter

func (a *scimStore) actor(ctx context.Context) string { return authn.Actor(ctx) }

func asSCIMError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		return scim.NotFound("resource not found")
	case errors.Is(err, store.ErrConflict):
		return scim.Conflict(strings.TrimPrefix(err.Error(), "conflict: "))
	case errors.Is(err, store.ErrValidation):
		return scim.BadRequest(strings.TrimPrefix(err.Error(), "validation failed: "))
	default:
		return err
	}
}

// scimGroupAny loads a group for the SCIM surface. SCIM is a global directory
// integration, so platform-owned groups are invisible: they answer 404 with the
// exact body of a missing resource, leaving no existence oracle.
func (a *scimStore) scimGroupAny(ctx context.Context, id string) (model.Group, error) {
	gid, err := parseSCIMID(id)
	if err != nil {
		return model.Group{}, err
	}
	g, err := a.st.GetGroup(ctx, gid)
	if err != nil {
		return model.Group{}, asSCIMError(err)
	}
	if g.GroupType != scimGroupTypeGlobal || g.Status == "deleted" {
		return model.Group{}, scim.NotFound("resource not found")
	}
	return g, nil
}

// scimGroup is scimGroupAny restricted to live groups: reads, renames and
// membership changes must not touch a group SCIM has already deactivated.
func (a *scimStore) scimGroup(ctx context.Context, id string) (model.Group, error) {
	g, err := a.scimGroupAny(ctx, id)
	if err != nil {
		return model.Group{}, err
	}
	if g.Status != "active" {
		return model.Group{}, scim.NotFound("resource not found")
	}
	return g, nil
}

func (a *scimStore) allMembers(ctx context.Context, groupID uuid.UUID) ([]scim.MemberRecord, error) {
	out := make([]scim.MemberRecord, 0, 16)
	for page := 0; page < scimMaxScan; page++ {
		members, total, err := a.st.ListGroupMembers(ctx, groupID, "", scimMaxPage, page*scimMaxPage)
		if err != nil {
			return nil, asSCIMError(err)
		}
		for _, m := range members {
			out = append(out, scim.MemberRecord{
				UserID: m.UserID.String(), UserName: m.Username, DisplayName: m.DisplayName,
			})
		}
		if len(members) < scimMaxPage || (page+1)*scimMaxPage >= total {
			break
		}
	}
	return out, nil
}

// scimGroupTypeGlobal is the only group kind SCIM exposes: SCIM is wired to the
// external directory, and platform-owned groups are managed inside a platform.
const scimGroupTypeGlobal = "GLOBAL"

// --- mapping helpers --------------------------------------------------------

func parseSCIMID(id string) (uuid.UUID, error) {
	uid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return uuid.Nil, scim.BadRequest("id must be a UUID")
	}
	return uid, nil
}

func toSCIMUser(u model.User) scim.UserRecord {
	return scim.UserRecord{
		ID: u.ID.String(), UserName: u.Username, DisplayName: u.DisplayName,
		Email: u.Email, Active: u.Status == "active",
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

func userRecords(users []model.User) []scim.UserRecord {
	out := make([]scim.UserRecord, 0, len(users))
	for _, u := range users {
		out = append(out, toSCIMUser(u))
	}
	return out
}

func toSCIMGroup(g model.Group) scim.GroupRecord {
	return scim.GroupRecord{
		ID: g.ID.String(), DisplayName: g.Name, Code: g.Code,
		Active: g.Status == "active", CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

func groupRecords(groups []model.Group) []scim.GroupRecord {
	out := make([]scim.GroupRecord, 0, len(groups))
	for _, g := range groups {
		out = append(out, toSCIMGroup(g))
	}
	return out
}

// scimGroupCode derives a stable, URL-safe IAM group code from a display name.
func scimGroupCode(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case r > 127:
			// Non-ASCII names keep their code from the random suffix only.
			dash = true
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
		if b.Len() >= 80 {
			break
		}
	}
	code := strings.Trim(b.String(), "-")
	if code == "" {
		code = "scim-group-" + randomSuffix(4)
	}
	return code
}

func randomSuffix(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "x"
	}
	return hex.EncodeToString(buf)
}
