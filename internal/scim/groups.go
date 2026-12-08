package scim

import (
	"context"
	"strings"
)

// ListGroups returns a SCIM list envelope for /Groups.
func (s *Service) ListGroups(ctx context.Context, req ListRequest) (*ListResponse, error) {
	start, count := normalizeWindow(req.StartIndex, req.Count)
	if req.Filter != nil && !req.Filter.ValidForGroups() {
		return nil, InvalidFilter("Groups support only `displayName eq \"...\"`")
	}
	records, total, err := s.store.ListGroups(ctx, req.Filter, count, start-1)
	if err != nil {
		return nil, err
	}
	resources := make([]any, 0, len(records))
	for _, rec := range records {
		resources = append(resources, s.toGroup(rec))
	}
	return NewListResponse(total, start, len(resources), resources), nil
}

// GetGroup returns one group resource including its members.
func (s *Service) GetGroup(ctx context.Context, id string) (Group, error) {
	rec, err := s.store.GetGroup(ctx, id)
	if err != nil {
		return Group{}, err
	}
	return s.toGroup(rec), nil
}

// CreateGroup creates a GLOBAL IAM group and optionally seeds its members.
func (s *Service) CreateGroup(ctx context.Context, body Group) (Group, error) {
	name := strings.TrimSpace(body.DisplayName)
	if name == "" {
		return Group{}, InvalidValue("displayName is required")
	}
	members, err := normalizeMemberIDs(memberIDs(body.Members))
	if err != nil {
		return Group{}, err
	}
	// Validate members before creating so a rejected member does not leave a
	// half-provisioned group behind.
	for _, id := range members {
		u, err := s.store.GetUser(ctx, id)
		if err != nil {
			return Group{}, err
		}
		if !u.Active {
			return Group{}, InvalidValue("member " + id + " is disabled")
		}
	}
	rec, err := s.store.CreateGroup(ctx, NewGroup{DisplayName: name})
	if err != nil {
		return Group{}, err
	}
	for _, id := range members {
		if err := s.store.AddGroupMember(ctx, rec.ID, id); err != nil {
			return Group{}, err
		}
	}
	return s.GetGroup(ctx, rec.ID)
}

// PatchGroup applies the supported PATCH operations (replace displayName,
// add/remove/replace members).
func (s *Service) PatchGroup(ctx context.Context, id string, req PatchRequest) (Group, error) {
	if len(req.Operations) == 0 {
		return Group{}, BadRequest("PATCH requires at least one operation")
	}
	if _, err := s.store.GetGroup(ctx, id); err != nil {
		return Group{}, err
	}
	var patch groupPatch
	for _, op := range req.Operations {
		if err := decodeGroupOp(op, &patch); err != nil {
			return Group{}, err
		}
	}
	if patch.displayName != nil {
		if _, err := s.store.UpdateGroup(ctx, id, GroupUpdate{DisplayName: patch.displayName}); err != nil {
			return Group{}, err
		}
	}
	if patch.replaceMembers != nil {
		if err := s.store.ReplaceGroupMembers(ctx, id, patch.replaceMembers); err != nil {
			return Group{}, err
		}
	}
	for _, userID := range patch.addMembers {
		if err := s.store.AddGroupMember(ctx, id, userID); err != nil {
			return Group{}, err
		}
	}
	for _, userID := range patch.removeMembers {
		if err := s.store.RemoveGroupMember(ctx, id, userID); err != nil {
			return Group{}, err
		}
	}
	return s.GetGroup(ctx, id)
}

// DeleteGroup disables the group (IAM never hard-deletes).
func (s *Service) DeleteGroup(ctx context.Context, id string) error {
	_, err := s.store.SetGroupActive(ctx, id, false)
	return err
}

func (s *Service) toGroup(rec GroupRecord) Group {
	members := make([]Member, 0, len(rec.Members))
	for _, m := range rec.Members {
		members = append(members, Member{
			Value:   m.UserID,
			Display: displayOr(m.DisplayName, m.UserName),
			Type:    "User",
			Ref:     s.basePath + "/Users/" + m.UserID,
		})
	}
	return Group{
		Schemas:     []string{SchemaGroup},
		ID:          rec.ID,
		DisplayName: rec.DisplayName,
		Members:     members,
		Meta: Meta{
			ResourceType: "Group",
			Created:      RFC3339(rec.CreatedAt),
			LastModified: RFC3339(rec.UpdatedAt),
			Location:     s.basePath + "/Groups/" + rec.ID,
		},
	}
}

func displayOr(display, fallback string) string {
	if strings.TrimSpace(display) != "" {
		return display
	}
	return fallback
}
