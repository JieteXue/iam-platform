package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

func (s *Server) platformAdminListUsers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		writeError(w, http.StatusUnprocessableEntity, "query_too_short", "search for at least two characters")
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListUsers(r.Context(), q, "active", limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	trimmed := make([]platformUserOption, 0, len(items))
	for _, u := range items {
		trimmed = append(trimmed, platformUserOption{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Status: u.Status})
	}
	writePage(w, trimmed, total, limit, offset)
}

func (s *Server) platformAdminListBindings(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	items, err := s.store.ListGroupBindings(r.Context(), nil, &platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// roleIsSuperAdmin reports whether a role is the platform's super-admin role.
func (s *Server) roleIsSuperAdmin(r *http.Request, roleID, platformID uuid.UUID) (bool, error) {
	role, err := s.store.GetRole(r.Context(), roleID)
	if err != nil {
		return false, nil // the store rejects a foreign or missing role
	}
	return role.IsSuperAdmin && role.PlatformID == platformID, nil
}

type platformBindingRequest struct {
	GroupID   uuid.UUID  `json:"group_id"`
	RoleID    uuid.UUID  `json:"role_id"`
	ScopeType string     `json:"scope_type"`
	ScopeID   *uuid.UUID `json:"scope_id"`
}

func (s *Server) platformAdminCreateBinding(w http.ResponseWriter, r *http.Request) {
	var in platformBindingRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	platformID := platformIDFromPath(r)
	ok, err := s.store.GroupBelongsToPlatform(r.Context(), in.GroupID, platformID)
	if err != nil || !ok {
		writeError(w, http.StatusForbidden, "forbidden", "group does not belong to this platform")
		return
	}
	// The platform's super-admin role may only be granted by the primary owner,
	// otherwise any appointed administrator could mint a peer (or themselves).
	if ok, err := s.roleIsSuperAdmin(r, in.RoleID, platformID); err != nil {
		s.fail(w, r, err)
		return
	} else if ok && !authn.IdentityFrom(r.Context()).GlobalAdmin {
		if _, ok := s.requirePrimaryOwner(w, r, platformID); !ok {
			return
		}
	}
	out, err := s.store.CreateGroupBinding(r.Context(), model.CreateGroupBindingInput{
		GroupID: in.GroupID, PlatformID: platformID, RoleID: in.RoleID,
		Scope: model.Scope{Type: in.ScopeType, ID: in.ScopeID},
	}, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

type platformUserBindingsRequest struct {
	UserIDs   []uuid.UUID `json:"user_ids"`
	RoleID    uuid.UUID   `json:"role_id"`
	ScopeType string      `json:"scope_type"`
	ScopeID   *uuid.UUID  `json:"scope_id"`
}

func bindingScopeKey(userID, roleID uuid.UUID, scopeType string, scopeID *uuid.UUID) string {
	scope := ""
	if scopeID != nil {
		scope = scopeID.String()
	}
	return userID.String() + "|" + roleID.String() + "|" + scopeType + "|" + scope
}

func (s *Server) platformAdminListUserBindings(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	items, err := s.store.ListUserBindings(r.Context(), nil, &platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	raw := strings.TrimSpace(r.URL.Query().Get("user_ids"))
	if raw == "" {
		writeItems(w, items, len(items))
		return
	}
	wanted := map[uuid.UUID]bool{}
	for _, part := range strings.Split(raw, ",") {
		id, err := uuid.Parse(strings.TrimSpace(part))
		if err == nil {
			wanted[id] = true
		}
	}
	filtered := make([]model.UserRoleBinding, 0, len(items))
	for _, b := range items {
		if wanted[b.UserID] {
			filtered = append(filtered, b)
		}
	}
	writeItems(w, filtered, len(filtered))
}

// platformAdminGrantUserBindings grants one platform role to a batch of users
// at one scope. Roles from another platform are rejected by the store.
func (s *Server) platformAdminGrantUserBindings(w http.ResponseWriter, r *http.Request) {
	var in platformUserBindingsRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	platformID := platformIDFromPath(r)
	if len(in.UserIDs) == 0 || len(in.UserIDs) > 200 || in.RoleID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "user_ids (1..200) and role_id are required")
		return
	}
	role, err := s.store.GetRole(r.Context(), in.RoleID)
	if err != nil || role.PlatformID != platformID {
		writeError(w, http.StatusForbidden, "forbidden", "role does not belong to this platform")
		return
	}
	if role.IsSuperAdmin && !authn.IdentityFrom(r.Context()).GlobalAdmin {
		if _, ok := s.requirePrimaryOwner(w, r, platformID); !ok {
			return
		}
	}
	if in.ScopeType == "" {
		in.ScopeType = "GLOBAL"
	}
	existing, err := s.store.ListUserBindings(r.Context(), nil, &platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	have := map[string]bool{}
	for _, b := range existing {
		if b.Status == "active" {
			have[bindingScopeKey(b.UserID, b.RoleID, b.ScopeType, b.ScopeID)] = true
		}
	}
	granted, skipped := 0, 0
	for _, userID := range in.UserIDs {
		if have[bindingScopeKey(userID, in.RoleID, in.ScopeType, in.ScopeID)] {
			skipped++
			continue
		}
		_, err := s.store.CreateUserBinding(r.Context(), model.CreateUserBindingInput{
			UserID: userID, PlatformID: platformID, RoleID: in.RoleID,
			Scope: model.Scope{Type: in.ScopeType, ID: in.ScopeID},
		}, authn.Actor(r.Context()))
		if err != nil {
			if errors.Is(err, store.ErrConflict) {
				skipped++
				continue
			}
			s.fail(w, r, err)
			return
		}
		granted++
	}
	writeJSON(w, http.StatusCreated, map[string]int{"granted": granted, "skipped": skipped})
}

func (s *Server) platformAdminRevokeUserBindings(w http.ResponseWriter, r *http.Request) {
	var in platformUserBindingsRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	platformID := platformIDFromPath(r)
	if len(in.UserIDs) == 0 || in.RoleID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "user_ids and role_id are required")
		return
	}
	if in.ScopeType == "" {
		in.ScopeType = "GLOBAL"
	}
	wanted := map[uuid.UUID]bool{}
	for _, id := range in.UserIDs {
		wanted[id] = true
	}
	items, err := s.store.ListUserBindings(r.Context(), nil, &platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	revoked := 0
	for _, b := range items {
		if b.Status != "active" || !wanted[b.UserID] || b.RoleID != in.RoleID || b.ScopeType != in.ScopeType {
			continue
		}
		if (b.ScopeID == nil) != (in.ScopeID == nil) {
			continue
		}
		if b.ScopeID != nil && in.ScopeID != nil && *b.ScopeID != *in.ScopeID {
			continue
		}
		if _, err := s.store.RevokeUserBinding(r.Context(), b.ID, authn.Actor(r.Context())); err != nil {
			s.fail(w, r, err)
			return
		}
		revoked++
	}
	writeJSON(w, http.StatusOK, map[string]int{"revoked": revoked})
}

func (s *Server) platformAdminRevokeBinding(w http.ResponseWriter, r *http.Request) {
	bindingID, ok := pathUUID(w, r, "bindingId")
	if !ok {
		return
	}
	items, err := s.store.ListGroupBindings(r.Context(), nil, ptrUUID(platformIDFromPath(r)))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found := false
	for _, b := range items {
		if b.ID == bindingID {
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusForbidden, "forbidden", "binding does not belong to this platform")
		return
	}
	if _, err := s.store.RevokeGroupBinding(r.Context(), bindingID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}
