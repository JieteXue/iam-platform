package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

// setGroupStatus flips a group between active and disabled. Disabling stops all
// authorization contributed through that group (every decision joins an active
// group), without deleting memberships or bindings.
func (s *Server) setGroupStatus(w http.ResponseWriter, r *http.Request, groupID uuid.UUID, status string) {
	out, err := s.store.SetGroupStatus(r.Context(), groupID, status, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) setRoleStatus(w http.ResponseWriter, r *http.Request, roleID uuid.UUID, status string) {
	out, err := s.store.SetRoleStatus(r.Context(), roleID, status, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) disableGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.setGroupStatus(w, r, id, "disabled")
}

func (s *Server) enableGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.setGroupStatus(w, r, id, "active")
}

func (s *Server) disableRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.setRoleStatus(w, r, id, "disabled")
}

func (s *Server) enableRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.setRoleStatus(w, r, id, "active")
}

func (s *Server) disablePlatform(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.SetPlatformStatus(r.Context(), id, "disabled", authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) enablePlatform(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.SetPlatformStatus(r.Context(), id, "active", authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- platform-scoped variants ----------------------------------------------

func (s *Server) platformAdminDisableGroup(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.platformGroupFor(w, r); ok {
		s.setGroupStatus(w, r, id, "disabled")
	}
}

func (s *Server) platformAdminEnableGroup(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.platformGroupFor(w, r); ok {
		s.setGroupStatus(w, r, id, "active")
	}
}

func (s *Server) platformAdminDisableRole(w http.ResponseWriter, r *http.Request) {
	role, ok := s.platformRoleFor(w, r)
	if !ok {
		return
	}
	s.setRoleStatus(w, r, role.ID, "disabled")
}

func (s *Server) platformAdminEnableRole(w http.ResponseWriter, r *http.Request) {
	role, ok := s.platformRoleFor(w, r)
	if !ok {
		return
	}
	s.setRoleStatus(w, r, role.ID, "active")
}

// platformRoleFor loads a role and verifies it belongs to the current platform.
func (s *Server) platformRoleFor(w http.ResponseWriter, r *http.Request) (model.Role, bool) {
	roleID, ok := pathUUID(w, r, "roleId")
	if !ok {
		return model.Role{}, false
	}
	role, err := s.store.GetRole(r.Context(), roleID)
	if err != nil || role.PlatformID != platformIDFromPath(r) {
		writeError(w, http.StatusForbidden, "forbidden", "role does not belong to this platform")
		return model.Role{}, false
	}
	return role, true
}

func (s *Server) setPermissionStatus(w http.ResponseWriter, r *http.Request, permissionID uuid.UUID, status string) {
	out, err := s.store.SetPermissionStatus(r.Context(), permissionID, status, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) setResourceStatus(w http.ResponseWriter, r *http.Request, resourceID uuid.UUID, status string) {
	out, err := s.store.SetResourceStatus(r.Context(), resourceID, status, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) disablePermission(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r, "id"); ok {
		s.setPermissionStatus(w, r, id, "disabled")
	}
}

func (s *Server) enablePermission(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r, "id"); ok {
		s.setPermissionStatus(w, r, id, "active")
	}
}

func (s *Server) disableResource(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r, "id"); ok {
		s.setResourceStatus(w, r, id, "disabled")
	}
}

func (s *Server) enableResource(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r, "id"); ok {
		s.setResourceStatus(w, r, id, "active")
	}
}

// platformPermissionFor / platformResourceFor enforce platform ownership of the
// object before a platform administrator can change its status.
func (s *Server) platformPermissionFor(w http.ResponseWriter, r *http.Request) (model.Permission, bool) {
	permissionID, ok := pathUUID(w, r, "permissionId")
	if !ok {
		return model.Permission{}, false
	}
	p, err := s.store.GetPermission(r.Context(), permissionID)
	if err != nil || p.PlatformID != platformIDFromPath(r) {
		writeError(w, http.StatusForbidden, "forbidden", "permission does not belong to this platform")
		return model.Permission{}, false
	}
	return p, true
}

func (s *Server) platformResourceFor(w http.ResponseWriter, r *http.Request) (model.Resource, bool) {
	resourceID, ok := pathUUID(w, r, "resourceId")
	if !ok {
		return model.Resource{}, false
	}
	res, err := s.store.GetResource(r.Context(), resourceID)
	if err != nil || res.PlatformID != platformIDFromPath(r) {
		writeError(w, http.StatusForbidden, "forbidden", "resource does not belong to this platform")
		return model.Resource{}, false
	}
	return res, true
}

func (s *Server) platformAdminDisablePermission(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.platformPermissionFor(w, r); ok {
		s.setPermissionStatus(w, r, p.ID, "disabled")
	}
}

func (s *Server) platformAdminEnablePermission(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.platformPermissionFor(w, r); ok {
		s.setPermissionStatus(w, r, p.ID, "active")
	}
}

func (s *Server) platformAdminDisableResource(w http.ResponseWriter, r *http.Request) {
	if res, ok := s.platformResourceFor(w, r); ok {
		s.setResourceStatus(w, r, res.ID, "disabled")
	}
}

func (s *Server) platformAdminEnableResource(w http.ResponseWriter, r *http.Request) {
	if res, ok := s.platformResourceFor(w, r); ok {
		s.setResourceStatus(w, r, res.ID, "active")
	}
}
