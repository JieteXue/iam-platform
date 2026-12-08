package api

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) platformAdminSummary(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	platform, err := s.store.GetPlatform(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	roles, _ := s.store.ListRoles(r.Context(), platformID)
	perms, _ := s.store.ListPermissions(r.Context(), platformID)
	resources, _ := s.store.ListResources(r.Context(), platformID, "")
	// Only a page of groups is loaded; the total is what the overview needs.
	groups, groupTotal, _ := s.store.ListGroups(r.Context(), "PLATFORM", &platformID, "", 1, 0)
	writeJSON(w, http.StatusOK, map[string]any{
		"platform": platform, "roles": roles, "permissions": perms,
		"resources": resources, "groups": groups, "group_total": groupTotal,
	})
}

func (s *Server) platformAdminListRoles(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListRoles(r.Context(), platformIDFromPath(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformAdminCreateRole(w http.ResponseWriter, r *http.Request) {
	var in model.CreateRoleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "code and name are required")
		return
	}
	out, err := s.store.CreateRole(r.Context(), platformIDFromPath(r), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) platformAdminRolePermissions(w http.ResponseWriter, r *http.Request) {
	roleID, ok := pathUUID(w, r, "roleId")
	if !ok {
		return
	}
	platformID, err := s.store.GetPlatformIDByRole(r.Context(), roleID)
	if err != nil || platformID != platformIDFromPath(r) {
		writeError(w, http.StatusForbidden, "forbidden", "role does not belong to this platform")
		return
	}
	items, err := s.store.ListRolePermissions(r.Context(), roleID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformAdminSetRolePermissions(w http.ResponseWriter, r *http.Request) {
	roleID, ok := pathUUID(w, r, "roleId")
	if !ok {
		return
	}
	platformID, err := s.store.GetPlatformIDByRole(r.Context(), roleID)
	if err != nil || platformID != platformIDFromPath(r) {
		writeError(w, http.StatusForbidden, "forbidden", "role does not belong to this platform")
		return
	}
	var in setPermissionsRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.PermissionIDs == nil {
		in.PermissionIDs = []uuid.UUID{}
	}
	items, err := s.store.SetRolePermissions(r.Context(), roleID, in.PermissionIDs, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformAdminListPermissions(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListPermissions(r.Context(), platformIDFromPath(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformAdminCreatePermission(w http.ResponseWriter, r *http.Request) {
	var in model.CreatePermissionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "code and name are required")
		return
	}
	out, err := s.store.CreatePermission(r.Context(), platformIDFromPath(r), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) platformAdminListResources(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListResources(r.Context(), platformIDFromPath(r), r.URL.Query().Get("resource_type"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformAdminCreateResource(w http.ResponseWriter, r *http.Request) {
	var in model.CreateResourceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.ResourceType = strings.TrimSpace(in.ResourceType)
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.ResourceType == "" || in.Code == "" || in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "resource_type, code and name are required")
		return
	}
	out, err := s.store.CreateResource(r.Context(), platformIDFromPath(r), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) platformAdminUpdateRole(w http.ResponseWriter, r *http.Request) {
	roleID, ok := pathUUID(w, r, "roleId")
	if !ok {
		return
	}
	platformID := platformIDFromPath(r)
	owner, err := s.store.GetPlatformIDByRole(r.Context(), roleID)
	if err != nil || owner != platformID {
		writeError(w, http.StatusForbidden, "forbidden", "role does not belong to this platform")
		return
	}
	var in model.UpdateRoleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.UpdateRole(r.Context(), platformID, roleID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) platformAdminDeleteRole(w http.ResponseWriter, r *http.Request) {
	roleID, ok := pathUUID(w, r, "roleId")
	if !ok {
		return
	}
	platformID := platformIDFromPath(r)
	owner, err := s.store.GetPlatformIDByRole(r.Context(), roleID)
	if err != nil || owner != platformID {
		writeError(w, http.StatusForbidden, "forbidden", "role does not belong to this platform")
		return
	}
	if err := s.store.DeleteRole(r.Context(), platformID, roleID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) platformAdminUpdatePermission(w http.ResponseWriter, r *http.Request) {
	permissionID, ok := pathUUID(w, r, "permissionId")
	if !ok {
		return
	}
	platformID := platformIDFromPath(r)
	perm, err := s.store.GetPermission(r.Context(), permissionID)
	if err != nil || perm.PlatformID != platformID {
		writeError(w, http.StatusForbidden, "forbidden", "permission does not belong to this platform")
		return
	}
	var in model.UpdatePermissionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.UpdatePermission(r.Context(), platformID, permissionID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) platformAdminDeletePermission(w http.ResponseWriter, r *http.Request) {
	permissionID, ok := pathUUID(w, r, "permissionId")
	if !ok {
		return
	}
	platformID := platformIDFromPath(r)
	perm, err := s.store.GetPermission(r.Context(), permissionID)
	if err != nil || perm.PlatformID != platformID {
		writeError(w, http.StatusForbidden, "forbidden", "permission does not belong to this platform")
		return
	}
	if err := s.store.DeletePermission(r.Context(), platformID, permissionID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
