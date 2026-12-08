package store

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// AccessReviewRow is one line of the quarterly access review report: a single
// "user × platform × role × source" grant. A user who reaches the same role
// both directly and through a group appears twice, once per source.
type AccessReviewRow struct {
	PlatformCode string    `json:"platform_code"`
	PlatformName string    `json:"platform_name"`
	RoleCode     string    `json:"role_code"`
	RoleName     string    `json:"role_name"`
	UserID       uuid.UUID `json:"user_id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"display_name"`
	Email        string    `json:"email"`
	// SourceType is USER for direct bindings and GROUP for group bindings.
	SourceType string `json:"source_type"`
	GroupCode  string `json:"group_code"`
	GroupName  string `json:"group_name"`
	// ScopeType is GLOBAL, PROJECT or RESOURCE. ScopeID is the
	// raw identifier: the report never expands it into a name.
	ScopeType  string     `json:"scope_type"`
	ScopeID    *uuid.UUID `json:"scope_id"`
	BindingID  uuid.UUID  `json:"binding_id"`
	ValidUntil *time.Time `json:"valid_until"`
	// LastLoginAt is the last successful sign-in recorded by provisioning.
	LastLoginAt *time.Time `json:"last_login_at"`
	UserStatus  string     `json:"user_status"`
	RoleStatus  string     `json:"role_status"`
}

// accessReviewSQL projects every currently effective grant. Both branches only
// keep bindings and memberships that are active and inside their validity
// window; disabled users, roles and platforms are filtered unless the caller
// asks for them explicitly.
const accessReviewSQL = `
WITH review AS (
	SELECT p.code AS platform_code, p.name AS platform_name,
	       r.code AS role_code, r.name AS role_name,
	       u.id AS user_id, u.username, u.display_name, COALESCE(u.email, '') AS email,
	       'USER'::text AS source_type, ''::text AS group_code, ''::text AS group_name,
	       b.scope_type, b.scope_id, b.id AS binding_id, b.valid_until,
	       u.last_login_at, u.status AS user_status, r.status AS role_status
	FROM iam.iam_user_role_binding b
	JOIN iam.iam_user u ON u.id = b.user_id
	JOIN iam.iam_platform p ON p.id = b.platform_id
	JOIN iam.iam_role r ON r.id = b.role_id
	WHERE b.status = 'active'
	  AND b.valid_from <= now()
	  AND (b.valid_until IS NULL OR b.valid_until > now())
	  AND ($1::uuid IS NULL OR b.platform_id = $1)
	  AND ($2::boolean OR (u.status = 'active' AND r.status = 'active' AND p.status = 'active'))
	UNION ALL
	SELECT p.code, p.name,
	       r.code, r.name,
	       u.id, u.username, u.display_name, COALESCE(u.email, ''),
	       'GROUP'::text, g.code, g.name,
	       b.scope_type, b.scope_id, b.id, b.valid_until,
	       u.last_login_at, u.status, r.status
	FROM iam.iam_group_role_binding b
	JOIN iam.iam_group g ON g.id = b.group_id
	JOIN iam.iam_group_member m ON m.group_id = g.id
	JOIN iam.iam_user u ON u.id = m.user_id
	JOIN iam.iam_platform p ON p.id = b.platform_id
	JOIN iam.iam_role r ON r.id = b.role_id
	WHERE b.status = 'active'
	  AND g.status = 'active'
	  AND m.status = 'active'
	  AND b.valid_from <= now()
	  AND (b.valid_until IS NULL OR b.valid_until > now())
	  AND (m.expires_at IS NULL OR m.expires_at > now())
	  AND ($1::uuid IS NULL OR b.platform_id = $1)
	  AND ($2::boolean OR (u.status = 'active' AND r.status = 'active' AND p.status = 'active'))
)
SELECT platform_code, platform_name, role_code, role_name,
       user_id, username, display_name, email,
       source_type, group_code, group_name,
       scope_type, scope_id, binding_id, valid_until,
       last_login_at, user_status, role_status
FROM review
ORDER BY platform_code, role_code, username, source_type, group_code, scope_type, binding_id`

// AccessReview returns the effective grants of every platform, or of a single
// platform when platformID is set. includeDisabled keeps rows whose user, role
// or platform is disabled (but never revoked or expired grants).
func (s *Store) AccessReview(ctx context.Context, platformID *uuid.UUID, includeDisabled bool) ([]AccessReviewRow, error) {
	rows, err := s.pool.Query(ctx, accessReviewSQL, platformID, includeDisabled)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]AccessReviewRow, 0)
	for rows.Next() {
		var row AccessReviewRow
		if err := rows.Scan(&row.PlatformCode, &row.PlatformName, &row.RoleCode, &row.RoleName,
			&row.UserID, &row.Username, &row.DisplayName, &row.Email,
			&row.SourceType, &row.GroupCode, &row.GroupName,
			&row.ScopeType, &row.ScopeID, &row.BindingID, &row.ValidUntil,
			&row.LastLoginAt, &row.UserStatus, &row.RoleStatus); err != nil {
			return nil, mapError(err)
		}
		out = append(out, row)
	}
	return out, mapError(rows.Err())
}
