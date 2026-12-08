package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// SetGroupStatus enables or disables a group (cascades to authorization because
// every decision query joins an active group).
func (s *Store) SetGroupStatus(ctx context.Context, groupID uuid.UUID, status, actor string) (model.Group, error) {
	var g model.Group
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_group SET status=$2 WHERE id=$1`, groupID, status)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		g, err = scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE g.id=$1`, groupID))
		if err != nil {
			return err
		}
		platform, err := groupPlatformID(ctx, tx, groupID)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_STATUS_CHANGED", "GROUP", g.ID,
			map[string]any{"platform_id": platform, "code": g.Code, "status": status},
			"GROUP_STATUS_CHANGED", "GROUP", g.ID)
	})
	return g, err
}

// SetRoleStatus enables or disables a platform role.
func (s *Store) SetRoleStatus(ctx context.Context, roleID uuid.UUID, status, actor string) (model.Role, error) {
	var r model.Role
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var isSuper bool
		if err := tx.QueryRow(ctx, `SELECT is_super_admin FROM iam.iam_role WHERE id=$1 FOR UPDATE`, roleID).Scan(&isSuper); err != nil {
			return mapError(err)
		}
		if isSuper && status != "active" {
			return fmt.Errorf("%w: the platform super administrator role cannot be disabled", ErrValidation)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_role SET status=$2 WHERE id=$1`, roleID, status); err != nil {
			return mapError(err)
		}
		var err error
		r, err = scanRole(tx.QueryRow(ctx, `SELECT `+roleColumns+` FROM iam.iam_role WHERE id=$1`, roleID))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "ROLE_STATUS_CHANGED", "ROLE", r.ID,
			map[string]any{"platform_id": r.PlatformID, "code": r.Code, "status": status},
			"ROLE_STATUS_CHANGED", "ROLE", r.ID)
	})
	return r, err
}

// SetPlatformStatus enables or disables a platform; Check() denies disabled
// platforms immediately.
func (s *Store) SetPlatformStatus(ctx context.Context, platformID uuid.UUID, status, actor string) (model.Platform, error) {
	var p model.Platform
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET status=$2 WHERE id=$1`, platformID, status)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		p, err = scanPlatform(tx.QueryRow(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p WHERE p.id=$1`, platformID))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_STATUS_CHANGED", "PLATFORM", p.ID,
			map[string]any{"platform_id": p.ID, "code": p.Code, "status": status},
			"PLATFORM_STATUS_CHANGED", "PLATFORM", p.ID)
	})
	return p, err
}

// SetPermissionStatus enables or disables a permission. Disabled permissions are
// ignored by authorization checks and by effective-permission listings.
func (s *Store) SetPermissionStatus(ctx context.Context, permissionID uuid.UUID, status, actor string) (model.Permission, error) {
	var p model.Permission
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_permission SET status=$2 WHERE id=$1`, permissionID, status)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		p, err = scanPermission(tx.QueryRow(ctx, `SELECT `+permissionColumns+` FROM iam.iam_permission WHERE id=$1`, permissionID))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "PERMISSION_STATUS_CHANGED", "PERMISSION", p.ID,
			map[string]any{"platform_id": p.PlatformID, "code": p.Code, "status": status},
			"PERMISSION_STATUS_CHANGED", "PERMISSION", p.ID)
	})
	return p, err
}

// SetResourceStatus enables or disables a resource. Disabled resources cannot be
// used as an authorization scope (checks scoped to them are denied).
func (s *Store) SetResourceStatus(ctx context.Context, resourceID uuid.UUID, status, actor string) (model.Resource, error) {
	var r model.Resource
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_resource SET status=$2 WHERE id=$1`, resourceID, status)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		r, err = scanResource(tx.QueryRow(ctx, `SELECT `+resourceColumns+` FROM iam.iam_resource WHERE id=$1`, resourceID))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "RESOURCE_STATUS_CHANGED", "RESOURCE", r.ID,
			map[string]any{"platform_id": r.PlatformID, "code": r.Code, "status": status},
			"RESOURCE_STATUS_CHANGED", "RESOURCE", r.ID)
	})
	return r, err
}

// GetPermission and GetResource exist for platform-scope checks in handlers.
func (s *Store) GetPermission(ctx context.Context, id uuid.UUID) (model.Permission, error) {
	return scanPermission(s.pool.QueryRow(ctx, `SELECT `+permissionColumns+` FROM iam.iam_permission WHERE id=$1`, id))
}

func (s *Store) GetResource(ctx context.Context, id uuid.UUID) (model.Resource, error) {
	return scanResource(s.pool.QueryRow(ctx, `SELECT `+resourceColumns+` FROM iam.iam_resource WHERE id=$1`, id))
}
