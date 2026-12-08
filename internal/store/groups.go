package store

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const groupSelect = `SELECT g.id, g.code, g.name, g.group_type,
	g.platform_id, COALESCE(p.name,''), g.parent_group_id, COALESCE(pg.name,''),
	g.description, g.status, g.is_public, g.member_filter, g.created_at, g.updated_at
	FROM iam.iam_group g
	LEFT JOIN iam.iam_platform p ON p.id = g.platform_id
	LEFT JOIN iam.iam_group pg ON pg.id = g.parent_group_id`

func scanGroup(row pgx.Row) (model.Group, error) {
	var g model.Group
	var rawFilter []byte
	err := row.Scan(&g.ID, &g.Code, &g.Name, &g.GroupType,
		&g.PlatformID, &g.PlatformName, &g.ParentGroupID, &g.ParentGroupName,
		&g.Description, &g.Status, &g.IsPublic, &rawFilter, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return g, mapError(err)
	}
	if len(rawFilter) > 0 && string(rawFilter) != "null" {
		g.MemberFilter = append(json.RawMessage(nil), rawFilter...)
	}
	return g, nil
}

// filterJSONOrNil keeps a nil interface (SQL NULL) when there is no filter.
func filterJSONOrNil(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func (s *Store) ListGroups(ctx context.Context, groupType string, platformID *uuid.UUID, q string, limit, offset int) ([]model.Group, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where := ` WHERE g.status <> 'deleted'
		  AND ($1 = '' OR g.group_type = $1)
		  AND ($2::uuid IS NULL OR g.platform_id = $2)
		  AND ($3 = '' OR g.code ILIKE '%'||$3||'%' OR g.name ILIKE '%'||$3||'%')`
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group g`+where, groupType, platformID, q).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := s.pool.Query(ctx, groupSelect+where+`
		ORDER BY g.group_type, g.code LIMIT $4 OFFSET $5`, groupType, platformID, q, limit, offset)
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

// platformGroupScope matches the groups a platform administrator owns.
const platformGroupScope = `g.status <> 'deleted' AND g.platform_id = $1`

// ListPlatformScopedGroups returns groups a platform super administrator owns.
func (s *Store) ListPlatformScopedGroups(ctx context.Context, platformID uuid.UUID, q string, limit, offset int) ([]model.Group, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where := ` WHERE ` + platformGroupScope + `
		  AND ($2 = '' OR g.code ILIKE '%'||$2||'%' OR g.name ILIKE '%'||$2||'%')`
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group g`+where, platformID, q).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := s.pool.Query(ctx, groupSelect+where+`
		ORDER BY g.group_type, g.code LIMIT $3 OFFSET $4`, platformID, q, limit, offset)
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

// GroupBelongsToPlatform reports whether the group belongs to this platform.
func (s *Store) GroupBelongsToPlatform(ctx context.Context, groupID, platformID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_group g WHERE g.id=$2 AND `+platformGroupScope+`)`,
		platformID, groupID).Scan(&ok)
	if err != nil {
		return false, mapError(err)
	}
	return ok, nil
}

func (s *Store) CreateGroup(ctx context.Context, in model.CreateGroupInput, actor string) (model.Group, error) {
	if err := validateCode("group code", in.Code); err != nil {
		return model.Group{}, err
	}
	var g model.Group
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		// Validate the parent here so a bad hierarchy answers 422 instead of
		// surfacing the trigger's SQL error as a 500.
		if in.ParentGroupID != nil {
			var parentType, parentStatus string
			var parentPlatform *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT group_type, status, platform_id FROM iam.iam_group WHERE id=$1 FOR SHARE`,
				*in.ParentGroupID).Scan(&parentType, &parentStatus, &parentPlatform); err != nil {
				return fmt.Errorf("%w: parent group not found", ErrValidation)
			}
			if parentStatus != "active" {
				return fmt.Errorf("%w: parent group is not active", ErrValidation)
			}
			if parentType != in.GroupType || (parentPlatform == nil) != (in.PlatformID == nil) ||
				(parentPlatform != nil && in.PlatformID != nil && *parentPlatform != *in.PlatformID) {
				return fmt.Errorf("%w: parent group must be in the same scope", ErrValidation)
			}
		}
		if in.GroupType == "GLOBAL" {
			in.IsPublic = false
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_group(code, name, group_type, platform_id, parent_group_id, description, is_public, member_filter)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			in.Code, in.Name, in.GroupType, in.PlatformID, in.ParentGroupID, in.Description, in.IsPublic, filterJSONOrNil(in.MemberFilter)).Scan(&id)
		if err != nil {
			return mapError(err)
		}
		g, err = scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE g.id=$1`, id))
		if err != nil {
			return err
		}
		platformID, perr := groupPlatformID(ctx, tx, g.ID)
		if perr != nil {
			return perr
		}
		if err := auditAndOutbox(ctx, tx, actor, "GROUP_CREATED", "GROUP", g.ID,
			map[string]any{"platform_id": platformID, "code": g.Code, "name": g.Name, "group_type": g.GroupType},
			"GROUP_CREATED", "GROUP", g.ID); err != nil {
			return err
		}
		if g.ParentGroupID != nil {
			if err := auditAndOutbox(ctx, tx, actor, "GROUP_PARENT_SET", "GROUP", g.ID,
				map[string]any{"group_id": g.ID, "parent_group_id": *g.ParentGroupID, "old_parent_id": nil},
				"GROUP_PARENT_SET", "GROUP", g.ID); err != nil {
				return err
			}
		}
		for _, inc := range in.Inclusions {
			if _, err := createInclusionTx(ctx, tx, g.ID, inc.SourceGroupID, inc.Mode, actor); err != nil {
				return err
			}
		}
		return nil
	})
	return g, err
}

func (s *Store) GetGroup(ctx context.Context, id uuid.UUID) (model.Group, error) {
	return scanGroup(s.pool.QueryRow(ctx, groupSelect+` WHERE g.id=$1`, id))
}

func (s *Store) UpdateGroup(ctx context.Context, id uuid.UUID, in model.UpdateGroupInput, actor string) (model.Group, error) {
	var g model.Group
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_group SET
			name = COALESCE($2, name),
			description = COALESCE($3, description),
			is_public = COALESCE($4, is_public),
			member_filter = CASE WHEN $5 THEN NULL WHEN $6::jsonb IS NOT NULL THEN $6::jsonb ELSE member_filter END
			WHERE id=$1 AND status <> 'deleted'`, id, in.Name, in.Description, in.IsPublic, in.ClearMemberFilter, filterJSONOrNil(in.MemberFilter))
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		g, err = scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE g.id=$1`, id))
		if err != nil {
			return err
		}
		platformID, perr := groupPlatformID(ctx, tx, g.ID)
		if perr != nil {
			return perr
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_UPDATED", "GROUP", g.ID,
			map[string]any{"platform_id": platformID, "code": g.Code, "name": g.Name, "is_public": g.IsPublic},
			"GROUP_UPDATED", "GROUP", g.ID)
	})
	return g, err
}

// DeleteGroup soft-deletes a group, revokes its bindings, disables its
// memberships and detaches child groups. Emitting the usual revocation events
// keeps the OpenFGA projection in sync.
func (s *Store) DeleteGroup(ctx context.Context, groupID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		g, err := scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE g.id=$1 FOR UPDATE OF g`, groupID))
		if err != nil {
			return err
		}
		if g.Status == "deleted" {
			return ErrNotFound
		}
		platformID, err := groupPlatformID(ctx, tx, groupID)
		if err != nil {
			return err
		}

		type binding struct {
			id        uuid.UUID
			roleID    uuid.UUID
			scopeType string
			scopeID   *uuid.UUID
		}
		bindings := make([]binding, 0)
		rows, err := tx.Query(ctx, `SELECT id, role_id, scope_type, scope_id
			FROM iam.iam_group_role_binding WHERE group_id=$1 AND status='active'`, groupID)
		if err != nil {
			return mapError(err)
		}
		for rows.Next() {
			var b binding
			if err := rows.Scan(&b.id, &b.roleID, &b.scopeType, &b.scopeID); err != nil {
				rows.Close()
				return mapError(err)
			}
			bindings = append(bindings, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return mapError(err)
		}

		members := make([]uuid.UUID, 0)
		rows, err = tx.Query(ctx, `SELECT user_id FROM iam.iam_group_member
			WHERE group_id=$1 AND status='active'`, groupID)
		if err != nil {
			return mapError(err)
		}
		for rows.Next() {
			var userID uuid.UUID
			if err := rows.Scan(&userID); err != nil {
				rows.Close()
				return mapError(err)
			}
			members = append(members, userID)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return mapError(err)
		}

		children := make([]uuid.UUID, 0)
		rows, err = tx.Query(ctx, `SELECT id FROM iam.iam_group
			WHERE parent_group_id=$1 AND status <> 'deleted'`, groupID)
		if err != nil {
			return mapError(err)
		}
		for rows.Next() {
			var childID uuid.UUID
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return mapError(err)
			}
			children = append(children, childID)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return mapError(err)
		}

		// Inclusions may point at this group from either side; remove the links
		// and project the resulting membership changes before the group goes.
		incRows, err := tx.Query(ctx, `SELECT id FROM iam.iam_group_inclusion
			WHERE target_group_id=$1 OR source_group_id=$1`, groupID)
		if err != nil {
			return mapError(err)
		}
		incIDs := []uuid.UUID{}
		for incRows.Next() {
			var id uuid.UUID
			if err := incRows.Scan(&id); err != nil {
				incRows.Close()
				return err
			}
			incIDs = append(incIDs, id)
		}
		incRows.Close()
		if err := incRows.Err(); err != nil {
			return mapError(err)
		}
		for _, id := range incIDs {
			if err := deleteInclusionTx(ctx, tx, id, actor); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group
			SET status='deleted', parent_group_id=NULL,
			    code = left(code, 78) || '~del-' || substring(id::text, 1, 12)
			WHERE id=$1`, groupID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group_role_binding
			SET status='revoked' WHERE group_id=$1 AND status='active'`, groupID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group_member
			SET status='disabled' WHERE group_id=$1 AND status='active'`, groupID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group
			SET parent_group_id=NULL WHERE parent_group_id=$1`, groupID); err != nil {
			return mapError(err)
		}

		for _, b := range bindings {
			payload := map[string]any{
				"binding_id": b.id, "group_id": groupID, "platform_id": platformID,
				"role_id": b.roleID, "scope_type": b.scopeType, "scope_id": b.scopeID,
			}
			if err := auditAndOutbox(ctx, tx, actor, "GROUP_ROLE_REVOKED", "GROUP", groupID,
				payload, "GROUP_ROLE_REVOKED", "GROUP", groupID); err != nil {
				return err
			}
		}
		for _, userID := range members {
			if err := auditAndOutbox(ctx, tx, actor, "GROUP_MEMBER_REMOVED", "GROUP", groupID,
				map[string]any{"platform_id": platformID, "group_id": groupID, "user_id": userID},
				"GROUP_MEMBER_REMOVED", "GROUP", groupID); err != nil {
				return err
			}
		}
		if g.ParentGroupID != nil {
			if err := auditAndOutbox(ctx, tx, actor, "GROUP_PARENT_REMOVED", "GROUP", groupID,
				map[string]any{"group_id": groupID, "parent_group_id": *g.ParentGroupID},
				"GROUP_PARENT_REMOVED", "GROUP", groupID); err != nil {
				return err
			}
		}
		for _, childID := range children {
			if err := auditAndOutbox(ctx, tx, actor, "GROUP_PARENT_REMOVED", "GROUP", childID,
				map[string]any{"group_id": childID, "parent_group_id": groupID},
				"GROUP_PARENT_REMOVED", "GROUP", childID); err != nil {
				return err
			}
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_DELETED", "GROUP", groupID,
			map[string]any{"platform_id": platformID, "code": g.Code, "name": g.Name},
			"GROUP_DELETED", "GROUP", groupID)
	})
}
