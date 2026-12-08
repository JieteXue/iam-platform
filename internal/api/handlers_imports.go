package api

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

type importGroupsRequest struct {
	Groups []model.ImportGroupInput `json:"groups"`
}

func (s *Server) importGroups(w http.ResponseWriter, r *http.Request) {
	var in importGroupsRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Groups) == 0 || len(in.Groups) > 2000 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "groups must contain 1..2000 entries")
		return
	}
	for i := range in.Groups {
		in.Groups[i].Code = strings.TrimSpace(in.Groups[i].Code)
		in.Groups[i].Name = strings.TrimSpace(in.Groups[i].Name)
		in.Groups[i].GroupType = strings.ToUpper(strings.TrimSpace(in.Groups[i].GroupType))
		if in.Groups[i].Code == "" || in.Groups[i].Name == "" || in.Groups[i].GroupType == "" {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "each group requires code, name and group_type")
			return
		}
	}
	items, err := s.store.ImportGroups(r.Context(), in.Groups, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

type importGroupMembersRequest struct {
	Entries []model.ImportMemberEntry `json:"entries"`
}

func (s *Server) importGroupMembers(w http.ResponseWriter, r *http.Request) {
	groupID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.importGroupMembersInto(w, r, groupID)
}

func (s *Server) importGroupMembersInto(w http.ResponseWriter, r *http.Request, groupID uuid.UUID) {
	var in importGroupMembersRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Entries) == 0 || len(in.Entries) > 10000 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "entries must contain 1..10000 rows")
		return
	}
	for i := range in.Entries {
		in.Entries[i].Username = strings.TrimSpace(in.Entries[i].Username)
		in.Entries[i].Email = strings.TrimSpace(in.Entries[i].Email)
	}
	items, err := s.store.ImportGroupMembers(r.Context(), groupID, in.Entries, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

type importUsersRequest struct {
	Users []model.CreateUserInput `json:"users"`
}

func (s *Server) importUsers(w http.ResponseWriter, r *http.Request) {
	var in importUsersRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Users) == 0 || len(in.Users) > 2000 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "users must contain 1..2000 entries")
		return
	}
	for i := range in.Users {
		in.Users[i].Username = strings.TrimSpace(in.Users[i].Username)
		in.Users[i].DisplayName = strings.TrimSpace(in.Users[i].DisplayName)
		if in.Users[i].Username == "" || in.Users[i].DisplayName == "" {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "each user requires username and display_name")
			return
		}
		in.Users[i].EmployeeID = strings.TrimSpace(in.Users[i].EmployeeID)
		in.Users[i].Issuer = strings.TrimSpace(in.Users[i].Issuer)
		in.Users[i].Subject = strings.TrimSpace(in.Users[i].Subject)
		if (in.Users[i].Issuer == "") != (in.Users[i].Subject == "") {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "issuer and subject must be provided together (row: "+in.Users[i].Username+")")
			return
		}
	}
	items, err := s.store.ImportUsers(r.Context(), in.Users, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}
