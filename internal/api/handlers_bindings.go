package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) listGroupBindings(w http.ResponseWriter, r *http.Request) {
	groupID, err := queryUUID(r, "group_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "group_id must be a UUID")
		return
	}
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	items, err := s.store.ListGroupBindings(r.Context(), groupID, platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createGroupBinding(w http.ResponseWriter, r *http.Request) {
	var in model.CreateGroupBindingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.GroupID == uuid.Nil || in.PlatformID == uuid.Nil || in.RoleID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "group_id, platform_id and role_id are required")
		return
	}
	out, err := s.store.CreateGroupBinding(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) revokeGroupBinding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.RevokeGroupBinding(r.Context(), id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listUserBindings(w http.ResponseWriter, r *http.Request) {
	userID, err := queryUUID(r, "user_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "user_id must be a UUID")
		return
	}
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	items, err := s.store.ListUserBindings(r.Context(), userID, platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createUserBinding(w http.ResponseWriter, r *http.Request) {
	var in model.CreateUserBindingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.UserID == uuid.Nil || in.PlatformID == uuid.Nil || in.RoleID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "user_id, platform_id and role_id are required")
		return
	}
	out, err := s.store.CreateUserBinding(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) revokeUserBinding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.RevokeUserBinding(r.Context(), id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) effectiveRoles(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	platform := r.URL.Query().Get("platform")
	all, _ := authn.AllowedPlatforms(r.Context())
	if platform != "" {
		if !s.allowPlatform(w, r, platform) {
			return
		}
	} else if !all {
		writeError(w, http.StatusForbidden, "forbidden", "platform query parameter is required for service clients")
		return
	}
	items, err := s.store.EffectiveRoles(r.Context(), userID, platform)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": userID, "platform": platform, "items": items, "total": len(items)})
}

func (s *Server) effectivePermissions(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	platform := r.URL.Query().Get("platform")
	if platform == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "platform query parameter is required")
		return
	}
	if !s.allowPlatform(w, r, platform) {
		return
	}
	items, err := s.store.EffectivePermissions(r.Context(), userID, platform)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": userID, "platform": platform, "items": items, "total": len(items)})
}

func (s *Server) authorizationSources(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	platform := r.URL.Query().Get("platform")
	permission := r.URL.Query().Get("permission")
	if platform == "" || permission == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "platform and permission query parameters are required")
		return
	}
	if !s.allowPlatform(w, r, platform) {
		return
	}
	req := model.CheckRequest{
		UserID:   userID,
		Platform: platform,
		Resource: model.CheckResource{
			Type: r.URL.Query().Get("resource_type"),
			ID:   r.URL.Query().Get("resource_id"),
		},
		Action: permission,
	}
	decision, err := s.decide(r.Context(), req)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	metrics.IncAuthorization(decision.Allowed)
	writeJSON(w, http.StatusOK, decision)
}
