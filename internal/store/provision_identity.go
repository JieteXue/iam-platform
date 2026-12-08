package store

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

func touchLogin(ctx context.Context, tx pgx.Tx, userID uuid.UUID, email string, verified bool, employeeID, displayName, username string) error {
	if _, err := tx.Exec(ctx, `UPDATE iam.iam_user SET last_login_at=now(), email_verified=email_verified OR $2 WHERE id=$1`, userID, verified); err != nil {
		return mapError(err)
	}
	// The IdP owns the profile. Whatever IAM kept from a migration snapshot is
	// replaced as soon as the person signs in.
	return syncFromIdP(ctx, tx, userID, strings.TrimSpace(email), verified, strings.TrimSpace(employeeID), strings.TrimSpace(displayName), strings.TrimSpace(username))
}

// syncFromIdP copies the IdP-owned fields (login name, email, real name,
// student/staff id) onto the IAM row. Accounts created by a migration often
// carry a placeholder from the old directory; the IdP wins on first sign-in.
// A value already used by a different account is never taken over — the row
// keeps what it has and the conflict lands in the audit trail.
func syncFromIdP(ctx context.Context, tx pgx.Tx, userID uuid.UUID, email string, verified bool, employeeID, displayName, username string) error {
	var current struct {
		username, displayName, email, employeeID string
	}
	if err := tx.QueryRow(ctx, `SELECT username, display_name, COALESCE(email,''), COALESCE(employee_id,'') FROM iam.iam_user WHERE id=$1`, userID).
		Scan(&current.username, &current.displayName, &current.email, &current.employeeID); err != nil {
		return mapError(err)
	}

	next := current
	changes := map[string]any{}

	// Login name: a case-only difference is the same identity, so it is always
	// adopted; a different name has to be free first (unique ignoring case).
	if username != "" && username != next.username {
		switch {
		case strings.EqualFold(username, next.username):
			next.username = username
		case takenByOther(ctx, tx, "username", username, userID):
			if err := writeAudit(ctx, tx, "self-registration", "USERNAME_SYNC_CONFLICT", "USER", userID,
				map[string]any{"iam_username": next.username, "idp_username": username}); err != nil {
				return err
			}
		default:
			next.username = username
		}
	}

	// Email only from a verified claim, and never one another account holds.
	if verified && email != "" && !strings.EqualFold(email, next.email) {
		if !takenByOther(ctx, tx, "email", email, userID) {
			next.email = email
		}
	}

	if employeeID != "" && employeeID != next.employeeID {
		next.employeeID = employeeID
	}

	// Real name: an IdP name that is just the login name or an address is not a
	// name. A Chinese display name already on the row outranks a Latin one the
	// IdP offers, because Keycloak only knows the Chinese one when the person
	// filled chineseName.
	if candidate := displayName; candidate != "" &&
		!strings.EqualFold(candidate, next.username) &&
		!strings.Contains(candidate, "@") {
		if !(hasCJK(next.displayName) && !hasCJK(candidate)) {
			next.displayName = candidate
		}
	}

	if next.username != current.username {
		changes["username"] = map[string]string{"from": current.username, "to": next.username}
	}
	if next.email != current.email {
		changes["email"] = map[string]string{"from": maskedAuditEmail(current.email), "to": maskedAuditEmail(next.email)}
	}
	if next.employeeID != current.employeeID {
		changes["employee_id"] = map[string]string{"from": current.employeeID, "to": next.employeeID}
	}
	if next.displayName != current.displayName {
		changes["display_name"] = map[string]string{"from": current.displayName, "to": next.displayName}
	}
	if len(changes) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE iam.iam_user SET username=$2, email=NULLIF($3,''), employee_id=NULLIF($4,''), display_name=$5 WHERE id=$1`,
		userID, next.username, next.email, next.employeeID, next.displayName); err != nil {
		return mapError(err)
	}
	return writeAudit(ctx, tx, "self-registration", "PROFILE_SYNCED_FROM_IDP", "USER", userID, changes)
}

func takenByOther(ctx context.Context, tx pgx.Tx, column, value string, userID uuid.UUID) bool {
	// column is a fixed identifier from this file, never user input.
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_user WHERE lower(`+column+`)=lower($1) AND id<>$2)`, value, userID).Scan(&taken); err != nil {
		return false
	}
	return taken
}

func hasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x3400 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

func linkIdentityAndLogin(ctx context.Context, tx pgx.Tx, userID uuid.UUID, claims OIDCClaims, email string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider)
		VALUES ($1,$2,$3,'keycloak') ON CONFLICT (issuer, subject) DO NOTHING`,
		userID, claims.Issuer, claims.Subject); err != nil {
		return mapError(err)
	}
	if err := writeAudit(ctx, tx, "self-registration", "IDENTITY_LINKED", "USER", userID,
		map[string]any{"issuer": claims.Issuer, "subject": claims.Subject, "email": maskedAuditEmail(email)}); err != nil {
		return err
	}
	return touchLogin(ctx, tx, userID, email, claims.EmailVerified, strings.TrimSpace(claims.EmployeeID), strings.TrimSpace(claims.DisplayName), NormalizeUsername(claims.Username, email, claims.Subject))
}

// ApproveUser activates a pending account (self-registration approval).
func (s *Store) ApproveUser(ctx context.Context, id uuid.UUID, actor string) (model.User, error) {
	var u model.User
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE iam.iam_user SET status='active' WHERE id=$1 RETURNING `+userColumns, id)
		var err error
		u, err = scanUser(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "USER_APPROVED", "USER", u.ID,
			map[string]any{"username": u.Username}, "USER_APPROVED", "USER", u.ID)
	})
	return u, err
}

// UpdateOwnProfile lets a user edit the fields that IAM owns.
func (s *Store) UpdateOwnProfile(ctx context.Context, id uuid.UUID, username, displayName, employeeID, actor string) (model.User, error) {
	var u model.User
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE iam.iam_user SET username=$2, display_name=$3, employee_id=COALESCE(NULLIF($4,''), employee_id) WHERE id=$1 RETURNING `+userColumns, id, username, displayName, strings.TrimSpace(employeeID))
		var err error
		u, err = scanUser(row)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "USER_PROFILE_UPDATED", "USER", u.ID,
			map[string]any{"username": u.Username, "display_name": u.DisplayName, "employee_id": u.EmployeeID})
	})
	return u, err
}
