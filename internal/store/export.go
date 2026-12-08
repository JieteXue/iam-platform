package store

import (
	"context"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Store) ExportGroups(ctx context.Context, groupType string, platformID *uuid.UUID, q string) ([]model.Group, error) {
	rows, err := s.pool.Query(ctx, groupSelect+`
		WHERE ($1 = '' OR g.group_type = $1)
		  AND ($2::uuid IS NULL OR g.platform_id = $2)
		  AND ($3 = '' OR g.code ILIKE '%'||$3||'%' OR g.name ILIKE '%'||$3||'%')
		ORDER BY g.group_type, g.code`, groupType, platformID, q)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Group, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, mapError(rows.Err())
}

func (s *Store) ExportGroupMembers(ctx context.Context, groupID uuid.UUID, q string) ([]model.GroupMember, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.username, u.display_name, COALESCE(u.email,''), m.joined_at, m.expires_at, m.status
		FROM iam.iam_group_member m JOIN iam.iam_user u ON u.id=m.user_id
		WHERE m.group_id=$1
		  AND ($2 = '' OR u.username ILIKE '%'||$2||'%' OR u.display_name ILIKE '%'||$2||'%' OR COALESCE(u.email,'') ILIKE '%'||$2||'%')
		ORDER BY u.username`, groupID, q)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.GroupMember, 0)
	for rows.Next() {
		var m model.GroupMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Email, &m.JoinedAt, &m.ExpiresAt, &m.Status); err != nil {
			return nil, mapError(err)
		}
		out = append(out, m)
	}
	return out, mapError(rows.Err())
}

func (s *Store) ExportUsers(ctx context.Context, q, status string) ([]model.User, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM iam.iam_user
		WHERE ($1 = '' OR username ILIKE '%'||$1||'%' OR display_name ILIKE '%'||$1||'%'
		       OR COALESCE(email,'') ILIKE '%'||$1||'%' OR COALESCE(employee_id,'') ILIKE '%'||$1||'%')
		  AND ($2 = '' OR status = $2)
		ORDER BY username`, q, status)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, mapError(rows.Err())
}
