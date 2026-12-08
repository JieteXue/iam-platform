package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

func (s *Server) listMyGroups(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListUserGroupsPage(r.Context(), user.ID, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

type myPlatform struct {
	ID    uuid.UUID                `json:"id"`
	Code  string                   `json:"code"`
	Name  string                   `json:"name"`
	Roles []model.UserPlatformRole `json:"roles"`
}

func (s *Server) listMyMemberships(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	rows, err := s.store.UserPlatformRoles(r.Context(), user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	byID := map[uuid.UUID]*myPlatform{}
	order := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		p, exists := byID[row.PlatformID]
		if !exists {
			p = &myPlatform{ID: row.PlatformID, Code: row.PlatformCode, Name: row.PlatformName, Roles: []model.UserPlatformRole{}}
			byID[row.PlatformID] = p
			order = append(order, row.PlatformID)
		}
		p.Roles = append(p.Roles, row)
	}
	identity := authn.IdentityFrom(r.Context())
	out := make([]*myPlatform, 0, len(order))
	for _, id := range order {
		// A platform-scoped token describes only its own platforms.
		if !tokenAllowsPlatform(identity, id) {
			continue
		}
		out = append(out, byID[id])
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": user.ID, "platforms": out})
}

// tokenAllowsPlatformCode rejects a platform-scoped token asking about another
// platform by code (the /me self-views take a code, not an id).
func (s *Server) tokenAllowsPlatformCode(w http.ResponseWriter, r *http.Request, code string) bool {
	identity := authn.IdentityFrom(r.Context())
	if len(identity.TokenPlatforms) == 0 {
		return true
	}
	platform, err := s.store.GetPlatformByCode(r.Context(), code)
	if err != nil {
		return true // unknown platform falls through to the normal empty answer
	}
	if tokenAllowsPlatform(identity, platform.ID) {
		return true
	}
	writeError(w, http.StatusForbidden, "forbidden", "this token is limited to other platforms")
	return false
}

func (s *Server) myPlatformParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "platform query parameter is required")
		return "", false
	}
	return platform, true
}

func (s *Server) listMyRoles(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	platform, ok := s.myPlatformParam(w, r)
	if !ok {
		return
	}
	if !s.tokenAllowsPlatformCode(w, r, platform) {
		return
	}
	items, err := s.store.EffectiveRoles(r.Context(), user.ID, platform)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": user.ID, "platform": platform, "items": items, "total": len(items)})
}

func (s *Server) listMyPermissions(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	platform, ok := s.myPlatformParam(w, r)
	if !ok {
		return
	}
	if !s.tokenAllowsPlatformCode(w, r, platform) {
		return
	}
	items, err := s.store.EffectivePermissions(r.Context(), user.ID, platform)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": user.ID, "platform": platform, "items": items, "total": len(items)})
}

// myAuthorizationSources answers "why am I (not) allowed" for the caller.
func (s *Server) myAuthorizationSources(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	permission := strings.TrimSpace(r.URL.Query().Get("permission"))
	if platform == "" || permission == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "platform and permission query parameters are required")
		return
	}
	if !s.tokenAllowsPlatformCode(w, r, platform) {
		return
	}
	decision, err := s.decide(r.Context(), model.CheckRequest{
		UserID:   user.ID,
		Platform: platform,
		Resource: model.CheckResource{
			Type: r.URL.Query().Get("resource_type"),
			ID:   r.URL.Query().Get("resource_id"),
		},
		Action: permission,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, decision)
}

// resolveIdentity lets a service client map an OIDC identity to an IAM user
// without touching the admin user directory.
type resolveIdentityRequest struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}

func (s *Server) resolveIdentity(w http.ResponseWriter, r *http.Request) {
	var in resolveIdentityRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Issuer = strings.TrimSpace(in.Issuer)
	in.Subject = strings.TrimSpace(in.Subject)
	if in.Issuer == "" || in.Subject == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "issuer and subject are required")
		return
	}
	u, err := s.store.GetUserByIdentity(r.Context(), in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "no IAM user mapped to this identity")
			return
		}
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":      u.ID,
		"username":     u.Username,
		"display_name": u.DisplayName,
		"status":       u.Status,
	})
}

// registrationInfo is the anonymous bootstrap for the auth portal: it tells the
// UI whether self-registration is open, which email domains are allowed and
// where the Keycloak registration page lives.
func (s *Server) registrationInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":                  s.registration.Mode,
		"registration_enabled":  s.registration.Mode != "closed",
		"allowed_email_domains": s.registration.AllowedEmailDomains,
		"require_employee_id":   s.registration.RequireEmployeeID,
		"registration_url":      s.registrationURL(),
		"login_url":             s.loginURL(),
		"account_url":           s.accountURL(),
		"issuer":                s.oidcIssuer,
	})
}

// lookupDirectoryUser is the co-creator picker's exact-match lookup. It never
// lists or prefix-searches the directory: the caller must already know the
// username, and only the fields the drawer needs are returned.
func (s *Server) lookupDirectoryUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireActiveCaller(w, r); !ok {
		return
	}
	username := strings.TrimSpace(chi.URLParam(r, "username"))
	if username == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "username is required")
		return
	}
	u, err := s.store.FindUserByUsername(r.Context(), username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "user not found")
			return
		}
		s.fail(w, r, err)
		return
	}
	if u.Status != "active" {
		writeError(w, http.StatusNotFound, "not_found", "user not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":      u.ID,
		"username":     u.Username,
		"display_name": u.DisplayName,
		"status":       u.Status,
	})
}
