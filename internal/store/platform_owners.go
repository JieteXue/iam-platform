package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

func platformSuperAdminRoleID(ctx context.Context, tx pgx.Tx, platformID uuid.UUID) (uuid.UUID, error) {
	var roleID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM iam.iam_role WHERE platform_id=$1 AND is_super_admin=true`, platformID).Scan(&roleID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, mapError(err)
	}
	return roleID, nil
}

func (s *Store) ListPlatformOwners(ctx context.Context, platformID uuid.UUID) ([]model.PlatformOwner, error) {
	roleID, err := func() (uuid.UUID, error) {
		var id uuid.UUID
		err := s.pool.QueryRow(ctx, `SELECT id FROM iam.iam_role WHERE platform_id=$1 AND is_super_admin=true`, platformID).Scan(&id)
		return id, err
	}()
	if err != nil {
		if err == pgx.ErrNoRows {
			return []model.PlatformOwner{}, nil
		}
		return nil, mapError(err)
	}
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username), COALESCE(u.email,''), b.created_at,
			(u.id = (SELECT primary_owner_id FROM iam.iam_platform WHERE id=$2))
		FROM iam.iam_user_role_binding b
		JOIN iam.iam_user u ON u.id=b.user_id
		WHERE b.role_id=$1 AND b.platform_id=$2 AND b.status='active' AND b.scope_type='GLOBAL'
		ORDER BY b.created_at`, roleID, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.PlatformOwner, 0)
	for rows.Next() {
		var o model.PlatformOwner
		if err := rows.Scan(&o.UserID, &o.Username, &o.DisplayName, &o.Email, &o.Since, &o.Primary); err != nil {
			return nil, mapError(err)
		}
		out = append(out, o)
	}
	return out, mapError(rows.Err())
}

func (s *Store) AddPlatformOwner(ctx context.Context, platformID, userID uuid.UUID, actor string) (model.PlatformOwner, error) {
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
			return fmt.Errorf("%w: owner user is disabled", ErrValidation)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_user_role_binding
			(user_id, platform_id, role_id, scope_type, created_by)
			VALUES ($1,$2,$3,'GLOBAL',$4)
			ON CONFLICT DO NOTHING`, userID, platformID, roleID, actor); err != nil {
			return mapError(err)
		}
		// Only a person can be the primary administrator, never a machine
		// identity created by create-platform-ops.sh.
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET primary_owner_id=$2
			WHERE id=$1 AND primary_owner_id IS NULL
			  AND EXISTS (SELECT 1 FROM iam.iam_user u WHERE u.id=$2
			              AND u.username NOT LIKE 'svc-%' AND COALESCE(u.email,'') NOT LIKE '%@iam.local')`,
			platformID, userID); err != nil {
			return mapError(err)
		}
		err = tx.QueryRow(ctx, `SELECT u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username), COALESCE(u.email,''), b.created_at,
				(u.id = (SELECT primary_owner_id FROM iam.iam_platform WHERE id=$3))
			FROM iam.iam_user_role_binding b JOIN iam.iam_user u ON u.id=b.user_id
			WHERE b.user_id=$1 AND b.role_id=$2 AND b.platform_id=$3 AND b.status='active'
			  AND b.scope_type='GLOBAL'`, userID, roleID, platformID).
			Scan(&out.UserID, &out.Username, &out.DisplayName, &out.Email, &out.Since, &out.Primary)
		if err != nil {
			return mapError(err)
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_OWNER_ADDED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "user_id": userID},
			"PLATFORM_OWNER_ADDED", "PLATFORM", platformID)
	})
	return out, err
}

func (s *Store) RemovePlatformOwner(ctx context.Context, platformID, userID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		roleID, err := platformSuperAdminRoleID(ctx, tx, platformID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, platformID.String()); err != nil {
			return mapError(err)
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM iam.iam_user_role_binding
			WHERE role_id=$1 AND platform_id=$2 AND status='active' AND scope_type='GLOBAL'`, roleID, platformID).Scan(&count); err != nil {
			return mapError(err)
		}
		if count <= 1 {
			return fmt.Errorf("%w: platform must keep at least one owner", ErrValidation)
		}
		var primary uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT COALESCE(primary_owner_id, '00000000-0000-0000-0000-000000000000') FROM iam.iam_platform WHERE id=$1`, platformID).Scan(&primary); err != nil {
			return mapError(err)
		}
		if primary == userID {
			return fmt.Errorf("%w: the primary owner must hand the role over before leaving", ErrValidation)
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
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_OWNER_REMOVED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "user_id": userID},
			"PLATFORM_OWNER_REMOVED", "PLATFORM", platformID)
	})
}
