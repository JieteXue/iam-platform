package store

import (
	"context"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// ListUserGroupsPage returns the groups a user belongs to (active membership).
func (s *Store) ListUserGroupsPage(ctx context.Context, userID uuid.UUID, q string, limit, offset int) ([]model.Group, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const where = ` WHERE m.user_id=$1 AND m.status='active'
		  AND (m.expires_at IS NULL OR m.expires_at > now())
		  AND g.status='active'
		  AND ($2 = '' OR g.code ILIKE '%'||$2||'%' OR g.name ILIKE '%'||$2||'%')`
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group g
		JOIN iam.iam_group_member m ON m.group_id=g.id`+where, userID, q).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := s.pool.Query(ctx, groupSelect+`
		JOIN iam.iam_group_member m ON m.group_id=g.id`+where+`
		ORDER BY g.group_type, g.code LIMIT $3 OFFSET $4`, userID, q, limit, offset)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Group, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, g)
	}
	return out, total, mapError(rows.Err())
}

// UserPlatformRoles lists the effective (platform, role, scope) triples a user
// holds, from direct bindings and group memberships.
func (s *Store) UserPlatformRoles(ctx context.Context, userID uuid.UUID) ([]model.UserPlatformRole, error) {
	rows, err := s.pool.Query(ctx, `
		WITH members AS (
			SELECT gm.group_id FROM iam.iam_group_member gm
			JOIN iam.iam_group g ON g.id=gm.group_id AND g.status='active'
			WHERE gm.user_id=$1 AND gm.status='active'
			  AND (gm.expires_at IS NULL OR gm.expires_at > now())
		),
		b AS (
			SELECT 'USER'::text AS source_type, ub.role_id, ub.platform_id, ub.scope_type
			FROM iam.iam_user_role_binding ub
			WHERE ub.user_id=$1 AND ub.status='active'
			  AND (ub.valid_from IS NULL OR ub.valid_from <= now())
			  AND (ub.valid_until IS NULL OR ub.valid_until > now())
			UNION ALL
			SELECT 'GROUP'::text, gb.role_id, gb.platform_id, gb.scope_type
			FROM iam.iam_group_role_binding gb
			JOIN members m ON m.group_id=gb.group_id
			WHERE gb.status='active'
			  AND (gb.valid_from IS NULL OR gb.valid_from <= now())
			  AND (gb.valid_until IS NULL OR gb.valid_until > now())
		)
		SELECT DISTINCT p.id, p.code, p.name, r.id, r.code, r.name, r.is_super_admin, b.scope_type, b.source_type
		FROM b
		JOIN iam.iam_platform p ON p.id=b.platform_id AND p.status='active'
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		ORDER BY p.code, r.code`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.UserPlatformRole, 0)
	for rows.Next() {
		var r model.UserPlatformRole
		if err := rows.Scan(&r.PlatformID, &r.PlatformCode, &r.PlatformName, &r.RoleID,
			&r.RoleCode, &r.RoleName, &r.IsSuperAdmin, &r.ScopeType, &r.SourceType); err != nil {
			return nil, mapError(err)
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

// UserInPlatform reports whether the user holds any active access inside the
// platform: a direct role binding, or a role binding inherited through a group
// they actively belong to. It is the membership test behind the platform
// administrator's read-only member-session view; it never crosses platforms.
func (s *Store) UserInPlatform(ctx context.Context, userID, platformID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM iam.iam_user_role_binding ub
			WHERE ub.user_id=$1 AND ub.platform_id=$2 AND ub.status='active'
			  AND (ub.valid_from IS NULL OR ub.valid_from <= now())
			  AND (ub.valid_until IS NULL OR ub.valid_until > now())
			UNION ALL
			SELECT 1 FROM iam.iam_group_member gm
			JOIN iam.iam_group g ON g.id=gm.group_id AND g.status='active'
			  AND (g.platform_id=$2 OR g.group_type='GLOBAL')
			JOIN iam.iam_group_role_binding gb ON gb.group_id=g.id AND gb.status='active'
			  AND gb.platform_id=$2
			  AND (gb.valid_from IS NULL OR gb.valid_from <= now())
			  AND (gb.valid_until IS NULL OR gb.valid_until > now())
			WHERE gm.user_id=$1 AND gm.status='active'
			  AND (gm.expires_at IS NULL OR gm.expires_at > now())
		)`, userID, platformID).Scan(&ok)
	if err != nil {
		return false, mapError(err)
	}
	return ok, nil
}
