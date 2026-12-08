package scim

import (
	"context"
	"strings"
)

// ListUsers returns a SCIM list envelope for /Users.
func (s *Service) ListUsers(ctx context.Context, req ListRequest) (*ListResponse, error) {
	start, count := normalizeWindow(req.StartIndex, req.Count)
	if req.Filter != nil && !req.Filter.ValidForUsers() {
		return nil, InvalidFilter("Users support only `userName eq \"...\"` and `emails.value eq \"...\"`")
	}
	records, total, err := s.store.ListUsers(ctx, req.Filter, count, start-1)
	if err != nil {
		return nil, err
	}
	resources := make([]any, 0, len(records))
	for _, rec := range records {
		resources = append(resources, s.toUser(rec))
	}
	return NewListResponse(total, start, len(resources), resources), nil
}

// GetUser returns one user resource.
func (s *Service) GetUser(ctx context.Context, id string) (User, error) {
	rec, err := s.store.GetUser(ctx, id)
	if err != nil {
		return User{}, err
	}
	return s.toUser(rec), nil
}

// CreateUser provisions an active IAM user from a SCIM payload.
func (s *Service) CreateUser(ctx context.Context, body User) (User, error) {
	userName := strings.TrimSpace(body.UserName)
	if userName == "" {
		return User{}, InvalidValue("userName is required")
	}
	display := strings.TrimSpace(body.DisplayName)
	if display == "" && body.Name != nil {
		display = strings.TrimSpace(body.Name.Formatted)
	}
	if display == "" {
		display = userName
	}
	rec, err := s.store.CreateUser(ctx, NewUser{
		UserName:    userName,
		DisplayName: display,
		Email:       firstEmail(body.Emails),
	})
	if err != nil {
		return User{}, err
	}
	return s.toUser(rec), nil
}

// PatchUser applies the supported PATCH operations (replace active/displayName/
// emails; full-object replace). add/remove on Users is rejected.
func (s *Service) PatchUser(ctx context.Context, id string, req PatchRequest) (User, error) {
	if len(req.Operations) == 0 {
		return User{}, BadRequest("PATCH requires at least one operation")
	}
	var patch userPatch
	for _, op := range req.Operations {
		if err := decodeUserOp(op, &patch); err != nil {
			return User{}, err
		}
	}
	rec, err := s.store.GetUser(ctx, id)
	if err != nil {
		return User{}, err
	}
	if patch.displayName != nil || patch.email != nil {
		rec, err = s.store.UpdateUser(ctx, id, UserUpdate{DisplayName: patch.displayName, Email: patch.email})
		if err != nil {
			return User{}, err
		}
	}
	if patch.active != nil && *patch.active != rec.Active {
		rec, err = s.store.SetUserActive(ctx, id, *patch.active)
		if err != nil {
			return User{}, err
		}
	}
	return s.toUser(rec), nil
}

// DeleteUser disables the user (IAM never hard-deletes).
func (s *Service) DeleteUser(ctx context.Context, id string) error {
	_, err := s.store.SetUserActive(ctx, id, false)
	return err
}

func (s *Service) toUser(rec UserRecord) User {
	return User{
		Schemas:     []string{SchemaUser},
		ID:          rec.ID,
		UserName:    rec.UserName,
		DisplayName: rec.DisplayName,
		Emails:      emailsOf(rec.Email),
		Active:      rec.Active,
		Meta: Meta{
			ResourceType: "User",
			Created:      RFC3339(rec.CreatedAt),
			LastModified: RFC3339(rec.UpdatedAt),
			Location:     s.basePath + "/Users/" + rec.ID,
		},
	}
}

func emailsOf(email string) []Email {
	if strings.TrimSpace(email) == "" {
		return nil
	}
	return []Email{{Value: email, Type: "work", Primary: true}}
}

func firstEmail(emails []Email) string {
	for _, e := range emails {
		if v := strings.TrimSpace(e.Value); v != "" {
			return v
		}
	}
	return ""
}
