package store

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Store) ResolveUserByIdentity(ctx context.Context, issuer, subject, username string) (model.User, error) {
	if issuer != "" && subject != "" {
		u, err := scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumnsU+`
			FROM iam.iam_user u JOIN iam.iam_identity i ON i.user_id=u.id
			WHERE i.issuer=$1 AND i.subject=$2`, issuer, subject))
		if err == nil {
			return u, nil
		}
		if err != ErrNotFound {
			return u, err
		}
	}
	if strings.TrimSpace(username) != "" {
		return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM iam.iam_user WHERE lower(username)=lower($1)`, username))
	}
	return model.User{}, ErrNotFound
}

func (s *Store) IsPlatformSuperAdmin(ctx context.Context, userID, platformID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		WITH subjects AS (
			SELECT role_id FROM iam.iam_user_role_binding
			WHERE user_id=$1 AND status='active' AND scope_type='GLOBAL'
			  AND (valid_from IS NULL OR valid_from <= now())
			  AND (valid_until IS NULL OR valid_until > now())
			UNION ALL
			SELECT gb.role_id
			FROM iam.iam_group_role_binding gb
			JOIN iam.iam_group_member gm ON gm.group_id=gb.group_id
			JOIN iam.iam_group g ON g.id=gb.group_id AND g.status='active'
			WHERE gm.user_id=$1 AND gm.status='active'
			  AND (gm.expires_at IS NULL OR gm.expires_at > now())
			  AND gb.status='active' AND gb.scope_type='GLOBAL'
			  AND (gb.valid_from IS NULL OR gb.valid_from <= now())
			  AND (gb.valid_until IS NULL OR gb.valid_until > now())
		)
		SELECT EXISTS(
			SELECT 1 FROM iam.iam_role r JOIN subjects s ON s.role_id=r.id
			WHERE r.platform_id=$2 AND r.is_super_admin=true AND r.status='active'
		)`, userID, platformID).Scan(&ok)
	return ok, mapError(err)
}

func (s *Store) ListAdminPlatforms(ctx context.Context, userID uuid.UUID) ([]model.Platform, error) {
	rows, err := s.pool.Query(ctx, `
		WITH subjects AS (
			SELECT role_id FROM iam.iam_user_role_binding
			WHERE user_id=$1 AND status='active' AND scope_type='GLOBAL'
			  AND (valid_from IS NULL OR valid_from <= now())
			  AND (valid_until IS NULL OR valid_until > now())
			UNION ALL
			SELECT gb.role_id
			FROM iam.iam_group_role_binding gb
			JOIN iam.iam_group_member gm ON gm.group_id=gb.group_id
			JOIN iam.iam_group g ON g.id=gb.group_id AND g.status='active'
			WHERE gm.user_id=$1 AND gm.status='active'
			  AND (gm.expires_at IS NULL OR gm.expires_at > now())
			  AND gb.status='active' AND gb.scope_type='GLOBAL'
			  AND (gb.valid_from IS NULL OR gb.valid_from <= now())
			  AND (gb.valid_until IS NULL OR gb.valid_until > now())
		)
		SELECT DISTINCT `+platformColumns+`
		FROM iam.iam_role r
		JOIN subjects s ON s.role_id=r.id
		JOIN iam.iam_platform p ON p.id=r.platform_id AND p.status='active'
		WHERE r.is_super_admin=true AND r.status='active'
		ORDER BY p.code`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Platform, 0)
	for rows.Next() {
		p, err := scanPlatform(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, mapError(rows.Err())
}

func (s *Store) GetPlatformIDByRole(ctx context.Context, roleID uuid.UUID) (uuid.UUID, error) {
	var platformID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT platform_id FROM iam.iam_role WHERE id=$1`, roleID).Scan(&platformID)
	return platformID, mapError(err)
}
