package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JoinCode is a self-service activation channel for one platform.
type JoinCode struct {
	ID              uuid.UUID   `json:"id"`
	PlatformID      uuid.UUID   `json:"platform_id"`
	Code            string      `json:"code"`
	Name            string      `json:"name"`
	DefaultRoleIDs  []uuid.UUID `json:"default_role_ids"`
	GroupIDs        []uuid.UUID `json:"group_ids"`
	MaxUses         int         `json:"max_uses"`
	UsedCount       int         `json:"used_count"`
	RequireApproval bool        `json:"require_approval"`
	Enabled         bool        `json:"enabled"`
	ExpiresAt       *time.Time  `json:"expires_at,omitempty"`
	CreatedBy       string      `json:"created_by"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

// CreateJoinCodeInput is the platform-admin write shape.
type CreateJoinCodeInput struct {
	Name            string      `json:"name"`
	Code            string      `json:"code"`
	DefaultRoleIDs  []uuid.UUID `json:"default_role_ids"`
	GroupIDs        []uuid.UUID `json:"group_ids"`
	MaxUses         int         `json:"max_uses"`
	RequireApproval *bool       `json:"require_approval"`
	ExpiresInHours  int         `json:"expires_in_hours"`
}

const joinCodeColumns = `id, platform_id, code, name, default_role_ids::text[], group_ids::text[], max_uses, used_count,
	require_approval, enabled, expires_at, created_by, created_at, updated_at`

func scanJoinCode(row pgx.Row) (JoinCode, error) {
	var c JoinCode
	var roles, groups []string
	err := row.Scan(&c.ID, &c.PlatformID, &c.Code, &c.Name, &roles, &groups, &c.MaxUses, &c.UsedCount,
		&c.RequireApproval, &c.Enabled, &c.ExpiresAt, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, mapError(err)
	}
	c.DefaultRoleIDs = parseUUIDs(roles)
	c.GroupIDs = parseUUIDs(groups)
	return c, nil
}

// Join-code entropy floor. A join code is a bearer credential that grants
// platform roles, so the default secret carries 128 bits and admin-chosen
// codes must be long enough to be unguessable by an anonymous prober.

const (
	minCustomJoinCodeLength = 12
	maxJoinCodeLength       = 64
)

// validJoinCodeCharset keeps codes link-safe and unambiguous after upper-casing.
func validJoinCodeCharset(code string) bool {
	for _, r := range code {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
		default:
			return false
		}
	}
	return true
}

// CreateJoinCode validates that roles/groups belong to the platform.

func (s *Store) CreateJoinCode(ctx context.Context, platformID uuid.UUID, in CreateJoinCodeInput, actor string) (JoinCode, error) {
	var out JoinCode
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	var err error
	if code == "" {
		if code, err = newJoinCode(); err != nil {
			return out, err
		}
	} else {
		if len(code) < minCustomJoinCodeLength || len(code) > maxJoinCodeLength {
			return out, fmt.Errorf("%w: custom codes must be %d-%d characters",
				ErrValidation, minCustomJoinCodeLength, maxJoinCodeLength)
		}
		if !validJoinCodeCharset(code) {
			return out, fmt.Errorf("%w: codes may only contain letters, digits and dashes", ErrValidation)
		}
	}
	approval := true
	if in.RequireApproval != nil {
		approval = *in.RequireApproval
	}
	maxUses := in.MaxUses
	if maxUses < 0 || maxUses > 1_000_000 {
		return out, fmt.Errorf("%w: max_uses must be >= 0", ErrValidation)
	}
	var expires *time.Time
	if in.ExpiresInHours > 0 {
		t := time.Now().Add(time.Duration(in.ExpiresInHours) * time.Hour)
		expires = &t
	}

	err = s.withTx(ctx, func(tx pgx.Tx) error {
		// Activation skips deleted groups and disabled roles, so reject them at
		// creation time rather than issuing a code that silently does nothing.
		for _, roleID := range in.DefaultRoleIDs {
			if err := requireActiveRoleTx(ctx, tx, platformID, roleID); err != nil {
				return err
			}
		}
		for _, groupID := range in.GroupIDs {
			if err := requireActiveGroupTx(ctx, tx, platformID, groupID); err != nil {
				return err
			}
		}
		var err error
		out, err = scanJoinCode(tx.QueryRow(ctx, `INSERT INTO iam.iam_join_code
			(platform_id, code, name, default_role_ids, group_ids, max_uses, require_approval, expires_at, created_by)
			VALUES ($1,$2,$3,$4::uuid[],$5::uuid[],$6,$7,$8,$9) RETURNING `+joinCodeColumns,
			platformID, code, strings.TrimSpace(in.Name), uuidStrings(in.DefaultRoleIDs), uuidStrings(in.GroupIDs),
			maxUses, approval, expires, actor))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "JOIN_CODE_CREATED", "PLATFORM", platformID,
			map[string]any{"platform_id": platformID, "join_code_id": out.ID,
				"code": codeHint(out.Code), "code_fingerprint": codeFingerprint(out.Code),
				"require_approval": approval})
	})
	return out, err
}

func (s *Store) ListJoinCodes(ctx context.Context, platformID uuid.UUID) ([]JoinCode, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+joinCodeColumns+` FROM iam.iam_join_code WHERE platform_id=$1 ORDER BY created_at DESC, id`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]JoinCode, 0)
	for rows.Next() {
		c, err := scanJoinCode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, mapError(rows.Err())
}

// GetJoinCodeByCode is the public lookup (enabled codes only).

func (s *Store) GetJoinCodeByCode(ctx context.Context, code string) (JoinCode, error) {
	return scanJoinCode(s.pool.QueryRow(ctx, `SELECT `+joinCodeColumns+` FROM iam.iam_join_code
		WHERE code=$1 AND enabled`, strings.ToUpper(strings.TrimSpace(code))))
}

func (s *Store) GetJoinCode(ctx context.Context, id uuid.UUID) (JoinCode, error) {
	return scanJoinCode(s.pool.QueryRow(ctx, `SELECT `+joinCodeColumns+` FROM iam.iam_join_code WHERE id=$1`, id))
}

func (s *Store) DisableJoinCode(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var platformID uuid.UUID
		var code string
		err := tx.QueryRow(ctx, `UPDATE iam.iam_join_code SET enabled=false WHERE id=$1
			RETURNING platform_id, code`, id).Scan(&platformID, &code)
		if err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "JOIN_CODE_DISABLED", "JOIN_CODE", id,
			map[string]any{"platform_id": platformID, "code": codeHint(code),
				"code_fingerprint": codeFingerprint(code)})
	})
}

func newJoinCode() (string, error) {
	buf := make([]byte, 16) // 128 bits
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(buf)), nil
}

// usable reports whether the code may still be redeemed right now.
func (c JoinCode) usable() error {
	if !c.Enabled {
		return fmt.Errorf("%w: join code is disabled", ErrForbidden)
	}
	if c.ExpiresAt != nil && time.Now().After(*c.ExpiresAt) {
		return fmt.Errorf("%w: join code has expired", ErrForbidden)
	}
	if c.MaxUses > 0 && c.UsedCount >= c.MaxUses {
		return fmt.Errorf("%w: join code has no uses left", ErrForbidden)
	}
	return nil
}

// RegisterWithJoinCode records an intent bound to an email address. It is
// idempotent per (code, email).

// codeHint keeps the last four characters so an operator can tell two codes
// apart without the audit log leaking a usable credential.
// codeFingerprint is a short, non-reversible label so two codes can be told
// apart in the audit trail without keeping a redeemable secret.
func codeFingerprint(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:6])
}

func codeHint(code string) string {
	code = strings.TrimSpace(code)
	if len(code) <= 4 {
		return "••••"
	}
	return "••••" + code[len(code)-4:]
}
