package api

import (
	"github.com/JieteXue/iam-platform/internal/groups"

	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

func (s *Server) listFilterTemplates(w http.ResponseWriter, r *http.Request) {
	var platformID *uuid.UUID
	raw := strings.TrimSpace(r.URL.Query().Get("platform_id"))
	if raw == "" {
		// The platform-admin route already authorized this platform via middleware.
		raw = strings.TrimSpace(chi.URLParam(r, "platformId"))
	}
	if raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
			return
		}
		identity := authn.IdentityFrom(r.Context())
		if !identity.GlobalAdmin {
			user, ok := s.requireActiveCaller(w, r)
			if !ok {
				return
			}
			admin, err := s.store.IsPlatformSuperAdmin(r.Context(), user.ID, id)
			if err != nil || !admin {
				writeError(w, http.StatusForbidden, "forbidden", "platform super administrator required")
				return
			}
		}
		platformID = &id
	}
	items, err := s.store.ListFilterTemplates(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createFilterTemplate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name         string          `json:"name"`
		MemberFilter json.RawMessage `json:"member_filter"`
		PlatformID   *uuid.UUID      `json:"platform_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "name is required")
		return
	}
	if err := groups.ValidateFilter(in.MemberFilter, in.PlatformID); err != nil {
		s.filterError(w, err)
		return
	}
	out, err := s.store.CreateFilterTemplate(r.Context(), in.Name, in.MemberFilter, authn.Actor(r.Context()), in.PlatformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) deleteFilterTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteFilterTemplate(r.Context(), id, nil); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) platformCreateFilterTemplate(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	var in struct {
		Name         string          `json:"name"`
		MemberFilter json.RawMessage `json:"member_filter"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "name is required")
		return
	}
	if err := s.scopedFilter(r, in.MemberFilter, &platformID); err != nil {
		s.filterError(w, err)
		return
	}
	out, err := s.store.CreateFilterTemplate(r.Context(), in.Name, in.MemberFilter, authn.Actor(r.Context()), &platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) platformDeleteFilterTemplate(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteFilterTemplate(r.Context(), id, &platformID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) renameFilterTemplate(w http.ResponseWriter, r *http.Request) {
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
	if err := s.store.RenameFilterTemplate(r.Context(), id, in.Name, nil); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) platformRenameFilterTemplate(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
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
	if err := s.store.RenameFilterTemplate(r.Context(), id, in.Name, &platformID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
