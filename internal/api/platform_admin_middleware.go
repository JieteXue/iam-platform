package api

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

type platformAdminCtxKey int

const platformAdminUserKey platformAdminCtxKey = iota

func (s *Server) requirePlatformAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		platformID, err := uuid.Parse(chi.URLParam(r, "platformId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_id", "platformId must be a UUID")
			return
		}
		identity := authn.IdentityFrom(r.Context())
		// The token's platform scope applies even to a global administrator: a
		// platform-restricted token must never act outside its platforms.
		if !tokenAllowsPlatform(identity, platformID) {
			writeError(w, http.StatusForbidden, "forbidden", "this token is limited to other platforms")
			return
		}
		if identity.GlobalAdmin {
			next.ServeHTTP(w, r)
			return
		}
		user, ok := s.requireActiveCaller(w, r)
		if !ok {
			return
		}
		ok, err = s.store.IsPlatformSuperAdmin(r.Context(), user.ID, platformID)
		if err != nil {
			writeError(w, http.StatusForbidden, "forbidden", "cannot verify platform owner")
			return
		}
		if !ok {
			writeError(w, http.StatusForbidden, "forbidden", "platform super administrator required")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), platformAdminUserKey, user.ID)))
	})
}

func platformIDFromPath(r *http.Request) uuid.UUID {
	return uuid.MustParse(chi.URLParam(r, "platformId"))
}

func (s *Server) platformGroupFor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	groupID, ok := pathUUID(w, r, "groupId")
	if !ok {
		return uuid.Nil, false
	}
	ok, err := s.store.GroupBelongsToPlatform(r.Context(), groupID, platformIDFromPath(r))
	if err != nil || !ok {
		writeError(w, http.StatusForbidden, "forbidden", "group does not belong to this platform")
		return uuid.Nil, false
	}
	return groupID, true
}

// platformUserOption is what a platform administrator may see when picking
// people: an identity handle, never the mailbox, staff id or login history.
type platformUserOption struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Status      string    `json:"status"`
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }

// tokenAllowsPlatform enforces a fine-grained token's platform scope. Browser
// sessions carry no scope, so they are unrestricted.
func tokenAllowsPlatform(identity authn.Identity, platformID uuid.UUID) bool {
	if len(identity.TokenPlatforms) == 0 {
		return true
	}
	for _, scoped := range identity.TokenPlatforms {
		if scoped == platformID.String() {
			return true
		}
	}
	return false
}
