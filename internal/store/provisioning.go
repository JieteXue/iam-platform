// Package store persists IAM state in PostgreSQL.
package store

import (
	"context"
	"fmt"
	"github.com/JieteXue/iam-platform/internal/identity"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// ErrRegistrationClosed is returned when an unknown identity tries to sign in
// while IAM_REGISTRATION_MODE=closed.
var ErrRegistrationClosed = fmt.Errorf("%w: self-registration is disabled", ErrForbidden)

// ErrProfileIncomplete is returned when the identity provider did not give us
// the profile fields the registration policy requires (real name, staff id).
// It wraps ErrValidation so existing callers keep working, while the API can
// answer with an actionable "complete your profile" response instead of
// creating a half-populated IAM row.
var ErrProfileIncomplete = fmt.Errorf("%w: identity profile is incomplete", ErrValidation)

// OIDCClaims is the subset of token claims used to provision an IAM user.
type OIDCClaims struct {
	Issuer        string
	Subject       string
	Username      string
	DisplayName   string
	Email         string
	EmailVerified bool
	EmployeeID    string
}

// ProvisionPolicy mirrors the IAM_REGISTRATION_* configuration.
type ProvisionPolicy struct {
	Mode                string // open | invite | closed
	LinkByVerifiedEmail bool
	LinkByUsername      bool
	// AllowedEmailDomains restricts NEW self-registered accounts to these email
	// domains (suffix match, e.g. "example.edu"). People with a pending join
	// code registration are exempt (guests).
	AllowedEmailDomains []string
	// RequireEmployeeID rejects new accounts that do not carry an employee id.
	RequireEmployeeID bool
}

// ProvisionResult reports what happened on an authenticated request.
type ProvisionResult struct {
	User           model.User
	Created        bool
	Linked         bool
	InvitesApplied int
}

// DefaultProvisionPolicy is used when the caller does not specify one.
//
// Username linking is OFF by default: an unverified username must never be able
// to claim a pre-created IAM account. Operators who pre-create Keycloak users
// can opt in explicitly (IAM_LINK_BY_USERNAME=true) for bootstrapping.
func DefaultProvisionPolicy() ProvisionPolicy {
	return ProvisionPolicy{Mode: "invite", LinkByVerifiedEmail: true, LinkByUsername: false}
}

// ProvisionUser maps an authenticated OIDC identity to an IAM user, creating or
// linking the account when the registration policy allows it.
//
// Lookup order: existing identity → verified email → username → create.
func (s *Store) ProvisionUser(ctx context.Context, claims OIDCClaims, policy ProvisionPolicy) (ProvisionResult, error) {
	var out ProvisionResult
	if strings.TrimSpace(claims.Issuer) == "" || strings.TrimSpace(claims.Subject) == "" {
		return out, fmt.Errorf("%w: issuer and subject are required", ErrValidation)
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	// Unverified addresses are not authoritative: they must not claim an
	// existing account, fill the unique email index, or consume invitations.
	verifiedEmail := ""
	if claims.EmailVerified {
		verifiedEmail = email
	}
	username := NormalizeUsername(claims.Username, email, claims.Subject)

	err := s.withTx(ctx, func(tx pgx.Tx) error {
		// 1. Already known identity.
		u, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumnsU+`
			FROM iam.iam_user u JOIN iam.iam_identity i ON i.user_id=u.id
			WHERE i.issuer=$1 AND i.subject=$2`, claims.Issuer, claims.Subject))
		if err == nil {
			out.User = u
			applied, err := applyEntitlements(ctx, tx, u, verifiedEmail)
			if err != nil {
				return err
			}
			out.InvitesApplied = applied
			out.User, err = maybeActivateAfterInvite(ctx, tx, u, applied)
			if err != nil {
				return err
			}
			if err := touchLogin(ctx, tx, out.User.ID, verifiedEmail, claims.EmailVerified, strings.TrimSpace(claims.EmployeeID), strings.TrimSpace(claims.DisplayName), username); err != nil {
				return err
			}
			out.User, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumnsU+` FROM iam.iam_user u WHERE u.id=$1`, out.User.ID))
			return err
		}
		if err != ErrNotFound {
			return err
		}

		// 2. Link to an existing account by verified email.
		if policy.LinkByVerifiedEmail && verifiedEmail != "" {
			u, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM iam.iam_user WHERE lower(email)=$1`, verifiedEmail))
			if err == nil {
				out.User, out.Linked = u, true
				return linkAndApplyInvitations(ctx, tx, &out, claims, verifiedEmail)
			}
			if err != ErrNotFound {
				return err
			}
		}

		// 3. Link by username (single trusted realm, usernames are authoritative).
		if policy.LinkByUsername {
			u, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM iam.iam_user WHERE lower(username)=lower($1)`, username))
			if err == nil {
				out.User, out.Linked = u, true
				return linkAndApplyInvitations(ctx, tx, &out, claims, verifiedEmail)
			}
			if err != ErrNotFound {
				return err
			}
		}

		// 4. Create a new account.
		if policy.Mode == "closed" {
			return ErrRegistrationClosed
		}
		if len(policy.AllowedEmailDomains) > 0 {
			allowed := identity.DomainAllowed(verifiedEmail, policy.AllowedEmailDomains)
			if !allowed {
				// Guests joining through a platform join code are exempt.
				joined, err := hasPendingJoinRegistration(ctx, tx, verifiedEmail)
				if err != nil {
					return err
				}
				if !joined {
					return fmt.Errorf("%w: email domain is not allowed for self-registration", ErrForbidden)
				}
			}
		}
		if policy.RequireEmployeeID && strings.TrimSpace(claims.EmployeeID) == "" {
			return fmt.Errorf("student/staff id is missing from the profile: %w", ErrProfileIncomplete)
		}
		if policy.RequireEmployeeID && !identity.UsableDisplayName(claims.DisplayName, username) {
			return fmt.Errorf("real name is missing from the profile: %w", ErrProfileIncomplete)
		}
		username, err = uniqueUsernameTx(ctx, tx, username)
		if err != nil {
			return err
		}
		status := identity.ApprovalStatus(policy.Mode)
		display := strings.TrimSpace(claims.DisplayName)
		if !identity.UsableDisplayName(display, username) {
			display = username
		}
		u, err = scanUser(tx.QueryRow(ctx, `INSERT INTO iam.iam_user
			(username, display_name, email, employee_id, email_verified, status, provisioned_by)
			VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),$5,$6,'self-registration') RETURNING `+userColumns,
			username, display, verifiedEmail, strings.TrimSpace(claims.EmployeeID), verifiedEmail != "", status))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider)
			VALUES ($1,$2,$3,'keycloak')`, u.ID, claims.Issuer, claims.Subject); err != nil {
			return mapError(err)
		}
		if err := writeAudit(ctx, tx, "self-registration", "USER_PROVISIONED", "USER", u.ID,
			map[string]any{"username": u.Username, "email": maskedAuditEmail(email), "status": status}); err != nil {
			return err
		}
		out.User, out.Created = u, true

		// Invitations and join codes pre-approve the account and apply membership.
		applied, err := applyEntitlements(ctx, tx, u, verifiedEmail)
		if err != nil {
			return err
		}
		out.InvitesApplied = applied
		u, err = maybeActivateAfterInvite(ctx, tx, u, applied)
		if err != nil {
			return err
		}
		out.User = u
		if err := touchLogin(ctx, tx, u.ID, verifiedEmail, claims.EmailVerified, strings.TrimSpace(claims.EmployeeID), strings.TrimSpace(claims.DisplayName), username); err != nil {
			return err
		}
		out.User, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumnsU+` FROM iam.iam_user u WHERE u.id=$1`, u.ID))
		return err
	})
	return out, err
}

// linkAndApplyInvitations links the OIDC identity to an existing account and
// applies any pending invitations for the authenticated email.
func linkAndApplyInvitations(ctx context.Context, tx pgx.Tx, out *ProvisionResult, claims OIDCClaims, verifiedEmail string) error {
	// An IAM account may only ever be bound to one login identity. Without this
	// check a second Keycloak user (same username or verified email) could be
	// attached to an existing account, which is account takeover.
	var other string
	err := tx.QueryRow(ctx, `SELECT subject FROM iam.iam_identity
		WHERE user_id=$1 AND NOT (issuer=$2 AND subject=$3) LIMIT 1`,
		out.User.ID, claims.Issuer, claims.Subject).Scan(&other)
	switch {
	case err == nil:
		return fmt.Errorf("%w: account is already bound to another login identity", ErrConflict)
	case err != pgx.ErrNoRows:
		return mapError(err)
	}
	if err := linkIdentityAndLogin(ctx, tx, out.User.ID, claims, verifiedEmail); err != nil {
		return err
	}
	applied, err := applyEntitlements(ctx, tx, out.User, verifiedEmail)
	if err != nil {
		return err
	}
	out.InvitesApplied = applied
	if applied > 0 {
		u, err := maybeActivateAfterInvite(ctx, tx, out.User, applied)
		if err != nil {
			return err
		}
		out.User = u
	}
	return nil
}

// maybeActivateAfterInvite turns a pending account into active once an
// invitation has been consumed (being invited implies approval).
func maybeActivateAfterInvite(ctx context.Context, tx pgx.Tx, u model.User, applied int) (model.User, error) {
	if applied == 0 || u.Status != "pending" {
		return u, nil
	}
	activated, err := scanUser(tx.QueryRow(ctx, `UPDATE iam.iam_user SET status='active' WHERE id=$1 RETURNING `+userColumns, u.ID))
	if err != nil {
		return u, err
	}
	return activated, nil
}

// applyEntitlements consumes pending invitations and join registrations for the
// authenticated (verified) email and returns how many grants were applied.
func applyEntitlements(ctx context.Context, tx pgx.Tx, u model.User, verifiedEmail string) (int, error) {
	invites, err := applyInvitations(ctx, tx, u, verifiedEmail)
	if err != nil {
		return 0, err
	}
	joins, err := consumeJoinRegistrations(ctx, tx, u, verifiedEmail)
	if err != nil {
		return invites, err
	}
	return invites + joins, nil
}

// applyInvitations consumes pending invitations that match the email address.
func applyInvitations(ctx context.Context, tx pgx.Tx, user model.User, email string) (int, error) {
	if email == "" {
		return 0, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, platform_id, group_ids::text[], role_ids::text[]
		FROM iam.iam_invitation
		WHERE lower(email)=$1 AND status='pending' AND expires_at > now()
		FOR UPDATE`, email)
	if err != nil {
		return 0, mapError(err)
	}
	type invite struct {
		id         uuid.UUID
		platformID uuid.UUID
		groupIDs   []uuid.UUID
		roleIDs    []uuid.UUID
	}
	invites := make([]invite, 0)
	for rows.Next() {
		var inv invite
		var groupIDs, roleIDs []string
		if err := rows.Scan(&inv.id, &inv.platformID, &groupIDs, &roleIDs); err != nil {
			rows.Close()
			return 0, mapError(err)
		}
		inv.groupIDs = parseUUIDs(groupIDs)
		inv.roleIDs = parseUUIDs(roleIDs)
		invites = append(invites, inv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, mapError(err)
	}

	applied := 0
	for _, inv := range invites {
		for _, groupID := range inv.groupIDs {
			// An invitation is not a licence to join a deleted or disabled group.
			if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_group_member(group_id, user_id)
				SELECT $1,$2 FROM iam.iam_group g WHERE g.id=$1 AND g.status='active'
				ON CONFLICT (group_id, user_id) DO UPDATE SET status='active'`,
				groupID, user.ID); err != nil {
				return applied, mapError(err)
			}
		}
		for _, roleID := range inv.roleIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_user_role_binding
				(user_id, platform_id, role_id, scope_type, created_by)
				SELECT $1,$2,$3,'GLOBAL','invitation'
				FROM iam.iam_role r JOIN iam.iam_platform p ON p.id=r.platform_id
				WHERE r.id=$3 AND r.platform_id=$2 AND r.status='active' AND p.status='active'
				ON CONFLICT DO NOTHING`,
				user.ID, inv.platformID, roleID); err != nil {
				return applied, mapError(err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_invitation SET status='accepted', accepted_user_id=$2, accepted_at=now()
			WHERE id=$1`, inv.id, user.ID); err != nil {
			return applied, mapError(err)
		}
		applied++
	}
	return applied, nil
}
