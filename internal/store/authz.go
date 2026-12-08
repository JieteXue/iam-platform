package store

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// resourceContext holds the registered resource and its ancestor chain.
type resourceContext struct {
	ancestors []uuid.UUID

	// exists reports whether the requested resource is registered and active.
	exists bool
}

func (s *Store) loadResourceContext(ctx context.Context, platformID uuid.UUID, resourceID string) (resourceContext, error) {
	var rc resourceContext
	id, err := uuid.Parse(resourceID)
	if err != nil {
		return rc, nil
	}
	rows, err := s.pool.Query(ctx, `WITH RECURSIVE anc AS (
			SELECT id, parent_id, 0 AS depth FROM iam.iam_resource
			WHERE id=$1 AND platform_id=$2 AND status='active'
			UNION ALL
			SELECT r.id, r.parent_id, a.depth+1 FROM iam.iam_resource r
			JOIN anc a ON r.id=a.parent_id
			WHERE r.status='active'
		)
		SELECT id, depth FROM anc ORDER BY depth`, id, platformID)
	if err != nil {
		return rc, mapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var rid uuid.UUID
		var depth int
		if err := rows.Scan(&rid, &depth); err != nil {
			return rc, mapError(err)
		}
		if depth == 0 {
			rc.exists = true
		}
		rc.ancestors = append(rc.ancestors, rid)
	}
	return rc, mapError(rows.Err())
}

func (s *Store) userActive(ctx context.Context, userID uuid.UUID) (bool, error) {
	var status string
	err := s.pool.QueryRow(ctx, `SELECT status FROM iam.iam_user WHERE id=$1`, userID).Scan(&status)
	if err != nil {
		return false, mapError(err)
	}
	return status == "active", nil
}

// groupMembersCTE expands a user's active group memberships to all ancestor
// groups (child groups inherit parent bindings). Parameter $1 is the user id.
const groupMembersCTE = `WITH RECURSIVE members(group_id) AS (
	SELECT gm.group_id FROM iam.iam_group_member gm
	JOIN iam.iam_group g ON g.id=gm.group_id AND g.status='active'
	WHERE gm.user_id=$1 AND gm.status='active' AND (gm.expires_at IS NULL OR gm.expires_at > now())
	UNION
	SELECT i.target_group_id FROM iam.iam_group_inclusion_member im
	JOIN iam.iam_group_inclusion i ON i.id=im.inclusion_id AND i.mode='FROZEN'
	JOIN iam.iam_group tg ON tg.id=i.target_group_id AND tg.status='active'
	WHERE im.user_id=$1
	UNION
	SELECT g.id FROM iam.iam_group g
	WHERE g.status='active' AND g.member_filter IS NOT NULL AND iam.user_matches_group_filter($1, g.member_filter)
	UNION
	SELECT e.next_group
	FROM members m
	JOIN LATERAL (
		SELECT i.target_group_id AS next_group
		FROM iam.iam_group_inclusion i
		JOIN iam.iam_group tg ON tg.id=i.target_group_id AND tg.status='active'
		WHERE i.source_group_id=m.group_id AND i.mode='LIVE'
		UNION ALL
		SELECT pg.id
		FROM iam.iam_group g
		JOIN iam.iam_group pg ON pg.id=g.parent_group_id AND pg.status='active'
		WHERE g.id=m.group_id
	) e ON true
),`

// Check evaluates a single authorization question.
//
// Default deny: any lookup failure or missing data produces allowed=false.
func (s *Store) Check(ctx context.Context, req model.CheckRequest) (model.Decision, error) {
	decision := model.Decision{
		Allowed:      false,
		DecisionID:   uuid.New(),
		UserID:       req.UserID,
		Platform:     req.Platform,
		ResourceType: req.Resource.Type,
		ResourceID:   req.Resource.ID,
		Action:       req.Action,
		Sources:      []model.PermissionSource{},
	}
	version, err := s.PolicyVersion(ctx)
	if err != nil {
		return decision, err
	}
	decision.PolicyVersion = version

	active, err := s.userActive(ctx, req.UserID)
	if err != nil {
		if err == ErrNotFound {
			decision.Reason = "user not found"
			return decision, nil
		}
		return decision, err
	}
	if !active {
		decision.Reason = "user is disabled"
		return decision, nil
	}

	platform, err := s.GetPlatformByCode(ctx, req.Platform)
	if err != nil {
		if err == ErrNotFound {
			decision.Reason = "platform not found"
			return decision, nil
		}
		return decision, err
	}
	if platform.Status != "active" {
		decision.Reason = "platform is disabled"
		return decision, nil
	}

	var permArg any
	var permissionID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT id FROM iam.iam_permission WHERE platform_id=$1 AND code=$2 AND status='active'`, platform.ID, req.Action).Scan(&permissionID); err == nil {
		permArg = permissionID
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return decision, err
	}

	rc, err := s.loadResourceContext(ctx, platform.ID, req.Resource.ID)
	if err != nil {
		return decision, err
	}

	var scopeResource uuid.UUID
	if req.Resource.ID != "" {
		parsed, perr := uuid.Parse(req.Resource.ID)
		if perr != nil {
			decision.Reason = "resource id must be a UUID"
			return decision, nil
		}
		if !rc.exists {
			decision.Reason = "resource not found or disabled"
			return decision, nil
		}
		scopeResource = parsed
	}

	rows, err := s.pool.Query(ctx, `
		`+groupMembersCTE+`
		b AS (
			SELECT ub.id, 'USER'::text AS source_type, NULL::uuid AS group_id, ub.role_id,
			       ub.scope_type, ub.scope_id, ub.valid_from, ub.valid_until
			FROM iam.iam_user_role_binding ub
			WHERE ub.user_id=$1 AND ub.status='active'
			UNION ALL
			SELECT gb.id, 'GROUP'::text, gb.group_id, gb.role_id,
			       gb.scope_type, gb.scope_id, gb.valid_from, gb.valid_until
			FROM iam.iam_group_role_binding gb
			JOIN members m ON m.group_id=gb.group_id
			JOIN iam.iam_group g ON g.id=gb.group_id AND g.status='active'
			WHERE gb.status='active'
		)
		SELECT b.id, b.source_type, b.group_id, COALESCE(g.name,''), b.role_id, r.code, r.name,
		       b.scope_type, b.scope_id
		FROM b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		LEFT JOIN iam.iam_role_permission rp ON rp.role_id=r.id
		LEFT JOIN iam.iam_permission p ON p.id=rp.permission_id
		LEFT JOIN iam.iam_group g ON g.id=b.group_id
		WHERE r.platform_id=$2 AND (r.is_super_admin OR p.id=$3)
		  AND b.valid_from <= now()
		  AND (b.valid_until IS NULL OR b.valid_until > now())
		  AND (
			b.scope_type='GLOBAL'
			OR (b.scope_id = $4::uuid)
			OR (b.scope_type IN ('PROJECT','RESOURCE') AND b.scope_id = ANY($5::uuid[]))
		  )
		ORDER BY b.id`,
		req.UserID, platform.ID, permArg, nullableUUID(scopeResource), rc.ancestors)
	if err != nil {
		return decision, mapError(err)
	}
	defer rows.Close()

	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var src model.PermissionSource
		var roleID uuid.UUID
		if err := rows.Scan(&src.BindingID, &src.Type, &src.GroupID, &src.GroupName, &roleID, &src.RoleCode, &src.RoleName, &src.ScopeType, &src.ScopeID); err != nil {
			return decision, mapError(err)
		}
		if !seen[src.BindingID] {
			seen[src.BindingID] = true
			decision.Sources = append(decision.Sources, src)
		}
	}
	if err := rows.Err(); err != nil {
		return decision, mapError(err)
	}
	decision.Allowed = len(decision.Sources) > 0
	if decision.Allowed {
		decision.Reason = fmt.Sprintf("matched %d authorization source(s)", len(decision.Sources))
	} else {
		decision.Reason = "no matching role binding for this permission, platform and scope"
	}
	return decision, nil
}

func nullableUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

// EffectiveRoles returns every active role binding that currently contributes to a user.
func (s *Store) EffectiveRoles(ctx context.Context, userID uuid.UUID, platformCode string) ([]model.EffectiveRole, error) {
	rows, err := s.pool.Query(ctx, `
		`+groupMembersCTE+`
		b AS (
			SELECT ub.id, 'USER'::text AS source_type, NULL::uuid AS group_id, ub.role_id, ub.platform_id,
			       ub.scope_type, ub.scope_id, ub.valid_from, ub.valid_until
			FROM iam.iam_user_role_binding ub
			WHERE ub.user_id=$1 AND ub.status='active'
			UNION ALL
			SELECT gb.id, 'GROUP'::text, gb.group_id, gb.role_id, gb.platform_id,
			       gb.scope_type, gb.scope_id, gb.valid_from, gb.valid_until
			FROM iam.iam_group_role_binding gb
			JOIN members m ON m.group_id=gb.group_id
			JOIN iam.iam_group g ON g.id=gb.group_id AND g.status='active'
			WHERE gb.status='active'
		)
		SELECT b.id, b.source_type, b.group_id, COALESCE(g.name,''), b.platform_id, p.code,
		       b.role_id, r.code, r.name, b.scope_type, b.scope_id, b.valid_from, b.valid_until
		FROM b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		JOIN iam.iam_platform p ON p.id=b.platform_id AND p.status='active'
		LEFT JOIN iam.iam_group g ON g.id=b.group_id
		WHERE b.valid_from <= now()
		  AND (b.valid_until IS NULL OR b.valid_until > now())
		  AND ($2='' OR p.code=$2)
		ORDER BY p.code, r.code, b.id`, userID, platformCode)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.EffectiveRole, 0)
	for rows.Next() {
		var r model.EffectiveRole
		if err := rows.Scan(&r.BindingID, &r.SourceType, &r.GroupID, &r.GroupName, &r.PlatformID, &r.PlatformCode,
			&r.RoleID, &r.RoleCode, &r.RoleName, &r.ScopeType, &r.ScopeID, &r.ValidFrom, &r.ValidUntil); err != nil {
			return nil, mapError(err)
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

// EffectivePermissions aggregates all permissions a user currently holds on a platform.
func (s *Store) EffectivePermissions(ctx context.Context, userID uuid.UUID, platformCode string) ([]model.EffectivePermission, error) {
	rows, err := s.pool.Query(ctx, `
		`+groupMembersCTE+`
		b AS (
			SELECT ub.id, 'USER'::text AS source_type, NULL::uuid AS group_id, ub.role_id, ub.platform_id,
			       ub.scope_type, ub.scope_id, ub.valid_from, ub.valid_until
			FROM iam.iam_user_role_binding ub
			WHERE ub.user_id=$1 AND ub.status='active'
			UNION ALL
			SELECT gb.id, 'GROUP'::text, gb.group_id, gb.role_id, gb.platform_id,
			       gb.scope_type, gb.scope_id, gb.valid_from, gb.valid_until
			FROM iam.iam_group_role_binding gb
			JOIN members m ON m.group_id=gb.group_id
			JOIN iam.iam_group g ON g.id=gb.group_id AND g.status='active'
			WHERE gb.status='active'
		)
		SELECT p.code, p.name, p.resource_type, p.action, b.id, b.source_type, b.group_id,
		       COALESCE(g.name,''), r.code, r.name, b.scope_type, b.scope_id
		FROM b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		JOIN iam.iam_role_permission rp ON rp.role_id=r.id
		JOIN iam.iam_permission p ON p.id=rp.permission_id AND p.status='active'
		JOIN iam.iam_platform p2 ON p2.id=b.platform_id AND p2.status='active'
		LEFT JOIN iam.iam_group g ON g.id=b.group_id
		WHERE b.valid_from <= now()
		  AND (b.valid_until IS NULL OR b.valid_until > now())
		  AND ($2='' OR p2.code=$2)
		ORDER BY p.code, b.id`, userID, platformCode)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()

	type agg struct {
		perm model.EffectivePermission
		seen map[uuid.UUID]bool
	}
	byCode := map[string]*agg{}
	for rows.Next() {
		var code, name, resourceType, action string
		var src model.PermissionSource
		if err := rows.Scan(&code, &name, &resourceType, &action, &src.BindingID, &src.Type, &src.GroupID,
			&src.GroupName, &src.RoleCode, &src.RoleName, &src.ScopeType, &src.ScopeID); err != nil {
			return nil, mapError(err)
		}
		a := byCode[code]
		if a == nil {
			a = &agg{perm: model.EffectivePermission{Code: code, Name: name, ResourceType: resourceType, Action: action}, seen: map[uuid.UUID]bool{}}
			byCode[code] = a
		}
		if !a.seen[src.BindingID] {
			a.seen[src.BindingID] = true
			a.perm.Sources = append(a.perm.Sources, src)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}
	out := make([]model.EffectivePermission, 0, len(byCode))
	for _, a := range byCode {
		out = append(out, a.perm)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}
