package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/model"
)

const platformColumns = `p.id, p.code, p.name, p.status,
	(SELECT r.id FROM iam.iam_role r WHERE r.platform_id=p.id AND r.is_super_admin LIMIT 1),
	p.primary_owner_id, p.requested_attributes,
	p.created_at, p.updated_at`

func scanPlatform(row pgx.Row) (model.Platform, error) {
	var p model.Platform
	err := row.Scan(&p.ID, &p.Code, &p.Name, &p.Status, &p.SuperAdminRoleID, &p.PrimaryOwnerID,
		&p.RequestedAttributes, &p.CreatedAt, &p.UpdatedAt)
	return p, mapError(err)
}

func (s *Store) ListPlatforms(ctx context.Context) ([]model.Platform, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p ORDER BY p.code`)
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

func (s *Store) CreatePlatform(ctx context.Context, in model.CreatePlatformInput, actor string) (model.Platform, error) {
	if len(in.OwnerUserIDs) == 0 {
		return model.Platform{}, fmt.Errorf("%w: at least one owner is required", ErrValidation)
	}
	seenOwners := map[uuid.UUID]bool{}
	owners := make([]uuid.UUID, 0, len(in.OwnerUserIDs))
	for _, id := range in.OwnerUserIDs {
		if id != uuid.Nil && !seenOwners[id] {
			seenOwners[id] = true
			owners = append(owners, id)
		}
	}
	if len(owners) == 0 {
		return model.Platform{}, fmt.Errorf("%w: at least one owner is required", ErrValidation)
	}
	var p model.Platform
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var platformID uuid.UUID
		var requested []string
		if in.RequestedAttributes != nil {
			requested = attributes.Expand(*in.RequestedAttributes)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO iam.iam_platform(code, name, requested_attributes)
			VALUES ($1,$2,$3) RETURNING id`, in.Code, in.Name, requested).Scan(&platformID); err != nil {
			return mapError(err)
		}
		var roleID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO iam.iam_role
			(platform_id, code, name, description, is_super_admin)
			VALUES ($1,'super_admin','Platform super administrator','',true)
			RETURNING id`, platformID).Scan(&roleID); err != nil {
			return mapError(err)
		}
		// The first owner is the platform's primary administrator; the rest are
		// administrators it can hand over to.
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET primary_owner_id=$2 WHERE id=$1`, platformID, owners[0]); err != nil {
			return mapError(err)
		}
		for _, ownerID := range owners {
			var userStatus string
			if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_user WHERE id=$1 FOR SHARE`, ownerID).Scan(&userStatus); err != nil {
				return mapError(err)
			}
			if userStatus != "active" {
				return fmt.Errorf("%w: owner user is disabled", ErrValidation)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_user_role_binding
				(user_id, platform_id, role_id, scope_type, created_by)
				VALUES ($1,$2,$3,'GLOBAL',$4)
				ON CONFLICT DO NOTHING`, ownerID, platformID, roleID, actor); err != nil {
				return mapError(err)
			}
		}
		var err error
		p, err = scanPlatform(tx.QueryRow(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p WHERE p.id=$1`, platformID))
		if err != nil {
			return err
		}
		detail := map[string]any{"platform_id": p.ID, "code": p.Code, "name": p.Name,
			"super_admin_role_id": roleID, "owner_user_ids": owners,
			"requested_attributes": p.RequestedAttributes}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_CREATED", "PLATFORM", p.ID,
			detail, "PLATFORM_CREATED", "PLATFORM", p.ID)
	})
	return p, err
}

func (s *Store) GetPlatform(ctx context.Context, id uuid.UUID) (model.Platform, error) {
	return scanPlatform(s.pool.QueryRow(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p WHERE p.id=$1`, id))
}

func (s *Store) GetPlatformByCode(ctx context.Context, code string) (model.Platform, error) {
	return scanPlatform(s.pool.QueryRow(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p WHERE p.code=$1`, code))
}

// RenamePlatform changes the display name. The code is the platform's identity
// (permission checks, OIDC client, machine client names) and never changes.
func (s *Store) RenamePlatform(ctx context.Context, id uuid.UUID, name, actor string) (model.Platform, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.Platform{}, fmt.Errorf("%w: name is required", ErrValidation)
	}
	var p model.Platform
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var old string
		if err := tx.QueryRow(ctx, `SELECT name FROM iam.iam_platform WHERE id=$1 FOR UPDATE`, id).Scan(&old); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET name=$2 WHERE id=$1`, id, name); err != nil {
			return mapError(err)
		}
		var err error
		p, err = scanPlatform(tx.QueryRow(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p WHERE p.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_RENAMED", "PLATFORM", id,
			map[string]any{"platform_id": id, "from": old, "to": name},
			"PLATFORM_UPDATED", "PLATFORM", id)
	})
	return p, err
}

// SetPlatformAttributes replaces the attribute allowlist. nil keeps the
// platform in legacy mode (full profile, Keycloak client untouched).
func (s *Store) SetPlatformAttributes(ctx context.Context, id uuid.UUID, attrs *[]string, actor string) (model.Platform, error) {
	var p model.Platform
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var before []string
		if err := tx.QueryRow(ctx, `SELECT requested_attributes FROM iam.iam_platform WHERE id=$1 FOR UPDATE`, id).Scan(&before); err != nil {
			return mapError(err)
		}
		var after []string
		if attrs != nil {
			after = attributes.Expand(*attrs)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET requested_attributes=$2 WHERE id=$1`, id, after); err != nil {
			return mapError(err)
		}
		var err error
		p, err = scanPlatform(tx.QueryRow(ctx, `SELECT `+platformColumns+` FROM iam.iam_platform p WHERE p.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_ATTRIBUTES_CHANGED", "PLATFORM", id,
			map[string]any{"platform_id": id, "from": before, "to": after, "code": p.Code},
			"PLATFORM_ATTRIBUTES_CHANGED", "PLATFORM", id)
	})
	return p, err
}
