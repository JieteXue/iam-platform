package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Store) ImportGroups(ctx context.Context, inputs []model.ImportGroupInput, actor string) ([]model.ImportResult, error) {
	results := make([]model.ImportResult, 0, len(inputs))
	for _, in := range inputs {
		result := model.ImportResult{Key: in.Code}
		platformID := in.PlatformID
		if platformID == nil && strings.TrimSpace(in.PlatformCode) != "" {
			var id uuid.UUID
			if err := s.pool.QueryRow(ctx, `SELECT id FROM iam.iam_platform WHERE code=$1`, strings.TrimSpace(in.PlatformCode)).Scan(&id); err != nil {
				result.Status = "error"
				result.Error = "platform not found: " + in.PlatformCode
				results = append(results, result)
				continue
			}
			platformID = &id
		}
		kind := strings.ToUpper(strings.TrimSpace(in.GroupType))
		if kind == "" {
			kind = "GLOBAL"
		}
		if kind != "GLOBAL" && kind != "PLATFORM" {
			result.Status = "error"
			result.Error = "group_type must be GLOBAL or PLATFORM"
			results = append(results, result)
			continue
		}
		if kind == "PLATFORM" && platformID == nil {
			result.Status = "error"
			result.Error = "PLATFORM group requires platform_id or platform_code"
			results = append(results, result)
			continue
		}
		if kind == "GLOBAL" {
			platformID = nil
		}
		group, err := s.CreateGroup(ctx, model.CreateGroupInput{
			Code: in.Code, Name: in.Name, GroupType: kind,
			PlatformID: platformID, Description: in.Description,
		}, actor)
		if err != nil {
			result.Status = "error"
			if errors.Is(err, ErrConflict) {
				result.Status = "exists"
			}
			result.Error = err.Error()
		} else {
			result.Status = "created"
			result.ID = &group.ID
		}
		results = append(results, result)
	}
	return results, nil
}

func (s *Store) ImportGroupMembers(ctx context.Context, groupID uuid.UUID, entries []model.ImportMemberEntry, actor string) ([]model.ImportResult, error) {
	if _, err := s.GetGroup(ctx, groupID); err != nil {
		return nil, err
	}
	results := make([]model.ImportResult, 0, len(entries))
	for _, entry := range entries {
		key := strings.TrimSpace(entry.Username)
		if key == "" {
			key = strings.TrimSpace(entry.Email)
		}
		if key == "" && entry.UserID != nil {
			key = entry.UserID.String()
		}
		result := model.ImportResult{Key: key}
		userID, err := s.resolveImportUser(ctx, entry)
		if err != nil {
			result.Status = "error"
			result.Error = err.Error()
			results = append(results, result)
			continue
		}
		member, err := s.AddGroupMember(ctx, groupID, userID, nil, actor)
		if err != nil {
			result.Status = "error"
			result.Error = err.Error()
		} else {
			result.Status = "added"
			result.ID = &member.UserID
		}
		results = append(results, result)
	}
	return results, nil
}

func (s *Store) resolveImportUser(ctx context.Context, entry model.ImportMemberEntry) (uuid.UUID, error) {
	if entry.UserID != nil && *entry.UserID != uuid.Nil {
		var id uuid.UUID
		if err := s.pool.QueryRow(ctx, `SELECT id FROM iam.iam_user WHERE id=$1`, *entry.UserID).Scan(&id); err != nil {
			return uuid.Nil, fmt.Errorf("user not found: %s", entry.UserID)
		}
		return id, nil
	}
	if username := strings.TrimSpace(entry.Username); username != "" {
		var id uuid.UUID
		if err := s.pool.QueryRow(ctx, `SELECT id FROM iam.iam_user WHERE lower(username)=lower($1)`, username).Scan(&id); err != nil {
			return uuid.Nil, fmt.Errorf("user not found: %s", username)
		}
		return id, nil
	}
	email := strings.TrimSpace(entry.Email)
	if email == "" {
		return uuid.Nil, fmt.Errorf("username, email or user_id is required")
	}
	rows, err := s.pool.Query(ctx, `SELECT id FROM iam.iam_user WHERE lower(email)=lower($1) ORDER BY created_at LIMIT 2`, email)
	if err != nil {
		return uuid.Nil, err
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0, 2)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return uuid.Nil, err
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return uuid.Nil, fmt.Errorf("user not found by email: %s", email)
	}
	if len(ids) > 1 {
		return uuid.Nil, fmt.Errorf("email matches multiple users, use username or user_id: %s", email)
	}
	return ids[0], nil
}

func (s *Store) ImportUsers(ctx context.Context, inputs []model.CreateUserInput, actor string) ([]model.ImportResult, error) {
	results := make([]model.ImportResult, 0, len(inputs))
	for _, in := range inputs {
		result := model.ImportResult{Key: in.Username}
		user, err := s.CreateUser(ctx, in, actor)
		if err != nil {
			result.Status = "error"
			if errors.Is(err, ErrConflict) {
				result.Status = "exists"
			}
			result.Error = err.Error()
		} else {
			result.Status = "created"
			result.ID = &user.ID
		}
		results = append(results, result)
	}
	return results, nil
}
