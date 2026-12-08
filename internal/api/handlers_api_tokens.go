package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/scopes"
)

// Personal access tokens let a platform administrator drive iamctl from their
// own machine with the same rights as their browser session.

func (s *Server) listMyAPITokens(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	items, err := s.store.ListAPITokens(r.Context(), user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Names for the scope column, like GitHub's "repository access".
	names := map[uuid.UUID]string{}
	if platforms, err := s.store.ListPlatforms(r.Context()); err == nil {
		for _, p := range platforms {
			names[p.ID] = p.Name
		}
	}
	for i := range items {
		for _, pid := range items[i].PlatformIDs {
			if name, ok := names[pid]; ok {
				items[i].PlatformNames = append(items[i].PlatformNames, name)
			}
		}
	}
	writeItems(w, items, len(items))
}

func (s *Server) createMyAPIToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	var in struct {
		Name              string                   `json:"name"`
		ExpiresInDays     int                      `json:"expires_in_days"`
		PlatformIDs       []uuid.UUID              `json:"platform_ids"`
		Scopes            []string                 `json:"scopes"`
		IntegrationGrants []model.IntegrationGrant `json:"integration_grants"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "name is required")
		return
	}
	if len(in.Name) > 100 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "name must be at most 100 characters")
		return
	}
	if in.ExpiresInDays < 0 || in.ExpiresInDays > 3650 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "expires_in_days must be 0 (never) or 1..3650")
		return
	}
	var ttl time.Duration
	if in.ExpiresInDays > 0 {
		ttl = time.Duration(in.ExpiresInDays) * 24 * time.Hour
	}

	// Resolve and validate the fine-grained permission set.
	caller := authn.IdentityFrom(r.Context())
	// What can this owner actually exercise? admin:* needs a global admin;
	// platform:* needs at least one administered platform (global admins count).
	hasPlatform := caller.GlobalAdmin
	if !hasPlatform {
		if admins, err := s.store.ListAdminPlatforms(r.Context(), user.ID); err == nil && len(admins) > 0 {
			hasPlatform = true
		}
	}
	if len(in.Scopes) == 0 {
		if caller.TokenID != "" && !scopes.IsFull(caller.Scopes) {
			// A token minting a child inherits its own scopes, never a wider
			// default it does not hold.
			in.Scopes = append([]string{}, caller.Scopes...)
		} else {
			// Sensible default: read everywhere they can, plus managing tokens,
			// trimmed to the capabilities the owner actually holds.
			for _, s := range scopes.DefaultNew() {
				if strings.HasPrefix(s, "admin:") && !caller.GlobalAdmin {
					continue
				}
				if strings.HasPrefix(s, "platform:") && !hasPlatform {
					continue
				}
				in.Scopes = append(in.Scopes, s)
			}
		}
	}
	cleaned, dropped := scopes.Normalize(in.Scopes)
	if dropped {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "unknown scope; allowed: "+strings.Join(scopes.All, ", "))
		return
	}
	if len(cleaned) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "select at least one scope")
		return
	}
	in.Scopes = cleaned

	// admin:* is a global capability: the owner must be a global administrator,
	// and the token must not be pinned to specific platforms.
	if scopes.HasGroup(in.Scopes, "admin") {
		if !caller.GlobalAdmin {
			writeError(w, http.StatusUnprocessableEntity, "scope_not_allowed", "admin scopes require a global administrator")
			return
		}
		if len(in.PlatformIDs) > 0 {
			writeError(w, http.StatusUnprocessableEntity, "scope_not_allowed",
				"admin scopes cannot be combined with a platform restriction")
			return
		}
	}
	// platform:* requires the person to administer at least one platform (or be
	// a global administrator).
	if scopes.HasGroup(in.Scopes, "platform") && !caller.GlobalAdmin {
		admins, err := s.store.ListAdminPlatforms(r.Context(), user.ID)
		if err != nil || len(admins) == 0 {
			writeError(w, http.StatusUnprocessableEntity, "scope_not_allowed", "platform scopes require a platform administrator")
			return
		}
	}
	// A personal token may only mint a child no wider than itself: same or
	// narrower scopes, same or narrower platform scope, never longer-lived.
	if caller.TokenID != "" && !scopes.IsSubset(caller.Scopes, in.Scopes) {
		writeError(w, http.StatusForbidden, "forbidden", "a personal token can only grant scopes it already holds")
		return
	}
	if len(caller.TokenPlatforms) > 0 {
		allowed := map[string]bool{}
		for _, id := range caller.TokenPlatforms {
			allowed[id] = true
		}
		if len(in.PlatformIDs) == 0 {
			for _, id := range caller.TokenPlatforms {
				pid, err := uuid.Parse(id)
				if err != nil {
					continue
				}
				in.PlatformIDs = append(in.PlatformIDs, pid)
			}
		}
		for _, pid := range in.PlatformIDs {
			if !allowed[pid.String()] {
				writeError(w, http.StatusForbidden, "forbidden",
					"a platform-scoped token can only mint tokens for its own platforms")
				return
			}
		}
		if caller.TokenExpiresAt != nil {
			if ttl == 0 || time.Now().Add(ttl).After(*caller.TokenExpiresAt) {
				ttl = time.Until(*caller.TokenExpiresAt)
				if ttl <= 0 {
					writeError(w, http.StatusForbidden, "forbidden", "the calling token has expired")
					return
				}
			}
		}
	}
	grants, err := s.normalizeTokenGrants(r, in.IntegrationGrants, caller)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	token, secret, err := s.store.CreateAPIToken(r.Context(), user.ID, in.Name, ttl, in.PlatformIDs, in.Scopes, grants, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":  token,
		"secret": secret,
		"usage":  `export IAM_TOKEN=<secret> IAM_BASE=https://iam.example.com && iamctl whoami`,
	})
}

func (s *Server) deleteMyAPIToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteAPIToken(r.Context(), user.ID, id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// renameMyAPIToken is the GitHub "note" edit.
func (s *Server) renameMyAPIToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" || len(in.Name) > 100 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "name must be 1..100 characters")
		return
	}
	out, err := s.store.RenameAPIToken(r.Context(), user.ID, id, in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// regenerateMyAPIToken replaces the secret; the old one dies immediately.
func (s *Server) regenerateMyAPIToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	token, secret, err := s.store.RegenerateAPIToken(r.Context(), user.ID, id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "secret": secret})
}
