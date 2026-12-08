package api

import (
	"net/http"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) listMyPlatforms(w http.ResponseWriter, r *http.Request) {
	identity := authn.IdentityFrom(r.Context())
	if identity.GlobalAdmin {
		items, err := s.store.ListPlatforms(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items), "global_admin": true})
		return
	}
	res, err := s.provisionCaller(r)
	if err != nil {
		s.writeProvisionError(w, err)
		return
	}
	user := res.User
	if user.Status == "pending" {
		writeJSON(w, http.StatusOK, map[string]any{
			"items": []any{}, "global_admin": false, "status": "pending", "pending": true,
			"user": user, "invites_applied": res.InvitesApplied,
		})
		return
	}
	if user.Status != "active" {
		writeError(w, http.StatusForbidden, "user_disabled", "account is disabled")
		return
	}
	items, err := s.store.ListAdminPlatforms(r.Context(), user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// A fine-grained token only sees the platforms it was minted for.
	if len(identity.TokenPlatforms) > 0 {
		filtered := make([]model.Platform, 0, len(items))
		for _, p := range items {
			if tokenAllowsPlatform(identity, p.ID) {
				filtered = append(filtered, p)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": len(items), "global_admin": false, "status": user.Status, "pending": false,
		"user": user, "invites_applied": res.InvitesApplied,
	})
}
