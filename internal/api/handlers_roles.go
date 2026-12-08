package api

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) listRoles(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ListRoles(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createRole(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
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
	out, err := s.store.CreateRole(r.Context(), platformID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) getRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.GetRole(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listRolePermissions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ListRolePermissions(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

type setPermissionsRequest struct {
	PermissionIDs []uuid.UUID `json:"permission_ids"`
}

func (s *Server) setRolePermissions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in setPermissionsRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.PermissionIDs == nil {
		in.PermissionIDs = []uuid.UUID{}
	}
	items, err := s.store.SetRolePermissions(r.Context(), id, in.PermissionIDs, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) listPermissions(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ListPermissions(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createPermission(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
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
	if in.ResourceType == "" && strings.Contains(in.Code, ".") {
		parts := strings.SplitN(in.Code, ".", 2)
		in.ResourceType = parts[0]
	}
	out, err := s.store.CreatePermission(r.Context(), platformID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listResources(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ListResources(r.Context(), platformID, r.URL.Query().Get("resource_type"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createResource(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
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
	out, err := s.store.CreateResource(r.Context(), platformID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}
