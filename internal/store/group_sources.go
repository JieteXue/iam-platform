package store

import (
	"context"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
)

// groupSourceScope is which groups a caller may offer as inclusion sources.
// An empty scope means the global administrator (every global group and every
// public group). A platform scope is narrower: public groups, plus the groups
// this platform already points at through an inclusion or an active role
// binding. A GLOBAL group is therefore only a source once it is published or
// the platform actually uses it; without that a platform administrator could
// walk the whole GLOBAL directory.
func groupSourceScope(platformArg string) string {
	if platformArg == "" {
		return `(g.group_type='GLOBAL' OR g.is_public)`
	}
	return `(g.is_public
		OR EXISTS (SELECT 1 FROM iam.iam_group_inclusion i
			JOIN iam.iam_group t ON t.id=i.target_group_id
			WHERE i.source_group_id=g.id AND t.platform_id=` + platformArg + `)
		OR EXISTS (SELECT 1 FROM iam.iam_group_role_binding b
			WHERE b.group_id=g.id AND b.platform_id=` + platformArg + ` AND b.status='active'))`
}

// ListGroupSources returns groups that admins may use as inclusion sources.
// A nil platformScope is the global administrator view.
func (s *Store) ListGroupSources(ctx context.Context, q string, platformScope *uuid.UUID, limit, offset int) ([]model.Group, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	countCond := groupSourceScope("")
	countArgs := []any{q}
	listCond := groupSourceScope("")
	listArgs := []any{q, limit, offset}
	if platformScope != nil {
		countCond = groupSourceScope("$2")
		countArgs = append(countArgs, *platformScope)
		listCond = groupSourceScope("$4")
		listArgs = append(listArgs, *platformScope)
	}
	where := ` WHERE g.status='active' AND ` + countCond + `
		AND ($1='' OR g.code ILIKE '%'||$1||'%' OR g.name ILIKE '%'||$1||'%')`
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group g`+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := s.pool.Query(ctx, `SELECT g.id, g.code, g.name, g.group_type, g.platform_id, COALESCE(p.name,''),
			g.parent_group_id, COALESCE(pg.name,''), g.description, g.status, g.is_public, g.created_at, g.updated_at,
			(SELECT count(DISTINCT user_id) FROM iam.group_effective_members(g.id))
		FROM iam.iam_group g
		LEFT JOIN iam.iam_platform p ON p.id=g.platform_id
		LEFT JOIN iam.iam_group pg ON pg.id=g.parent_group_id
		WHERE g.status='active' AND `+listCond+`
		AND ($1='' OR g.code ILIKE '%'||$1||'%' OR g.name ILIKE '%'||$1||'%')
		ORDER BY g.group_type, COALESCE(p.name,''), g.name, g.id LIMIT $2 OFFSET $3`, listArgs...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	out := []model.Group{}
	for rows.Next() {
		var g model.Group
		if err := rows.Scan(&g.ID, &g.Code, &g.Name, &g.GroupType, &g.PlatformID, &g.PlatformName,
			&g.ParentGroupID, &g.ParentGroupName, &g.Description, &g.Status, &g.IsPublic,
			&g.CreatedAt, &g.UpdatedAt, &g.MemberCount); err != nil {
			return nil, 0, err
		}
		out = append(out, g)
	}
	return out, total, mapError(rows.Err())
}

// GroupIsVisibleSource reports whether the caller may read this group as an
// inclusion source. A nil platformScope is the global administrator.
func (s *Store) GroupIsVisibleSource(ctx context.Context, id uuid.UUID, platformScope *uuid.UUID) (bool, error) {
	cond := groupSourceScope("")
	args := []any{id}
	if platformScope != nil {
		cond = groupSourceScope("$2")
		args = append(args, *platformScope)
	}
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_group g
		WHERE g.id=$1 AND g.status='active' AND `+cond+`)`, args...).Scan(&ok)
	if err != nil {
		return false, mapError(err)
	}
	return ok, nil
}
