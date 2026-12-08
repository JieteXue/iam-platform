package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

const roleColumns = `id, platform_id, code, name, description, status, is_super_admin,
	(SELECT count(*) FROM iam.iam_role_permission rp WHERE rp.role_id = iam.iam_role.id),
	(SELECT count(DISTINCT b.user_id) + (SELECT count(DISTINCT gb.group_id) FROM iam.iam_group_role_binding gb
		WHERE gb.role_id = iam.iam_role.id AND gb.status = 'active')
	 FROM iam.iam_user_role_binding b WHERE b.role_id = iam.iam_role.id AND b.status = 'active'),
	created_at, updated_at`
const permissionColumns = `id, platform_id, code, name, resource_type, action, status, created_at`
const resourceColumns = `id, platform_id, resource_type, code, name, parent_id, status, created_at`

func scanRole(row pgx.Row) (model.Role, error) {
	var r model.Role
	err := row.Scan(&r.ID, &r.PlatformID, &r.Code, &r.Name, &r.Description, &r.Status, &r.IsSuperAdmin, &r.PermissionCount, &r.BindingCount, &r.CreatedAt, &r.UpdatedAt)
	return r, mapError(err)
}

func scanPermission(row pgx.Row) (model.Permission, error) {
	var p model.Permission
	err := row.Scan(&p.ID, &p.PlatformID, &p.Code, &p.Name, &p.ResourceType, &p.Action, &p.Status, &p.CreatedAt)
	return p, mapError(err)
}

func scanResource(row pgx.Row) (model.Resource, error) {
	var r model.Resource
	err := row.Scan(&r.ID, &r.PlatformID, &r.ResourceType, &r.Code, &r.Name, &r.ParentID, &r.Status, &r.CreatedAt)
	return r, mapError(err)
}

func (s *Store) ListRoles(ctx context.Context, platformID uuid.UUID) ([]model.Role, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+roleColumns+` FROM iam.iam_role WHERE platform_id=$1 ORDER BY code`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Role, 0)
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

func (s *Store) CreateRole(ctx context.Context, platformID uuid.UUID, in model.CreateRoleInput, actor string) (model.Role, error) {
	if err := validateCode("role code", in.Code); err != nil {
		return model.Role{}, err
	}
	var r model.Role
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var platformStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_platform WHERE id=$1 FOR SHARE`, platformID).Scan(&platformStatus); err != nil {
			return mapError(err)
		}
		if platformStatus != "active" {
			return fmt.Errorf("%w: platform is disabled", ErrValidation)
		}
		row := tx.QueryRow(ctx, `INSERT INTO iam.iam_role(platform_id, code, name, description)
			VALUES ($1,$2,$3,$4) RETURNING `+roleColumns, platformID, in.Code, in.Name, in.Description)
		var err error
		r, err = scanRole(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "ROLE_CREATED", "ROLE", r.ID,
			map[string]any{"platform_id": platformID, "code": r.Code, "name": r.Name},
			"ROLE_CREATED", "ROLE", r.ID)
	})
	return r, err
}

func (s *Store) GetRole(ctx context.Context, id uuid.UUID) (model.Role, error) {
	return scanRole(s.pool.QueryRow(ctx, `SELECT `+roleColumns+` FROM iam.iam_role WHERE id=$1`, id))
}

func (s *Store) ListRolePermissions(ctx context.Context, roleID uuid.UUID) ([]model.Permission, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id, p.platform_id, p.code, p.name, p.resource_type, p.action, p.status, p.created_at
		FROM iam.iam_permission p JOIN iam.iam_role_permission rp ON rp.permission_id=p.id
		WHERE rp.role_id=$1 ORDER BY p.code`, roleID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Permission, 0)
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, mapError(rows.Err())
}

func (s *Store) SetRolePermissions(ctx context.Context, roleID uuid.UUID, permissionIDs []uuid.UUID, actor string) ([]model.Permission, error) {
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var platformID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT platform_id FROM iam.iam_role WHERE id=$1 FOR UPDATE`, roleID).Scan(&platformID); err != nil {
			return mapError(err)
		}
		// Every id must exist *and* belong to this platform. Comparing the count
		// of matches covers both: a foreign id and a nonexistent id both make the
		// counts differ, instead of leaking a foreign-key error.
		var matched int
		if err := tx.QueryRow(ctx, `SELECT count(DISTINCT id) FROM iam.iam_permission
			WHERE id = ANY($1) AND platform_id = $2`, permissionIDs, platformID).Scan(&matched); err != nil {
			return mapError(err)
		}
		unique := map[uuid.UUID]bool{}
		for _, id := range permissionIDs {
			unique[id] = true
		}
		if matched != len(unique) {
			return fmt.Errorf("%w: every permission must exist and belong to the platform", ErrValidation)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_role_permission WHERE role_id=$1`, roleID); err != nil {
			return mapError(err)
		}
		for _, pid := range permissionIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_role_permission(role_id, permission_id) VALUES ($1,$2)`, roleID, pid); err != nil {
				return mapError(err)
			}
		}
		// auditAndOutbox bumps both authz_version and policy_version.
		return auditAndOutbox(ctx, tx, actor, "ROLE_PERMISSIONS_SET", "ROLE", roleID,
			map[string]any{"platform_id": platformID, "role_id": roleID, "permissions": permissionIDs},
			"ROLE_PERMISSIONS_SET", "ROLE", roleID)
	})
	if err != nil {
		return nil, err
	}
	return s.ListRolePermissions(ctx, roleID)
}

func (s *Store) ListPermissions(ctx context.Context, platformID uuid.UUID) ([]model.Permission, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+permissionColumns+` FROM iam.iam_permission WHERE platform_id=$1 ORDER BY code`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Permission, 0)
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, mapError(rows.Err())
}

func (s *Store) CreatePermission(ctx context.Context, platformID uuid.UUID, in model.CreatePermissionInput, actor string) (model.Permission, error) {
	if err := validateCode("permission code", in.Code); err != nil {
		return model.Permission{}, err
	}
	var p model.Permission
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `INSERT INTO iam.iam_permission(platform_id, code, name, resource_type, action)
			VALUES ($1,$2,$3,$4,$5) RETURNING `+permissionColumns,
			platformID, in.Code, in.Name, in.ResourceType, in.Action)
		var err error
		p, err = scanPermission(row)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_role_permission(role_id, permission_id)
			SELECT id, $2 FROM iam.iam_role WHERE platform_id=$1 AND is_super_admin=true
			ON CONFLICT DO NOTHING`, platformID, p.ID); err != nil {
			return mapError(err)
		}
		return auditAndOutbox(ctx, tx, actor, "PERMISSION_CREATED", "PERMISSION", p.ID,
			map[string]any{"platform_id": platformID, "code": p.Code},
			"PERMISSION_CREATED", "PERMISSION", p.ID)
	})
	return p, err
}

func (s *Store) ListResources(ctx context.Context, platformID uuid.UUID, resourceType string) ([]model.Resource, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+resourceColumns+` FROM iam.iam_resource
		WHERE platform_id=$1 AND ($2='' OR resource_type=$2) ORDER BY resource_type, code`, platformID, resourceType)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Resource, 0)
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

func (s *Store) CreateResource(ctx context.Context, platformID uuid.UUID, in model.CreateResourceInput, actor string) (model.Resource, error) {
	if err := validateCode("resource code", in.Code); err != nil {
		return model.Resource{}, err
	}
	var r model.Resource
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if in.ParentID != nil {
			var parentPlatform uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT platform_id FROM iam.iam_resource WHERE id=$1`, *in.ParentID).Scan(&parentPlatform); err != nil {
				return mapError(err)
			}
			if parentPlatform != platformID {
				return ErrValidation
			}
		}
		row := tx.QueryRow(ctx, `INSERT INTO iam.iam_resource(platform_id, resource_type, code, name, parent_id)
			VALUES ($1,$2,$3,$4,$5) RETURNING `+resourceColumns,
			platformID, in.ResourceType, in.Code, in.Name, in.ParentID)
		var err error
		r, err = scanResource(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "RESOURCE_CREATED", "RESOURCE", r.ID,
			map[string]any{"platform_id": platformID, "type": r.ResourceType, "code": r.Code},
			"RESOURCE_CREATED", "RESOURCE", r.ID)
	})
	return r, err
}

// UpdateRole renames a role and/or edits its description. The code and the
// super-administrator role are immutable.
func (s *Store) UpdateRole(ctx context.Context, platformID, roleID uuid.UUID, in model.UpdateRoleInput, actor string) (model.Role, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return model.Role{}, fmt.Errorf("%w: name is required", ErrValidation)
	}
	var out model.Role
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var isSuper bool
		if err := tx.QueryRow(ctx, `SELECT is_super_admin FROM iam.iam_role WHERE id=$1 AND platform_id=$2 FOR UPDATE`,
			roleID, platformID).Scan(&isSuper); err != nil {
			return mapError(err)
		}
		if isSuper {
			return fmt.Errorf("%w: the super administrator role cannot be renamed", ErrValidation)
		}
		var err error
		out, err = scanRole(tx.QueryRow(ctx, `UPDATE iam.iam_role SET name=$3, description=$4
			WHERE id=$1 AND platform_id=$2 RETURNING `+roleColumns,
			roleID, platformID, in.Name, strings.TrimSpace(in.Description)))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "ROLE_UPDATED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "role_id": roleID, "name": in.Name})
	})
	return out, err
}

// DeleteRole removes a role that is not the super-administrator role and is
// not held by anybody; callers must revoke bindings first (conflict otherwise).
func (s *Store) DeleteRole(ctx context.Context, platformID, roleID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var isSuper bool
		var code, name string
		if err := tx.QueryRow(ctx, `SELECT is_super_admin, code, name FROM iam.iam_role
			WHERE id=$1 AND platform_id=$2 FOR UPDATE`, roleID, platformID).Scan(&isSuper, &code, &name); err != nil {
			return mapError(err)
		}
		if isSuper {
			return fmt.Errorf("%w: the super administrator role cannot be deleted", ErrValidation)
		}
		var held int
		if err := tx.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM iam.iam_user_role_binding WHERE role_id=$1 AND status='active')
			     + (SELECT count(*) FROM iam.iam_group_role_binding WHERE role_id=$1 AND status='active')`,
			roleID).Scan(&held); err != nil {
			return mapError(err)
		}
		if held > 0 {
			return fmt.Errorf("%w: role is held by %d principal(s); revoke those bindings first", ErrConflict, held)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_role_permission WHERE role_id=$1`, roleID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_role WHERE id=$1 AND platform_id=$2`, roleID, platformID); err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "ROLE_DELETED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "role_id": roleID, "code": code, "name": name})
	})
}

// UpdatePermission renames a permission; the code/resource/action triple stays.
func (s *Store) UpdatePermission(ctx context.Context, platformID, permissionID uuid.UUID, in model.UpdatePermissionInput, actor string) (model.Permission, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return model.Permission{}, fmt.Errorf("%w: name is required", ErrValidation)
	}
	var out model.Permission
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanPermission(tx.QueryRow(ctx, `UPDATE iam.iam_permission SET name=$3
			WHERE id=$1 AND platform_id=$2 RETURNING `+permissionColumns, permissionID, platformID, in.Name))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "PERMISSION_UPDATED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "permission_id": permissionID, "name": in.Name})
	})
	return out, err
}

// DeletePermission removes a permission no role grants; roles must drop it
// first (conflict otherwise).
func (s *Store) DeletePermission(ctx context.Context, platformID, permissionID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var code, name string
		if err := tx.QueryRow(ctx, `SELECT code, name FROM iam.iam_permission
			WHERE id=$1 AND platform_id=$2 FOR UPDATE`, permissionID, platformID).Scan(&code, &name); err != nil {
			return mapError(err)
		}
		var used int
		// The super-administrator role holds every permission implicitly; its
		// bookkeeping grant must not block deleting an otherwise unused one.
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM iam.iam_role_permission rp
			JOIN iam.iam_role r ON r.id = rp.role_id
			WHERE rp.permission_id=$1 AND r.is_super_admin=false`, permissionID).Scan(&used); err != nil {
			return mapError(err)
		}
		if used > 0 {
			return fmt.Errorf("%w: permission is granted by %d role(s); remove it from them first", ErrConflict, used)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_permission WHERE id=$1 AND platform_id=$2`, permissionID, platformID); err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "PERMISSION_DELETED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "permission_id": permissionID, "code": code, "name": name})
	})
}
