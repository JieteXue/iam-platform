package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/scim"
	"github.com/JieteXue/iam-platform/internal/store"
)

// --- groups -----------------------------------------------------------------

func (s *Server) scimListGroups(w http.ResponseWriter, r *http.Request) {
	req, err := scimListRequest(r)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	resp, err := s.scimService().ListGroups(r.Context(), req)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	writeSCIM(w, http.StatusOK, resp)
}

func (s *Server) scimCreateGroup(w http.ResponseWriter, r *http.Request) {
	var body scim.Group
	if !decodeSCIM(w, r, &body) {
		return
	}
	out, err := s.scimService().CreateGroup(r.Context(), body)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	w.Header().Set("Location", scim.BasePath+"/Groups/"+out.ID)
	writeSCIM(w, http.StatusCreated, out)
}

func (s *Server) scimGetGroup(w http.ResponseWriter, r *http.Request) {
	out, err := s.scimService().GetGroup(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	writeSCIM(w, http.StatusOK, out)
}

func (s *Server) scimPatchGroup(w http.ResponseWriter, r *http.Request) {
	var body scim.PatchRequest
	if !decodeSCIM(w, r, &body) {
		return
	}
	out, err := s.scimService().PatchGroup(r.Context(), chi.URLParam(r, "id"), body)
	if err != nil {
		writeSCIMError(w, err)
		return
	}
	writeSCIM(w, http.StatusOK, out)
}

func (s *Server) scimDeleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.scimService().DeleteGroup(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeSCIMError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *scimStore) ListGroups(ctx context.Context, f *scim.Filter, limit, offset int) ([]scim.GroupRecord, int, error) {
	q := ""
	if f != nil {
		q = f.Value
	}
	matched := make([]model.Group, 0, 16)
	for page := 0; page < scimMaxScan; page++ {
		groups, total, err := a.st.ListGroups(ctx, scimGroupTypeGlobal, nil, q, scimMaxPage, page*scimMaxPage)
		if err != nil {
			return nil, 0, asSCIMError(err)
		}
		for _, g := range groups {
			if g.Status != "active" {
				continue
			}
			if f == nil || f.MatchesGroup(g.Name) {
				matched = append(matched, g)
			}
		}
		if len(groups) < scimMaxPage || (page+1)*scimMaxPage >= total {
			break
		}
	}
	total := len(matched)
	if limit <= 0 || offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return groupRecords(matched[offset:end]), total, nil
}

func (a *scimStore) CreateGroup(ctx context.Context, in scim.NewGroup) (scim.GroupRecord, error) {
	base := scimGroupCode(in.DisplayName)
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		code := base
		if attempt > 0 {
			code = base + "-" + randomSuffix(3)
		}
		g, err := a.st.CreateGroup(ctx, model.CreateGroupInput{
			Code: code, Name: in.DisplayName, GroupType: scimGroupTypeGlobal,
		}, a.actor(ctx))
		if err == nil {
			return toSCIMGroup(g), nil
		}
		if !errors.Is(err, store.ErrConflict) {
			return scim.GroupRecord{}, asSCIMError(err)
		}
		lastErr = err
	}
	return scim.GroupRecord{}, asSCIMError(lastErr)
}

func (a *scimStore) GetGroup(ctx context.Context, id string) (scim.GroupRecord, error) {
	g, err := a.scimGroup(ctx, id)
	if err != nil {
		return scim.GroupRecord{}, err
	}
	members, err := a.allMembers(ctx, g.ID)
	if err != nil {
		return scim.GroupRecord{}, err
	}
	rec := toSCIMGroup(g)
	rec.Members = members
	return rec, nil
}

func (a *scimStore) UpdateGroup(ctx context.Context, id string, in scim.GroupUpdate) (scim.GroupRecord, error) {
	if _, err := a.scimGroup(ctx, id); err != nil {
		return scim.GroupRecord{}, err
	}
	gid, _ := parseSCIMID(id)
	g, err := a.st.UpdateGroup(ctx, gid, model.UpdateGroupInput{Name: in.DisplayName}, a.actor(ctx))
	if err != nil {
		return scim.GroupRecord{}, asSCIMError(err)
	}
	return toSCIMGroup(g), nil
}

func (a *scimStore) SetGroupActive(ctx context.Context, id string, active bool) (scim.GroupRecord, error) {
	if _, err := a.scimGroupAny(ctx, id); err != nil {
		return scim.GroupRecord{}, err
	}
	gid, _ := parseSCIMID(id)
	status := "disabled"
	if active {
		status = "active"
	}
	g, err := a.st.SetGroupStatus(ctx, gid, status, a.actor(ctx))
	if err != nil {
		return scim.GroupRecord{}, asSCIMError(err)
	}
	return toSCIMGroup(g), nil
}

func (a *scimStore) AddGroupMember(ctx context.Context, groupID, userID string) error {
	if _, err := a.scimGroup(ctx, groupID); err != nil {
		return err
	}
	gid, err := parseSCIMID(groupID)
	if err != nil {
		return err
	}
	uid, err := parseSCIMID(userID)
	if err != nil {
		return err
	}
	if _, err := a.st.AddGroupMember(ctx, gid, uid, nil, a.actor(ctx)); err != nil {
		return asSCIMError(err)
	}
	return nil
}

// RemoveGroupMember is idempotent: removing a non-member is a no-op so IdP
// synchronisation does not fail on drift.
func (a *scimStore) RemoveGroupMember(ctx context.Context, groupID, userID string) error {
	if _, err := a.scimGroup(ctx, groupID); err != nil {
		return err
	}
	gid, err := parseSCIMID(groupID)
	if err != nil {
		return err
	}
	uid, err := parseSCIMID(userID)
	if err != nil {
		return err
	}
	if err := a.st.RemoveGroupMember(ctx, gid, uid, a.actor(ctx)); err != nil && !errors.Is(err, store.ErrNotFound) {
		return asSCIMError(err)
	}
	return nil
}

func (a *scimStore) ReplaceGroupMembers(ctx context.Context, groupID string, userIDs []string) error {
	g, err := a.scimGroup(ctx, groupID)
	if err != nil {
		return err
	}
	current, err := a.allMembers(ctx, g.ID)
	if err != nil {
		return err
	}
	currentSet := make(map[string]bool, len(current))
	for _, m := range current {
		currentSet[m.UserID] = true
	}
	desired := make(map[string]bool, len(userIDs))
	for _, id := range userIDs {
		desired[id] = true
	}
	for id := range currentSet {
		if !desired[id] {
			if err := a.RemoveGroupMember(ctx, groupID, id); err != nil {
				return err
			}
		}
	}
	for _, id := range userIDs {
		if !currentSet[id] {
			if err := a.AddGroupMember(ctx, groupID, id); err != nil {
				return err
			}
		}
	}
	return nil
}
