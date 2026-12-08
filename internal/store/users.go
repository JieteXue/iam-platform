package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

const userColumns = `id, username, COALESCE(NULLIF(display_name,''), username), COALESCE(email,''), COALESCE(employee_id,''), status, email_verified, provisioned_by, last_login_at, created_at, updated_at`

// userColumnsU is userColumns qualified with the `u` alias for joins.
const userColumnsU = `u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username), COALESCE(u.email,''), COALESCE(u.employee_id,''), u.status, u.email_verified, u.provisioned_by, u.last_login_at, u.created_at, u.updated_at`

func scanUser(row pgx.Row) (model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.EmployeeID, &u.Status, &u.EmailVerified,
		&u.ProvisionedBy, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	return u, mapError(err)
}

func (s *Store) ListUsers(ctx context.Context, q, status string, limit, offset int) ([]model.User, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_user
		WHERE ($1 = '' OR username ILIKE '%'||$1||'%' OR display_name ILIKE '%'||$1||'%'
		       OR COALESCE(email,'') ILIKE '%'||$1||'%' OR COALESCE(employee_id,'') ILIKE '%'||$1||'%')
		  AND ($2 = '' OR status = $2)`, q, status).Scan(&total)
	if err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM iam.iam_user
		WHERE ($1 = '' OR username ILIKE '%'||$1||'%' OR display_name ILIKE '%'||$1||'%'
		       OR COALESCE(email,'') ILIKE '%'||$1||'%' OR COALESCE(employee_id,'') ILIKE '%'||$1||'%')
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at ASC, id ASC LIMIT $3 OFFSET $4`, q, status, limit, offset)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	users := make([]model.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, mapError(rows.Err())
}

func (s *Store) CreateUser(ctx context.Context, in model.CreateUserInput, actor string) (model.User, error) {
	in.Username = strings.TrimSpace(in.Username)
	if !ValidUsername(in.Username) {
		return model.User{}, fmt.Errorf("%w: username may use letters, digits and single hyphens only (no leading/trailing hyphen, max 39)", ErrValidation)
	}
	var u model.User
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `INSERT INTO iam.iam_user(username, display_name, email, employee_id, email_verified)
			VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),$5) RETURNING `+userColumns,
			in.Username, in.DisplayName, in.Email, strings.TrimSpace(in.EmployeeID),
			in.EmailVerified && strings.TrimSpace(in.Email) != "")
		var err error
		u, err = scanUser(row)
		if err != nil {
			return err
		}
		detail := map[string]any{"username": u.Username, "display_name": u.DisplayName}
		if issuer, subject := strings.TrimSpace(in.Issuer), strings.TrimSpace(in.Subject); issuer != "" && subject != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider)
				VALUES ($1,$2,$3,'keycloak')`, u.ID, issuer, subject); err != nil {
				return mapError(err)
			}
			detail["issuer"], detail["subject"] = issuer, subject
		}
		return auditAndOutbox(ctx, tx, actor, "USER_CREATED", "USER", u.ID, detail,
			"USER_CREATED", "USER", u.ID)
	})
	return u, err
}

func (s *Store) UsernameTaken(ctx context.Context, username string, exceptID uuid.UUID) (bool, error) {
	var taken bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM iam.iam_user WHERE lower(username)=lower($1) AND id<>$2)`, username, exceptID).Scan(&taken)
	return taken, mapError(err)
}

func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (model.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM iam.iam_user WHERE id=$1`, id))
}

func (s *Store) UpdateUser(ctx context.Context, id uuid.UUID, in model.UpdateUserInput, actor string) (model.User, error) {
	var u model.User
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE iam.iam_user SET
			display_name = COALESCE($2, display_name),
			email = CASE WHEN $3::text IS NULL THEN email ELSE NULLIF($3,'') END
			WHERE id=$1 RETURNING `+userColumns, id, in.DisplayName, in.Email)
		var err error
		u, err = scanUser(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "USER_UPDATED", "USER", u.ID,
			map[string]any{"username": u.Username, "display_name": u.DisplayName},
			"USER_UPDATED", "USER", u.ID)
	})
	return u, err
}

func (s *Store) DisableUser(ctx context.Context, id uuid.UUID, actor string) (model.User, error) {
	var u model.User
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE iam.iam_user SET status='disabled' WHERE id=$1 RETURNING `+userColumns, id)
		var err error
		u, err = scanUser(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "USER_DISABLED", "USER", u.ID,
			map[string]any{"username": u.Username}, "USER_DISABLED", "USER", u.ID)
	})
	return u, err
}

func (s *Store) EnableUser(ctx context.Context, id uuid.UUID, actor string) (model.User, error) {
	var u model.User
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE iam.iam_user SET status='active' WHERE id=$1 RETURNING `+userColumns, id)
		var err error
		u, err = scanUser(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "USER_ENABLED", "USER", u.ID,
			map[string]any{"username": u.Username}, "USER_ENABLED", "USER", u.ID)
	})
	return u, err
}

func (s *Store) ListIdentities(ctx context.Context, userID uuid.UUID) ([]model.Identity, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, issuer, subject, provider, created_at
		FROM iam.iam_identity WHERE user_id=$1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Identity, 0)
	for rows.Next() {
		var i model.Identity
		if err := rows.Scan(&i.ID, &i.UserID, &i.Issuer, &i.Subject, &i.Provider, &i.CreatedAt); err != nil {
			return nil, mapError(err)
		}
		out = append(out, i)
	}
	return out, mapError(rows.Err())
}

func (s *Store) CreateIdentity(ctx context.Context, userID uuid.UUID, issuer, subject, provider, actor string) (model.Identity, error) {
	var id model.Identity
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM iam.iam_user WHERE id=$1 FOR SHARE`, userID).Scan(&one); err != nil {
			return mapError(err)
		}
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider)
			VALUES ($1,$2,$3,$4) RETURNING id, user_id, issuer, subject, provider, created_at`,
			userID, issuer, subject, provider).
			Scan(&id.ID, &id.UserID, &id.Issuer, &id.Subject, &id.Provider, &id.CreatedAt)
		if err != nil {
			return mapError(err)
		}
		return auditAndOutbox(ctx, tx, actor, "IDENTITY_BOUND", "USER", userID,
			map[string]any{"issuer": issuer, "subject": subject, "provider": provider},
			"IDENTITY_BOUND", "USER", userID)
	})
	return id, err
}

// FindUserByEmail looks up an IAM account by email address (case-insensitive).
func (s *Store) FindUserByEmail(ctx context.Context, email string) (model.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM iam.iam_user WHERE lower(email)=lower($1)`, strings.TrimSpace(email)))
}

// FindUserByUsername looks up an IAM account by username (case-insensitive).
func (s *Store) FindUserByUsername(ctx context.Context, username string) (model.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM iam.iam_user WHERE lower(username)=lower($1)`, strings.TrimSpace(username)))
}

// DeleteIdentity removes one login binding. Used when the identity provider no
// longer knows the subject (deleted and re-created account), which would
// otherwise block the person from ever signing in again.
func (s *Store) DeleteIdentity(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var userID uuid.UUID
		var issuer, subject string
		err := tx.QueryRow(ctx, `DELETE FROM iam.iam_identity WHERE id=$1
			RETURNING user_id, issuer, subject`, id).Scan(&userID, &issuer, &subject)
		if err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "IDENTITY_UNLINKED_STALE", "USER", userID,
			map[string]any{"issuer": issuer, "subject": subject})
	})
}

func (s *Store) GetUserByIdentity(ctx context.Context, issuer, subject string) (model.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumnsU+`
		FROM iam.iam_user u JOIN iam.iam_identity i ON i.user_id=u.id
		WHERE i.issuer=$1 AND i.subject=$2`, issuer, subject))
}

// RewriteIdentityIssuer moves every identity row from one issuer string to
// another, skipping subjects that already exist under the target issuer (those
// would violate the unique constraint). It is the domain-change primitive: a
// new PUBLIC_BASE_URL / KC_HOSTNAME changes the token issuer, and without this
// every existing user would look like a brand-new identity and be refused as
// "already linked to another login identity".
func (s *Store) RewriteIdentityIssuer(ctx context.Context, oldIssuer, newIssuer string) (int64, int64, error) {
	if oldIssuer == "" || newIssuer == "" || oldIssuer == newIssuer {
		return 0, 0, fmt.Errorf("old and new issuer must differ and be non-empty")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE iam.iam_identity i SET issuer = $2
		 WHERE i.issuer = $1
		   AND NOT EXISTS (
		     SELECT 1 FROM iam.iam_identity j WHERE j.issuer = $2 AND j.subject = i.subject)`, oldIssuer, newIssuer)
	if err != nil {
		return 0, 0, fmt.Errorf("rewrite identity issuer: %w", err)
	}
	var skipped int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM iam.iam_identity WHERE issuer = $1`, oldIssuer).Scan(&skipped); err != nil {
		return tag.RowsAffected(), 0, fmt.Errorf("count remaining: %w", err)
	}
	return tag.RowsAffected(), skipped, nil
}
