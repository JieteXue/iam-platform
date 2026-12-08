package store

import (
	"context"
	"fmt"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MoveGroup re-parents a group inside its platform. A nil parent puts it at the
// platform root. Nesting keeps the ancestor bindings inherited by descendants;
// the trigger refuses cycles and cross-platform parents.
func (s *Store) MoveGroup(ctx context.Context, platformID, groupID uuid.UUID, parentID *uuid.UUID, actor string) (model.Group, error) {
	var out model.Group
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var oldParent *uuid.UUID
		var status string
		if err := tx.QueryRow(ctx, `SELECT parent_group_id, status FROM iam.iam_group WHERE id=$1 FOR UPDATE`, groupID).
			Scan(&oldParent, &status); err != nil {
			return mapError(err)
		}
		if status != "active" {
			return fmt.Errorf("%w: group is not active", ErrValidation)
		}
		if parentID != nil {
			var parentStatus string
			var parentPlatform *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT status, platform_id FROM iam.iam_group WHERE id=$1 FOR SHARE`, *parentID).
				Scan(&parentStatus, &parentPlatform); err != nil {
				return mapError(err)
			}
			if parentStatus != "active" {
				return fmt.Errorf("%w: parent group is not active", ErrValidation)
			}
			if parentPlatform == nil || *parentPlatform != platformID {
				return fmt.Errorf("%w: parent group belongs to another platform", ErrValidation)
			}
		}
		if parentID != nil {
			var cycle bool
			if err := tx.QueryRow(ctx, `WITH RECURSIVE up AS (
					SELECT id, parent_group_id FROM iam.iam_group WHERE id=$1
					UNION ALL
					SELECT g.id, g.parent_group_id FROM iam.iam_group g JOIN up ON g.id = up.parent_group_id
				) SELECT EXISTS(SELECT 1 FROM up WHERE id=$2)`, *parentID, groupID).Scan(&cycle); err != nil {
				return mapError(err)
			}
			if cycle {
				return fmt.Errorf("%w: a group cannot move under itself or its own descendant", ErrValidation)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group SET parent_group_id=$2 WHERE id=$1`, groupID, parentID); err != nil {
			return mapError(err)
		}
		var err error
		out, err = scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE g.id=$1`, groupID))
		if err != nil {
			return err
		}
		platformRef, perr := groupPlatformID(ctx, tx, groupID)
		if perr != nil {
			return perr
		}
		detail := map[string]any{"platform_id": platformRef, "group_id": groupID, "old_parent_id": oldParent, "parent_group_id": parentID}
		return auditAndOutbox(ctx, tx, actor, "GROUP_PARENT_SET", "GROUP", groupID,
			detail, "GROUP_PARENT_SET", "GROUP", groupID)
	})
	return out, err
}

// DuplicateGroup creates a copy of a group (same platform and parent) with the
// given code/name, its members and its role bindings. Child groups are not
// copied — they belong to their own place in the tree.
func (s *Store) DuplicateGroup(ctx context.Context, platformID, sourceID uuid.UUID, code, name, actor string) (model.Group, error) {
	var out model.Group
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var groupType string
		var parentID *uuid.UUID
		var status string
		var isPublic bool
		var memberFilter []byte
		var sourcePlatform *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT group_type, parent_group_id, status, is_public, member_filter, platform_id FROM iam.iam_group WHERE id=$1`, sourceID).
			Scan(&groupType, &parentID, &status, &isPublic, &memberFilter, &sourcePlatform); err != nil {
			return mapError(err)
		}
		// A platform administrator may only duplicate a group of their own
		// platform; the API checked it, this keeps the store safe on its own.
		if sourcePlatform == nil || *sourcePlatform != platformID {
			return ErrNotFound
		}
		if status != "active" {
			return fmt.Errorf("%w: only an active group can be duplicated", ErrValidation)
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO iam.iam_group(code, name, group_type, platform_id, parent_group_id, description, is_public, member_filter)
			VALUES ($1,$2,$3,$4,$5,(SELECT description FROM iam.iam_group WHERE id=$6),$7,$8) RETURNING id`,
			code, name, groupType, platformID, parentID, sourceID, isPublic, filterJSONOrNil(memberFilter)).Scan(&id); err != nil {
			return mapError(err)
		}
		// Copy inclusions (LIVE/FROZEN) and any frozen snapshot members with them.
		if _, err := tx.Exec(ctx, `WITH ins AS (
			INSERT INTO iam.iam_group_inclusion(target_group_id, source_group_id, mode, created_by)
			SELECT $1, i.source_group_id, i.mode, $3
			FROM iam.iam_group_inclusion i
			JOIN iam.iam_group sg ON sg.id=i.source_group_id AND sg.status='active'
			WHERE i.target_group_id=$2
			RETURNING id, source_group_id, mode
		)
		INSERT INTO iam.iam_group_inclusion_member(inclusion_id, user_id)
		SELECT n.id, m.user_id
		FROM ins n
		JOIN iam.iam_group_inclusion o ON o.target_group_id=$2 AND o.source_group_id=n.source_group_id AND o.mode='FROZEN'
		JOIN iam.iam_group_inclusion_member m ON m.inclusion_id=o.id
		WHERE n.mode='FROZEN'`, id, sourceID, actor); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_group_member (group_id, user_id, expires_at)
			SELECT $1, m.user_id, m.expires_at FROM iam.iam_group_member m
			WHERE m.group_id=$2 AND m.status='active'
			ON CONFLICT DO NOTHING`, id, sourceID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_group_role_binding
			(group_id, platform_id, role_id, scope_type, scope_id, valid_from, valid_until, created_by)
			SELECT $1, b.platform_id, b.role_id, b.scope_type, b.scope_id, b.valid_from, b.valid_until, $3
			FROM iam.iam_group_role_binding b WHERE b.group_id=$2 AND b.status='active'`, id, sourceID, actor); err != nil {
			return mapError(err)
		}
		var err error
		out, err = scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE g.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_CREATED", "GROUP", id,
			map[string]any{"platform_id": platformID, "code": code, "name": name, "duplicated_from": sourceID},
			"GROUP_CREATED", "GROUP", id)
	})
	return out, err
}

// GroupVisibleInScope reports whether a platform administrator may reference a
// group in a member filter: their own platform's group, or a public global one.
func (s *Store) GroupVisibleInScope(ctx context.Context, groupID, platformID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_group g
		WHERE g.id=$1 AND g.status<>'deleted'
		  AND (g.platform_id=$2 OR (g.group_type='GLOBAL' AND g.is_public)))`,
		groupID, platformID).Scan(&ok)
	return ok, mapError(err)
}
