package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// --- invitations -----------------------------------------------------------

// requireActiveGroupTx requires groupID to be an active group of platformID.
// A soft-deleted group is reported as ErrNotFound and a disabled one as
// ErrValidation (422); a group owned by another platform stays a validation
// error, as before.
func requireActiveGroupTx(ctx context.Context, tx pgx.Tx, platformID, groupID uuid.UUID) error {
	var status string
	var samePlatform bool
	// GLOBAL groups have a NULL platform_id: COALESCE keeps the comparison a
	// bool instead of scanning NULL into *bool (500 on a valid GLOBAL group).
	err := tx.QueryRow(ctx, `SELECT g.status, COALESCE(g.platform_id = $2, false) FROM iam.iam_group g WHERE g.id=$1`,
		groupID, platformID).Scan(&status, &samePlatform)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: group %s does not belong to the platform", ErrValidation, groupID)
	}
	if err != nil {
		return mapError(err)
	}
	if !samePlatform {
		return fmt.Errorf("%w: group %s does not belong to the platform", ErrValidation, groupID)
	}
	switch status {
	case "active":
		return nil
	case "deleted":
		return fmt.Errorf("%w: group %s was deleted", ErrNotFound, groupID)
	default:
		return fmt.Errorf("%w: group %s is not an active group of the platform", ErrValidation, groupID)
	}
}

// requireActiveRoleTx requires roleID to be an active role of platformID and
// the platform itself to be active, mirroring what activation checks.
func requireActiveRoleTx(ctx context.Context, tx pgx.Tx, platformID, roleID uuid.UUID) error {
	var roleStatus, platformStatus string
	err := tx.QueryRow(ctx, `SELECT r.status, p.status
		FROM iam.iam_role r JOIN iam.iam_platform p ON p.id = r.platform_id
		WHERE r.id=$1 AND r.platform_id=$2`, roleID, platformID).Scan(&roleStatus, &platformStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: role %s does not belong to the platform", ErrValidation, roleID)
	}
	if err != nil {
		return mapError(err)
	}
	if platformStatus != "active" {
		return fmt.Errorf("%w: platform is disabled", ErrValidation)
	}
	if roleStatus != "active" {
		return fmt.Errorf("%w: role %s is not an active role of the platform", ErrValidation, roleID)
	}
	return nil
}

func hashInvitationToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateInvitation records a pending invitation and returns the one-time token.
func (s *Store) CreateInvitation(ctx context.Context, in model.CreateInvitationInput, actor string) (model.Invitation, string, error) {
	var out model.Invitation
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || !strings.Contains(email, "@") {
		return out, "", fmt.Errorf("%w: a valid email is required", ErrValidation)
	}
	if in.PlatformID == uuid.Nil {
		return out, "", fmt.Errorf("%w: platform_id is required", ErrValidation)
	}
	ttl := in.ExpiresIn
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return out, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	err := s.withTx(ctx, func(tx pgx.Tx) error {
		// Activation silently skips deleted groups or disabled roles, so refuse
		// such targets up front instead of creating an invitation that can
		// never take effect.
		for _, groupID := range in.GroupIDs {
			if err := requireActiveGroupTx(ctx, tx, in.PlatformID, groupID); err != nil {
				return err
			}
		}
		for _, roleID := range in.RoleIDs {
			if err := requireActiveRoleTx(ctx, tx, in.PlatformID, roleID); err != nil {
				return err
			}
		}
		var groupIDs, roleIDs []string
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_invitation
			(email, platform_id, group_ids, role_ids, token_hash, expires_at, created_by)
			VALUES ($1,$2,$3::uuid[],$4::uuid[],$5,now()+$6::interval,$7)
			RETURNING id, email, platform_id, group_ids::text[], role_ids::text[], status, expires_at, created_by, created_at`,
			email, in.PlatformID, uuidStrings(in.GroupIDs), uuidStrings(in.RoleIDs), hashInvitationToken(token), ttl.String(), actor).
			Scan(&out.ID, &out.Email, &out.PlatformID, &groupIDs, &roleIDs, &out.Status,
				&out.ExpiresAt, &out.CreatedBy, &out.CreatedAt)
		if err == nil {
			out.GroupIDs = parseUUIDs(groupIDs)
			out.RoleIDs = parseUUIDs(roleIDs)
		}
		if err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "INVITATION_CREATED", "INVITATION", out.ID,
			map[string]any{"email": maskedAuditEmail(email), "platform_id": in.PlatformID, "roles": len(in.RoleIDs), "groups": len(in.GroupIDs)})
	})
	return out, token, err
}

// invitationColumns derives "expired" on read: nothing sweeps the table, so a
// pending row past its deadline must not keep showing up as pending.
const invitationColumns = `id, email, platform_id, group_ids::text[], role_ids::text[],
	CASE WHEN status='pending' AND expires_at<=now() THEN 'expired' ELSE status END,
	expires_at, created_by, created_at, accepted_user_id, accepted_at`

func (s *Store) scanInvitation(row pgx.Row) (model.Invitation, error) {
	var inv model.Invitation
	var groupIDs, roleIDs []string
	err := row.Scan(&inv.ID, &inv.Email, &inv.PlatformID, &groupIDs, &roleIDs, &inv.Status,
		&inv.ExpiresAt, &inv.CreatedBy, &inv.CreatedAt, &inv.AcceptedUserID, &inv.AcceptedAt)
	if err != nil {
		return inv, mapError(err)
	}
	inv.GroupIDs = parseUUIDs(groupIDs)
	inv.RoleIDs = parseUUIDs(roleIDs)
	return inv, nil
}

func parseUUIDs(raw []string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(raw))
	for _, v := range raw {
		if id, err := uuid.Parse(v); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

// ListInvitations returns invitations, optionally scoped to one platform.
func (s *Store) ListInvitations(ctx context.Context, platformID *uuid.UUID) ([]model.Invitation, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+invitationColumns+` FROM iam.iam_invitation
		WHERE ($1::uuid IS NULL OR platform_id=$1) ORDER BY created_at DESC LIMIT 500`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Invitation, 0)
	for rows.Next() {
		inv, err := s.scanInvitation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, mapError(rows.Err())
}

// RevokeInvitation marks a pending invitation as revoked.
func (s *Store) RevokeInvitation(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_invitation SET status='revoked' WHERE id=$1 AND status='pending'`, id)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return writeAudit(ctx, tx, actor, "INVITATION_REVOKED", "INVITATION", id, map[string]any{})
	})
}

// GetInvitationByToken resolves a public invitation link (token is not logged).
func (s *Store) GetInvitationByToken(ctx context.Context, token string) (model.Invitation, error) {
	return s.scanInvitation(s.pool.QueryRow(ctx, `SELECT `+invitationColumns+` FROM iam.iam_invitation
		WHERE token_hash=$1`, hashInvitationToken(token)))
}

// RotateInvitationToken issues a fresh token for a pending invitation and
// extends its validity. Used by "resend".
func (s *Store) RotateInvitationToken(ctx context.Context, id uuid.UUID, ttl time.Duration, actor string) (model.Invitation, string, error) {
	var out model.Invitation
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return out, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_invitation WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
			return mapError(err)
		}
		if status != "pending" {
			return fmt.Errorf("%w: only pending invitations can be resent", ErrValidation)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_invitation SET token_hash=$2, expires_at=now()+$3::interval WHERE id=$1`,
			id, hashInvitationToken(token), ttl.String()); err != nil {
			return mapError(err)
		}
		var err error
		out, err = s.scanInvitation(tx.QueryRow(ctx, `SELECT `+invitationColumns+` FROM iam.iam_invitation WHERE id=$1`, id))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "INVITATION_RESENT", "INVITATION", id,
			map[string]any{"email": maskedAuditEmail(out.Email), "expires_at": out.ExpiresAt})
	})
	return out, token, err
}

// maskedAuditEmail keeps j***@domain so the audit log identifies the invitee
// without persisting a personal address in every export.
func maskedAuditEmail(email string) string {
	email = strings.TrimSpace(email)
	if email == "" {
		return ""
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 {
		return "***"
	}
	keep := email[:1]
	return keep + "***" + email[at:]
}
