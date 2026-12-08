package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/groups"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListGroups(r.Context(), r.URL.Query().Get("group_type"), platformID, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var in model.CreateGroupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := groups.NormalizeCreate(&in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := groups.ValidateFilter(in.MemberFilter, in.PlatformID); err != nil {
		s.filterError(w, err)
		return
	}
	out, err := s.store.CreateGroup(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) getGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.GetGroup(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in model.UpdateGroupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := groups.ValidateFilter(in.MemberFilter, nil); err != nil {
		s.filterError(w, err)
		return
	}
	out, err := s.store.UpdateGroup(r.Context(), id, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteAdminGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.DeleteGroup(r.Context(), id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) listGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListGroupMembers(r.Context(), id, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

type addMemberRequest struct {
	UserID    uuid.UUID  `json:"user_id"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func (s *Server) addGroupMember(w http.ResponseWriter, r *http.Request) {
	groupID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in addMemberRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.UserID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "user_id is required")
		return
	}
	out, err := s.store.AddGroupMember(r.Context(), groupID, in.UserID, in.ExpiresAt, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) removeGroupMember(w http.ResponseWriter, r *http.Request) {
	groupID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "userId")
	if !ok {
		return
	}
	if err := s.store.RemoveGroupMember(r.Context(), groupID, userID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listUserGroups(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ListUserGroups(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}
