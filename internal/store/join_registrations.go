package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JoinRegistration is one person who used a join code (bound to their email).
type JoinRegistration struct {
	ID          uuid.UUID  `json:"id"`
	JoinCodeID  uuid.UUID  `json:"join_code_id"`
	JoinCode    string     `json:"join_code,omitempty"`
	Email       string     `json:"email"`
	DisplayName string     `json:"display_name"`
	Status      string     `json:"status"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	ActivatedAt *time.Time `json:"activated_at,omitempty"`
}

// CreateJoinCodeInput is the platform-admin write shape.

// RegisterWithJoinCode records an intent bound to an email address. It is
// idempotent per (code, email).
func (s *Store) RegisterWithJoinCode(ctx context.Context, code, email, displayName string) (JoinCode, JoinRegistration, error) {
	jc, err := s.GetJoinCodeByCode(ctx, code)
	if err != nil {
		return jc, JoinRegistration{}, err
	}
	if err := jc.usable(); err != nil {
		return jc, JoinRegistration{}, err
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return jc, JoinRegistration{}, fmt.Errorf("%w: a valid email is required", ErrValidation)
	}
	var reg JoinRegistration
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var inserted bool
		// (xmax = 0) is true only for a real INSERT, so a de-duplicated
		// re-submission does not emit a second JOIN_REGISTRATION_CREATED row.
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_join_registration (join_code_id, email, display_name)
			VALUES ($1,$2,$3)
			ON CONFLICT (join_code_id, email) DO UPDATE SET display_name=EXCLUDED.display_name
			RETURNING id, join_code_id, email, display_name, status, user_id, created_at, activated_at, (xmax = 0)`,
			jc.ID, email, strings.TrimSpace(displayName)).
			Scan(&reg.ID, &reg.JoinCodeID, &reg.Email, &reg.DisplayName, &reg.Status, &reg.UserID, &reg.CreatedAt, &reg.ActivatedAt, &inserted)
		if err != nil {
			return mapError(err)
		}
		if !inserted {
			return nil
		}
		return writeAudit(ctx, tx, "self-registration", "JOIN_REGISTRATION_CREATED", "JOIN_REGISTRATION", reg.ID,
			map[string]any{"join_code": codeHint(jc.Code), "email": maskedAuditEmail(email), "platform_id": jc.PlatformID})
	})
	reg.JoinCode = jc.Code
	return jc, reg, err
}

// consumeJoinRegistrations binds pending registrations to a freshly provisioned
// user (matched by verified email) and, when no approval is required, applies
// the default roles/groups and activates the account.

func consumeJoinRegistrations(ctx context.Context, tx pgx.Tx, u model.User, verifiedEmail string) (int, error) {
	if verifiedEmail == "" {
		return 0, nil
	}
	rows, err := tx.Query(ctx, `SELECT r.id, c.id, c.default_role_ids::text[], c.group_ids::text[],
		c.require_approval, c.enabled, c.expires_at, c.max_uses, c.used_count
		FROM iam.iam_join_registration r JOIN iam.iam_join_code c ON c.id=r.join_code_id
		WHERE lower(r.email)=$1 AND r.status='pending' FOR UPDATE`, verifiedEmail)
	if err != nil {
		return 0, mapError(err)
	}
	type pending struct {
		regID, codeID            uuid.UUID
		roleIDs, groupIDs        []uuid.UUID
		requireApproval, enabled bool
		expires                  *time.Time
		maxUses, usedCount       int
	}
	list := make([]pending, 0)
	for rows.Next() {
		var p pending
		var roles, groups []string
		if err := rows.Scan(&p.regID, &p.codeID, &roles, &groups, &p.requireApproval, &p.enabled, &p.expires, &p.maxUses, &p.usedCount); err != nil {
			rows.Close()
			return 0, mapError(err)
		}
		p.roleIDs = parseUUIDs(roles)
		p.groupIDs = parseUUIDs(groups)
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, mapError(err)
	}

	applied := 0
	for _, p := range list {
		// Always record who registered, so an approval can find the user.
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_join_registration SET user_id=$2 WHERE id=$1`, p.regID, u.ID); err != nil {
			return applied, mapError(err)
		}
		if p.requireApproval || !p.enabled || (p.expires != nil && time.Now().After(*p.expires)) ||
			(p.maxUses > 0 && p.usedCount >= p.maxUses) {
			continue
		}
		if err := applyJoinGrant(ctx, tx, u.ID, p.roleIDs, p.groupIDs); err != nil {
			return applied, err
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_join_registration SET status='activated', activated_at=now() WHERE id=$1`, p.regID); err != nil {
			return applied, mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_join_code SET used_count=used_count+1 WHERE id=$1`, p.codeID); err != nil {
			return applied, mapError(err)
		}
		applied++
	}
	return applied, nil
}

func applyJoinGrant(ctx context.Context, tx pgx.Tx, userID uuid.UUID, roleIDs, groupIDs []uuid.UUID) error {
	for _, groupID := range groupIDs {
		// The code may predate the group's deletion: skip dead groups instead of
		// writing a membership nobody can see or revoke.
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_group_member (group_id, user_id)
			SELECT $1,$2 FROM iam.iam_group g WHERE g.id=$1 AND g.status='active'
			ON CONFLICT (group_id, user_id) DO UPDATE SET status='active'
			WHERE iam.iam_group_member.status <> 'active'`, groupID, userID); err != nil {
			return mapError(err)
		}
	}
	for _, roleID := range roleIDs {
		var platformID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT r.platform_id FROM iam.iam_role r
			JOIN iam.iam_platform p ON p.id=r.platform_id
			WHERE r.id=$1 AND r.status='active' AND p.status='active'`, roleID).Scan(&platformID); err != nil {
			if err == pgx.ErrNoRows {
				continue
			}
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_user_role_binding
			(user_id, platform_id, role_id, scope_type, created_by)
			VALUES ($1,$2,$3,'GLOBAL','join-code') ON CONFLICT DO NOTHING`, userID, platformID, roleID); err != nil {
			return mapError(err)
		}
	}
	return nil
}

// ListJoinRegistrations returns registrations of one platform (optionally by status).

func (s *Store) ListJoinRegistrations(ctx context.Context, platformID uuid.UUID, status string) ([]JoinRegistration, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id, r.join_code_id, c.code, r.email, r.display_name, r.status, r.user_id, r.created_at, r.activated_at
		FROM iam.iam_join_registration r JOIN iam.iam_join_code c ON c.id=r.join_code_id
		WHERE c.platform_id=$1 AND ($2='' OR r.status=$2)
		ORDER BY r.created_at DESC LIMIT 500`, platformID, status)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]JoinRegistration, 0)
	for rows.Next() {
		var r JoinRegistration
		if err := rows.Scan(&r.ID, &r.JoinCodeID, &r.JoinCode, &r.Email, &r.DisplayName, &r.Status, &r.UserID, &r.CreatedAt, &r.ActivatedAt); err != nil {
			return nil, mapError(err)
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

// ApproveJoinRegistration grants the code's defaults to the registered user and
// activates the account.

func (s *Store) ApproveJoinRegistration(ctx context.Context, platformID, registrationID uuid.UUID, actor string) (JoinRegistration, error) {
	var out JoinRegistration
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var codeID, userID uuid.UUID
		var roles, groups []string
		var status string
		// The code's limits are re-checked here, not only when the person
		// registers: approvals can be backlogged past max_uses or expiry.
		code := JoinCode{}
		err := tx.QueryRow(ctx, `SELECT r.status, r.join_code_id, COALESCE(r.user_id, '00000000-0000-0000-0000-000000000000'),
			c.default_role_ids::text[], c.group_ids::text[],
			c.enabled, c.expires_at, c.max_uses, c.used_count
			FROM iam.iam_join_registration r JOIN iam.iam_join_code c ON c.id=r.join_code_id
			WHERE r.id=$1 AND c.platform_id=$2 FOR UPDATE`, registrationID, platformID).
			Scan(&status, &codeID, &userID, &roles, &groups,
				&code.Enabled, &code.ExpiresAt, &code.MaxUses, &code.UsedCount)
		if err != nil {
			return mapError(err)
		}
		if status != "pending" {
			return fmt.Errorf("%w: registration is %s", ErrConflict, status)
		}
		if err := code.usable(); err != nil {
			return err
		}
		if userID == uuid.Nil {
			return fmt.Errorf("%w: the person has not signed in yet; ask them to log in first", ErrConflict)
		}
		if err := applyJoinGrant(ctx, tx, userID, parseUUIDs(roles), parseUUIDs(groups)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_join_registration SET status='activated', activated_at=now() WHERE id=$1`, registrationID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_join_code SET used_count=used_count+1 WHERE id=$1`, codeID); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_user SET status='active' WHERE id=$1 AND status='pending'`, userID); err != nil {
			return mapError(err)
		}
		out, err = scanJoinRegistration(tx.QueryRow(ctx, `SELECT r.id, r.join_code_id, c.code, r.email, r.display_name, r.status,
			r.user_id, r.created_at, r.activated_at
			FROM iam.iam_join_registration r JOIN iam.iam_join_code c ON c.id=r.join_code_id WHERE r.id=$1`, registrationID))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "JOIN_REGISTRATION_APPROVED", "USER", userID,
			map[string]any{"registration_id": registrationID, "platform_id": platformID})
	})
	return out, err
}

func scanJoinRegistration(row pgx.Row) (JoinRegistration, error) {
	var r JoinRegistration
	err := row.Scan(&r.ID, &r.JoinCodeID, &r.JoinCode, &r.Email, &r.DisplayName, &r.Status, &r.UserID, &r.CreatedAt, &r.ActivatedAt)
	return r, mapError(err)
}

// RejectJoinRegistration marks a pending registration as rejected.

func (s *Store) RejectJoinRegistration(ctx context.Context, platformID, registrationID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_join_registration r SET status='rejected'
			FROM iam.iam_join_code c
			WHERE r.id=$1 AND c.id=r.join_code_id AND c.platform_id=$2 AND r.status='pending'`, registrationID, platformID)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return writeAudit(ctx, tx, actor, "JOIN_REGISTRATION_REJECTED", "JOIN_REGISTRATION", registrationID,
			map[string]any{"platform_id": platformID})
	})
}

// hasPendingJoinRegistration reports whether an email already registered through
// a join code (guests are exempt from the internal email-domain policy).

func hasPendingJoinRegistration(ctx context.Context, tx pgx.Tx, email string) (bool, error) {
	if strings.TrimSpace(email) == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_join_registration
		WHERE lower(email)=$1 AND status='pending')`, strings.ToLower(strings.TrimSpace(email))).Scan(&ok)
	return ok, mapError(err)
}

// codeHint keeps the last four characters so an operator can tell two codes
// apart without the audit log leaking a usable credential.

// GetJoinRegistration returns one registration scoped to the platform (the
// join code owns the platform). Used when rejecting, to address the applicant.
func (s *Store) GetJoinRegistration(ctx context.Context, platformID, id uuid.UUID) (JoinRegistration, error) {
	return scanJoinRegistration(s.pool.QueryRow(ctx, `SELECT r.id, r.join_code_id, c.code, r.email, r.display_name, r.status,
		r.user_id, r.created_at, r.activated_at
		FROM iam.iam_join_registration r JOIN iam.iam_join_code c ON c.id=r.join_code_id
		WHERE r.id=$1 AND c.platform_id=$2`, id, platformID))
}
