package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// A platform has one 平台主管理员 (primary owner) and any number of 平台管理员
// (super admins it appointed). Only the primary owner may appoint, remove or
// hand over administrators.

func (s *Store) IsPlatformPrimaryOwner(ctx context.Context, userID, platformID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(primary_owner_id=$2, false) FROM iam.iam_platform WHERE id=$1`,
		platformID, userID).Scan(&ok)
	if err != nil {
		return false, mapError(err)
	}
	return ok, nil
}

// AddPlatformAdmin grants the platform super_admin role to someone else. It
// never changes who the primary owner is.
func (s *Store) AddPlatformAdmin(ctx context.Context, platformID, userID uuid.UUID, actor string) (model.PlatformOwner, error) {
	var out model.PlatformOwner
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		roleID, err := platformSuperAdminRoleID(ctx, tx, platformID)
		if err != nil {
			return err
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_user WHERE id=$1 FOR SHARE`, userID).Scan(&status); err != nil {
			return mapError(err)
		}
		if status != "active" {
			return fmt.Errorf("%w: the person is not an active account", ErrValidation)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_user_role_binding
			(user_id, platform_id, role_id, scope_type, created_by)
			VALUES ($1,$2,$3,'GLOBAL',$4)
			ON CONFLICT DO NOTHING`, userID, platformID, roleID, actor); err != nil {
			return mapError(err)
		}
		if err := tx.QueryRow(ctx, `SELECT u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username), COALESCE(u.email,''), b.created_at,
				(u.id = (SELECT primary_owner_id FROM iam.iam_platform WHERE id=$3))
			FROM iam.iam_user_role_binding b JOIN iam.iam_user u ON u.id=b.user_id
			WHERE b.user_id=$1 AND b.role_id=$2 AND b.platform_id=$3 AND b.status='active' AND b.scope_type='GLOBAL'`,
			userID, roleID, platformID).
			Scan(&out.UserID, &out.Username, &out.DisplayName, &out.Email, &out.Since, &out.Primary); err != nil {
			return mapError(err)
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_ADMIN_ADDED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "user_id": userID},
			"PLATFORM_ADMIN_ADDED", "PLATFORM", platformID)
	})
	return out, err
}

// RemovePlatformAdmin drops an administrator. The primary owner cannot be
// removed this way — it has to hand the role over first.
func (s *Store) RemovePlatformAdmin(ctx context.Context, platformID, userID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		roleID, err := platformSuperAdminRoleID(ctx, tx, platformID)
		if err != nil {
			return err
		}
		var primary uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT COALESCE(primary_owner_id, '00000000-0000-0000-0000-000000000000') FROM iam.iam_platform WHERE id=$1`, platformID).Scan(&primary); err != nil {
			return mapError(err)
		}
		if primary == userID {
			return fmt.Errorf("%w: the primary owner must hand the role over first", ErrValidation)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM iam.iam_user_role_binding
			WHERE user_id=$1 AND role_id=$2 AND platform_id=$3 AND status='active' AND scope_type='GLOBAL'`,
			userID, roleID, platformID)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_ADMIN_REMOVED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "user_id": userID},
			"PLATFORM_ADMIN_REMOVED", "PLATFORM", platformID)
	})
}

// TransferPlatformPrimaryOwner hands the 平台主管理员 role to another
// administrator of the same platform. The previous primary owner stays on as an
// ordinary administrator.
func (s *Store) TransferPlatformPrimaryOwner(ctx context.Context, platformID, fromID, toID uuid.UUID, actor string) (model.PlatformOwner, error) {
	var out model.PlatformOwner
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		roleID, err := platformSuperAdminRoleID(ctx, tx, platformID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, platformID.String()); err != nil {
			return mapError(err)
		}
		// The successor must already administer this platform.
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_user_role_binding
			WHERE user_id=$1 AND role_id=$2 AND platform_id=$3 AND status='active' AND scope_type='GLOBAL')`,
			toID, roleID, platformID).Scan(&exists); err != nil {
			return mapError(err)
		}
		if !exists {
			return fmt.Errorf("%w: the successor must be an administrator of this platform first", ErrValidation)
		}
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET primary_owner_id=$2
			WHERE id=$1 AND COALESCE(primary_owner_id, '00000000-0000-0000-0000-000000000000')=$3`,
			platformID, toID, fromID)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: you are not the primary owner any more", ErrConflict)
		}
		if err := tx.QueryRow(ctx, `SELECT u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username), COALESCE(u.email,''), b.created_at, true
			FROM iam.iam_user_role_binding b JOIN iam.iam_user u ON u.id=b.user_id
			WHERE b.user_id=$1 AND b.role_id=$2 AND b.platform_id=$3 AND b.status='active' AND b.scope_type='GLOBAL'`,
			toID, roleID, platformID).
			Scan(&out.UserID, &out.Username, &out.DisplayName, &out.Email, &out.Since, &out.Primary); err != nil {
			return mapError(err)
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_PRIMARY_OWNER_TRANSFERRED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "from": fromID, "to": toID},
			"PLATFORM_PRIMARY_OWNER_TRANSFERRED", "PLATFORM", platformID)
	})
	return out, err
}
