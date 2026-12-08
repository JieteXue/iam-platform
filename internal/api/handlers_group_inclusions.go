package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) listInclusionsFor(w http.ResponseWriter, r *http.Request, groupID uuid.UUID) {
	items, err := s.store.ListGroupInclusions(r.Context(), groupID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// createInclusionFor adds a source to a target group. A platform scope also
// proves the source group is one this platform may see (public, or a GLOBAL
// group it already references): otherwise a platform administrator could pull
// a private GLOBAL group's members in by guessing its id.
func (s *Server) createInclusionFor(w http.ResponseWriter, r *http.Request, groupID uuid.UUID, platformScope *uuid.UUID) {
	var in model.GroupInclusionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.SourceGroupID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "source_group_id is required")
		return
	}
	if platformScope != nil {
		visible, err := s.store.GroupIsVisibleSource(r.Context(), in.SourceGroupID, platformScope)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !visible {
			writeError(w, http.StatusForbidden, "forbidden", "group is not available as a source")
			return
		}
	}
	out, err := s.store.CreateGroupInclusion(r.Context(), groupID, in.SourceGroupID, in.Mode, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) inclusionOp(w http.ResponseWriter, r *http.Request, groupID uuid.UUID, action string) {
	id, ok := pathUUID(w, r, "inclusionId")
	if !ok {
		return
	}
	inc, err := s.store.GetGroupInclusion(r.Context(), id)
	if err != nil || inc.TargetGroupID != groupID {
		writeError(w, http.StatusNotFound, "not_found", "inclusion not found for this group")
		return
	}
	actor := authn.Actor(r.Context())
	switch action {
	case "freeze":
		err = s.store.FreezeGroupInclusion(r.Context(), id, actor)
	case "resume":
		err = s.store.ResumeGroupInclusion(r.Context(), id, actor)
	case "delete":
		err = s.store.DeleteGroupInclusion(r.Context(), id, actor)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if action == "delete" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "mode": map[string]string{"freeze": "FROZEN", "resume": "LIVE"}[action]})
}

func (s *Server) listGroupSources(w http.ResponseWriter, r *http.Request, platformScope *uuid.UUID) {
	limit, offset := pagination(r)
	items, total, err := s.store.ListGroupSources(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")), platformScope, limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

// readGroupSourceMembers lists the people behind an inclusion source group.
// A platform scope narrows both visibility (the group must be public-global,
// the platform's own, or already referenced by this platform) and the payload:
// platform administrators only ever see an identity handle, never the mailbox,
// staff id or login history.
// trimPlatformUsers maps full user records down to what a platform
// administrator may see (handle only), matching readGroupSourceMembers and the
// member picker. Contact data must never leave through preview/diff.
// trimPlatformUser is the single mapping from a full account to the
// handle-only shape a platform administrator may see. Everything that hands a
// user list to a platform scope goes through it so no new field can leak by
// accident.
func trimPlatformUser(id uuid.UUID, username, displayName, status string) platformUserOption {
	return platformUserOption{ID: id, Username: username, DisplayName: displayName, Status: status}
}

func trimPlatformUsers(users []model.User) []platformUserOption {
	out := make([]platformUserOption, 0, len(users))
	for _, u := range users {
		out = append(out, trimPlatformUser(u.ID, u.Username, u.DisplayName, u.Status))
	}
	return out
}

func (s *Server) readGroupSourceMembers(w http.ResponseWriter, r *http.Request, platformScope *uuid.UUID) {
	id, ok := pathUUID(w, r, "sourceGroupId")
	if !ok {
		return
	}
	visible, err := s.store.GroupIsVisibleSource(r.Context(), id, platformScope)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !visible {
		writeError(w, http.StatusNotFound, "not_found", "group is not available as a source")
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListGroupMembers(r.Context(), id, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if platformScope == nil {
		writePage(w, items, total, limit, offset)
		return
	}
	trimmed := make([]platformUserOption, 0, len(items))
	for _, m := range items {
		trimmed = append(trimmed, trimPlatformUser(m.UserID, m.Username, m.DisplayName, m.Status))
	}
	writePage(w, trimmed, total, limit, offset)
}

func (s *Server) previewMemberFilter(w http.ResponseWriter, r *http.Request, platformScope *uuid.UUID) {
	var filter json.RawMessage
	if !decodeJSON(w, r, &filter) {
		return
	}
	if err := s.scopedFilter(r, filter, platformScope); err != nil {
		s.filterError(w, err)
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.FilterGroupMembers(r.Context(), filter, nil, limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if platformScope != nil {
		writePage(w, trimPlatformUsers(items), total, limit, offset)
		return
	}
	writePage(w, items, total, limit, offset)
}

func (s *Server) applyMemberFilter(w http.ResponseWriter, r *http.Request, groupID uuid.UUID, platformScope *uuid.UUID) {
	var filter json.RawMessage
	if !decodeJSON(w, r, &filter) {
		return
	}
	if err := s.scopedFilter(r, filter, platformScope); err != nil {
		s.filterError(w, err)
		return
	}
	added, err := s.store.AddGroupMembersByFilter(r.Context(), groupID, filter, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

// --- platform administrator variants --------------------------------------

func (s *Server) platformAdminListInclusions(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	s.listInclusionsFor(w, r, groupID)
}

func (s *Server) platformAdminCreateInclusion(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	pid := platformIDFromPath(r)
	s.createInclusionFor(w, r, groupID, &pid)
}

func (s *Server) platformAdminInclusionOp(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	s.inclusionOp(w, r, groupID, chi.URLParam(r, "action"))
}

func (s *Server) platformAdminGroupSources(w http.ResponseWriter, r *http.Request) {
	pid := platformIDFromPath(r)
	s.listGroupSources(w, r, &pid)
}

func (s *Server) platformAdminSourceMembers(w http.ResponseWriter, r *http.Request) {
	pid := platformIDFromPath(r)
	s.readGroupSourceMembers(w, r, &pid)
}

func (s *Server) platformAdminPreviewFilter(w http.ResponseWriter, r *http.Request) {
	pid := platformIDFromPath(r)
	s.previewMemberFilter(w, r, &pid)
}

func (s *Server) platformAdminApplyFilter(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	pid := platformIDFromPath(r)
	s.applyMemberFilter(w, r, groupID, &pid)
}

// --- global administrator variants ----------------------------------------

func (s *Server) adminListInclusions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.listInclusionsFor(w, r, id)
}

func (s *Server) adminCreateInclusion(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.createInclusionFor(w, r, id, nil)
}

func (s *Server) adminInclusionOp(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.inclusionOp(w, r, id, chi.URLParam(r, "action"))
}

func (s *Server) adminGroupSources(w http.ResponseWriter, r *http.Request) {
	s.listGroupSources(w, r, nil)
}

func (s *Server) adminSourceMembers(w http.ResponseWriter, r *http.Request) {
	s.readGroupSourceMembers(w, r, nil)
}

func (s *Server) adminPreviewFilter(w http.ResponseWriter, r *http.Request) {
	s.previewMemberFilter(w, r, nil)
}

func (s *Server) adminApplyFilter(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.applyMemberFilter(w, r, id, nil)
}

// memberFilterImpact reports how a rule would change an existing group.
func (s *Server) memberFilterImpact(w http.ResponseWriter, r *http.Request, groupID uuid.UUID, platformScope *uuid.UUID) {
	var filter json.RawMessage
	if !decodeJSON(w, r, &filter) {
		return
	}
	if err := s.scopedFilter(r, filter, platformScope); err != nil {
		s.filterError(w, err)
		return
	}
	added, removed, err := s.store.MemberFilterImpact(r.Context(), groupID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"added": added, "removed": removed})
}

func (s *Server) adminMemberFilterImpact(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.memberFilterImpact(w, r, id, nil)
}

func (s *Server) platformAdminMemberFilterImpact(w http.ResponseWriter, r *http.Request) {
	id, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	pid := platformIDFromPath(r)
	s.memberFilterImpact(w, r, id, &pid)
}

func (s *Server) memberFilterDiff(w http.ResponseWriter, r *http.Request, groupID uuid.UUID, platformScope *uuid.UUID) {
	var filter json.RawMessage
	if !decodeJSON(w, r, &filter) {
		return
	}
	if err := s.scopedFilter(r, filter, platformScope); err != nil {
		s.filterError(w, err)
		return
	}
	added, removed, err := s.store.MemberFilterDiff(r.Context(), groupID, filter, 100)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	addedTotal, removedTotal, err := s.store.MemberFilterImpact(r.Context(), groupID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if platformScope != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"added": trimPlatformUsers(added), "removed": trimPlatformUsers(removed),
			"added_total": addedTotal, "removed_total": removedTotal,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"added": added, "removed": removed,
		"added_total": addedTotal, "removed_total": removedTotal,
	})
}

func (s *Server) adminMemberFilterDiff(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.memberFilterDiff(w, r, id, nil)
}

func (s *Server) platformAdminMemberFilterDiff(w http.ResponseWriter, r *http.Request) {
	id, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	pid := platformIDFromPath(r)
	s.memberFilterDiff(w, r, id, &pid)
}
