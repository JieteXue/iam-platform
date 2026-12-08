package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

const groupBindingSelect = `SELECT b.id, b.group_id, g.code, g.name, b.platform_id, p.code,
	b.role_id, r.code, r.name, b.scope_type, b.scope_id, b.status, b.valid_from, b.valid_until, b.created_by, b.created_at
	FROM iam.iam_group_role_binding b
	JOIN iam.iam_group g ON g.id=b.group_id
	JOIN iam.iam_platform p ON p.id=b.platform_id
	JOIN iam.iam_role r ON r.id=b.role_id`

const userBindingSelect = `SELECT b.id, b.user_id, u.username, u.display_name, b.platform_id, p.code,
	b.role_id, r.code, r.name, b.scope_type, b.scope_id, b.status, b.valid_from, b.valid_until, b.created_by, b.created_at
	FROM iam.iam_user_role_binding b
	JOIN iam.iam_user u ON u.id=b.user_id
	JOIN iam.iam_platform p ON p.id=b.platform_id
	JOIN iam.iam_role r ON r.id=b.role_id`

func scanGroupBinding(row pgx.Row) (model.GroupRoleBinding, error) {
	var b model.GroupRoleBinding
	err := row.Scan(&b.ID, &b.GroupID, &b.GroupCode, &b.GroupName, &b.PlatformID, &b.PlatformCode,
		&b.RoleID, &b.RoleCode, &b.RoleName, &b.ScopeType, &b.ScopeID, &b.Status, &b.ValidFrom, &b.ValidUntil, &b.CreatedBy, &b.CreatedAt)
	return b, mapError(err)
}

func scanUserBinding(row pgx.Row) (model.UserRoleBinding, error) {
	var b model.UserRoleBinding
	err := row.Scan(&b.ID, &b.UserID, &b.Username, &b.DisplayName, &b.PlatformID, &b.PlatformCode,
		&b.RoleID, &b.RoleCode, &b.RoleName, &b.ScopeType, &b.ScopeID, &b.Status, &b.ValidFrom, &b.ValidUntil, &b.CreatedBy, &b.CreatedAt)
	return b, mapError(err)
}

func normalizeScope(scope model.Scope) (string, *uuid.UUID, error) {
	t := strings.ToUpper(strings.TrimSpace(scope.Type))
	if t == "" {
		t = "GLOBAL"
	}
	switch t {
	case "GLOBAL":
		if scope.ID != nil {
			return "", nil, fmt.Errorf("%w: GLOBAL scope must not carry an id", ErrValidation)
		}
		return t, nil, nil
	case "PROJECT", "RESOURCE":
		if scope.ID == nil || *scope.ID == uuid.Nil {
			return "", nil, fmt.Errorf("%w: %s scope requires an id", ErrValidation, t)
		}
		return t, scope.ID, nil
	default:
		return "", nil, fmt.Errorf("%w: unsupported scope type %q", ErrValidation, scope.Type)
	}
}

func validateWindow(from time.Time, until *time.Time) error {
	if until != nil && !until.After(from) {
		return fmt.Errorf("%w: valid_until must be after valid_from", ErrValidation)
	}
	return nil
}

// validateScopeObject checks that the scope target exists and belongs to the target platform.
func validateScopeObject(ctx context.Context, tx pgx.Tx, platformID uuid.UUID, scopeType string, scopeID *uuid.UUID) error {
	if scopeType == "GLOBAL" {
		return nil
	}
	switch scopeType {
	case "PROJECT", "RESOURCE":
		var resourceType string
		if err := tx.QueryRow(ctx, `SELECT resource_type FROM iam.iam_resource WHERE id=$1 AND platform_id=$2 FOR SHARE`, *scopeID, platformID).Scan(&resourceType); err != nil {
			return mapError(err)
		}
		if scopeType == "PROJECT" && resourceType != "project" {
			return fmt.Errorf("%w: PROJECT scope requires a project resource", ErrValidation)
		}
	}
	return nil
}

func (s *Store) CreateGroupBinding(ctx context.Context, in model.CreateGroupBindingInput, actor string) (model.GroupRoleBinding, error) {
	scopeType, scopeID, err := normalizeScope(in.Scope)
	if err != nil {
		return model.GroupRoleBinding{}, err
	}
	validFrom := time.Now().UTC()
	if in.ValidFrom != nil {
		validFrom = in.ValidFrom.UTC()
	}
	if err := validateWindow(validFrom, in.ValidUntil); err != nil {
		return model.GroupRoleBinding{}, err
	}

	var out model.GroupRoleBinding
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var platformStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_platform WHERE id=$1 FOR SHARE`, in.PlatformID).Scan(&platformStatus); err != nil {
			return mapError(err)
		}
		if platformStatus != "active" {
			return fmt.Errorf("%w: platform is disabled", ErrValidation)
		}
		var rolePlatform uuid.UUID
		var roleStatus string
		if err := tx.QueryRow(ctx, `SELECT platform_id, status FROM iam.iam_role WHERE id=$1 FOR SHARE`, in.RoleID).Scan(&rolePlatform, &roleStatus); err != nil {
			return mapError(err)
		}
		if rolePlatform != in.PlatformID {
			return fmt.Errorf("%w: role does not belong to the target platform", ErrValidation)
		}
		if roleStatus != "active" {
			return fmt.Errorf("%w: role is disabled", ErrValidation)
		}
		var groupType string
		var groupPlatform *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT group_type, platform_id FROM iam.iam_group WHERE id=$1 AND status='active' FOR SHARE`, in.GroupID).
			Scan(&groupType, &groupPlatform); err != nil {
			return mapError(err)
		}
		if groupType == "PLATFORM" && (groupPlatform == nil || *groupPlatform != in.PlatformID) {
			return fmt.Errorf("%w: platform group cannot be bound to another platform", ErrValidation)
		}
		if err := validateScopeObject(ctx, tx, in.PlatformID, scopeType, scopeID); err != nil {
			return err
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_group_role_binding
			(group_id, platform_id, role_id, scope_type, scope_id, valid_from, valid_until, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			in.GroupID, in.PlatformID, in.RoleID, scopeType, scopeID, validFrom, in.ValidUntil, actor).Scan(&id)
		if err != nil {
			return mapError(err)
		}
		out, err = scanGroupBinding(tx.QueryRow(ctx, groupBindingSelect+` WHERE b.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_ROLE_BOUND", "GROUP", in.GroupID,
			map[string]any{"binding_id": id, "group_id": in.GroupID, "platform_id": in.PlatformID, "role_id": in.RoleID, "scope_type": scopeType, "scope_id": scopeID},
			"GROUP_ROLE_BOUND", "GROUP", in.GroupID)
	})
	return out, err
}

func (s *Store) CreateUserBinding(ctx context.Context, in model.CreateUserBindingInput, actor string) (model.UserRoleBinding, error) {
	scopeType, scopeID, err := normalizeScope(in.Scope)
	if err != nil {
		return model.UserRoleBinding{}, err
	}
	validFrom := time.Now().UTC()
	if in.ValidFrom != nil {
		validFrom = in.ValidFrom.UTC()
	}
	if err := validateWindow(validFrom, in.ValidUntil); err != nil {
		return model.UserRoleBinding{}, err
	}

	var out model.UserRoleBinding
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var platformStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_platform WHERE id=$1 FOR SHARE`, in.PlatformID).Scan(&platformStatus); err != nil {
			return mapError(err)
		}
		if platformStatus != "active" {
			return fmt.Errorf("%w: platform is disabled", ErrValidation)
		}
		var userStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_user WHERE id=$1 FOR SHARE`, in.UserID).Scan(&userStatus); err != nil {
			return mapError(err)
		}
		if userStatus != "active" {
			return fmt.Errorf("%w: user is disabled", ErrValidation)
		}
		var rolePlatform uuid.UUID
		var roleStatus string
		if err := tx.QueryRow(ctx, `SELECT platform_id, status FROM iam.iam_role WHERE id=$1 FOR SHARE`, in.RoleID).Scan(&rolePlatform, &roleStatus); err != nil {
			return mapError(err)
		}
		if rolePlatform != in.PlatformID {
			return fmt.Errorf("%w: role does not belong to the target platform", ErrValidation)
		}
		if roleStatus != "active" {
			return fmt.Errorf("%w: role is disabled", ErrValidation)
		}
		if err := validateScopeObject(ctx, tx, in.PlatformID, scopeType, scopeID); err != nil {
			return err
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_user_role_binding
			(user_id, platform_id, role_id, scope_type, scope_id, valid_from, valid_until, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			in.UserID, in.PlatformID, in.RoleID, scopeType, scopeID, validFrom, in.ValidUntil, actor).Scan(&id)
		if err != nil {
			return mapError(err)
		}
		out, err = scanUserBinding(tx.QueryRow(ctx, userBindingSelect+` WHERE b.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "USER_ROLE_BOUND", "USER", in.UserID,
			map[string]any{"binding_id": id, "user_id": in.UserID, "platform_id": in.PlatformID, "role_id": in.RoleID, "scope_type": scopeType, "scope_id": scopeID},
			"USER_ROLE_BOUND", "USER", in.UserID)
	})
	return out, err
}

func (s *Store) ListGroupBindings(ctx context.Context, groupID, platformID *uuid.UUID) ([]model.GroupRoleBinding, error) {
	rows, err := s.pool.Query(ctx, groupBindingSelect+`
		WHERE ($1::uuid IS NULL OR b.group_id=$1) AND ($2::uuid IS NULL OR b.platform_id=$2)
		ORDER BY b.created_at DESC, b.id`, groupID, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.GroupRoleBinding, 0)
	for rows.Next() {
		b, err := scanGroupBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, mapError(rows.Err())
}

func (s *Store) ListUserBindings(ctx context.Context, userID, platformID *uuid.UUID) ([]model.UserRoleBinding, error) {
	rows, err := s.pool.Query(ctx, userBindingSelect+`
		WHERE ($1::uuid IS NULL OR b.user_id=$1) AND ($2::uuid IS NULL OR b.platform_id=$2)
		ORDER BY b.created_at DESC, b.id`, userID, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.UserRoleBinding, 0)
	for rows.Next() {
		b, err := scanUserBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, mapError(rows.Err())
}

func (s *Store) RevokeGroupBinding(ctx context.Context, id uuid.UUID, actor string) (model.GroupRoleBinding, error) {
	var out model.GroupRoleBinding
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var groupID uuid.UUID
		if err := tx.QueryRow(ctx, `UPDATE iam.iam_group_role_binding SET status='revoked'
			WHERE id=$1 AND status='active' RETURNING group_id`, id).Scan(&groupID); err != nil {
			return mapError(err)
		}
		var err error
		out, err = scanGroupBinding(tx.QueryRow(ctx, groupBindingSelect+` WHERE b.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_ROLE_REVOKED", "GROUP", groupID,
			map[string]any{"binding_id": id, "group_id": groupID, "role_id": out.RoleID, "platform_id": out.PlatformID, "scope_type": out.ScopeType, "scope_id": out.ScopeID},
			"GROUP_ROLE_REVOKED", "GROUP", groupID)
	})
	return out, err
}

func (s *Store) RevokeUserBinding(ctx context.Context, id uuid.UUID, actor string) (model.UserRoleBinding, error) {
	var out model.UserRoleBinding
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var userID uuid.UUID
		if err := tx.QueryRow(ctx, `UPDATE iam.iam_user_role_binding SET status='revoked'
			WHERE id=$1 AND status='active' RETURNING user_id`, id).Scan(&userID); err != nil {
			return mapError(err)
		}
		var err error
		out, err = scanUserBinding(tx.QueryRow(ctx, userBindingSelect+` WHERE b.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "USER_ROLE_REVOKED", "USER", userID,
			map[string]any{"binding_id": id, "user_id": userID, "role_id": out.RoleID, "platform_id": out.PlatformID, "scope_type": out.ScopeType, "scope_id": out.ScopeID},
			"USER_ROLE_REVOKED", "USER", userID)
	})
	return out, err
}
