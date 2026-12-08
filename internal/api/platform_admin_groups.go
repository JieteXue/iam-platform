package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/groups"
	"github.com/JieteXue/iam-platform/internal/model"
)

// platformAdminMoveGroup re-parents a group (nil parent = platform root).
// platformAdminDuplicateGroup copies a group with its members and bindings.
func (s *Server) platformAdminDuplicateGroup(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	var in struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "code and name are required")
		return
	}
	out, err := s.store.DuplicateGroup(r.Context(), platformIDFromPath(r), groupID, in.Code, in.Name, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) platformAdminMoveGroup(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	var in struct {
		ParentGroupID *uuid.UUID `json:"parent_group_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.MoveGroup(r.Context(), platformIDFromPath(r), groupID, in.ParentGroupID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) platformAdminListGroups(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	limit, offset := pagination(r)
	items, total, err := s.store.ListPlatformScopedGroups(r.Context(), platformID, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

func (s *Server) platformAdminExportGroups(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	items, err := s.store.ExportPlatformScopedGroups(r.Context(), platformID, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cw := startCSV(w, "iam-platform-groups-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write([]string{"code", "name", "group_type", "platform", "description", "status"})
	for _, g := range items {
		_ = cw.Write([]string{csvSafe(g.Code), csvSafe(g.Name), g.GroupType, csvSafe(g.PlatformName), csvSafe(g.Description), g.Status})
	}
}

func (s *Server) platformAdminExportGroupMembers(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	items, err := s.store.ExportGroupMembers(r.Context(), groupID, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cw := startCSV(w, "iam-platform-group-members-"+groupID.String()[:8]+"-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write([]string{"username", "display_name", "email", "status", "joined_at", "expires_at"})
	for _, m := range items {
		_ = cw.Write([]string{csvSafe(m.Username), csvSafe(m.DisplayName), csvSafe(m.Email), m.Status, csvTime(m.JoinedAt), csvPtrTime(m.ExpiresAt)})
	}
}

type platformGroupRequest struct {
	Code          string                      `json:"code"`
	Name          string                      `json:"name"`
	Description   string                      `json:"description"`
	ParentGroupID *uuid.UUID                  `json:"parent_group_id"`
	IsPublic      bool                        `json:"is_public"`
	Inclusions    []model.GroupInclusionInput `json:"inclusions,omitempty"`
	MemberFilter  json.RawMessage             `json:"member_filter,omitempty"`
}

func (s *Server) platformAdminDeleteGroup(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteGroup(r.Context(), groupID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) platformAdminUpdateGroup(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	var in model.UpdateGroupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	pid := platformIDFromPath(r)
	if err := s.scopedFilter(r, in.MemberFilter, &pid); err != nil {
		s.filterError(w, err)
		return
	}
	out, err := s.store.UpdateGroup(r.Context(), groupID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) platformAdminCreateGroup(w http.ResponseWriter, r *http.Request) {
	var in platformGroupRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	platformID := platformIDFromPath(r)
	if err := s.scopedFilter(r, in.MemberFilter, &platformID); err != nil {
		s.filterError(w, err)
		return
	}
	// Every inclusion source must be visible in this platform; the store only
	// enforces group-type rules, not source visibility.
	for _, inc := range in.Inclusions {
		visible, err := s.store.GroupIsVisibleSource(r.Context(), inc.SourceGroupID, &platformID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !visible {
			writeError(w, http.StatusForbidden, "forbidden", "group is not available as a source")
			return
		}
	}
	input := model.CreateGroupInput{
		Code: in.Code, Name: in.Name,
		ParentGroupID: in.ParentGroupID, Description: in.Description, IsPublic: in.IsPublic,
		Inclusions: in.Inclusions, MemberFilter: in.MemberFilter,
	}
	if err := groups.NormalizePlatformCreate(&input, &platformID); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.store.CreateGroup(r.Context(), input, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) platformAdminImportGroups(w http.ResponseWriter, r *http.Request) {
	var in importGroupsRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Groups) == 0 || len(in.Groups) > 2000 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "groups must contain 1..2000 entries")
		return
	}
	platformID := platformIDFromPath(r)
	for i := range in.Groups {
		in.Groups[i].Code = strings.TrimSpace(in.Groups[i].Code)
		in.Groups[i].Name = strings.TrimSpace(in.Groups[i].Name)
		if in.Groups[i].Code == "" || in.Groups[i].Name == "" {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "each group requires code and name")
			return
		}
		// Imported groups are always scoped to this platform.
		in.Groups[i].GroupType = "PLATFORM"
		in.Groups[i].PlatformID = &platformID
	}
	items, err := s.store.ImportGroups(r.Context(), in.Groups, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformAdminImportGroupMembers(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	s.importGroupMembersInto(w, r, groupID)
}

func (s *Server) platformAdminGroupMembers(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListGroupMembers(r.Context(), groupID, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

func (s *Server) platformAdminAddGroupMember(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
	if !ok {
		return
	}
	var in addMemberRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.AddGroupMember(r.Context(), groupID, in.UserID, in.ExpiresAt, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) platformAdminRemoveGroupMember(w http.ResponseWriter, r *http.Request) {
	groupID, ok := s.platformGroupFor(w, r)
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
