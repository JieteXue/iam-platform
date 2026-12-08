package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// APITokenPrefix marks a personal access token so the API can tell it apart
// from a Keycloak access token before doing any network work.
const APITokenPrefix = "iam_pat_"

const apiTokenColumns = `id, user_id, name, prefix, created_at, last_used_at, expires_at, revoked_at, platform_ids, scopes, integration_grants`

func hashAPIToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func scanAPIToken(row pgx.Row) (model.APIToken, error) {
	var t model.APIToken
	var grants []byte
	if err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt,
		&t.RevokedAt, &t.PlatformIDs, &t.Scopes, &grants); err != nil {
		return model.APIToken{}, mapError(err)
	}
	if len(grants) > 0 {
		_ = json.Unmarshal(grants, &t.IntegrationGrants)
	}
	if t.IntegrationGrants == nil {
		t.IntegrationGrants = []model.IntegrationGrant{}
	}
	return t, nil
}

// APITokenMeta is everything the request path needs to know about a token
// besides its owner: platform scope, expiry, granted scopes and display name.
type APITokenMeta struct {
	PlatformIDs []uuid.UUID
	ExpiresAt   *time.Time
	Scopes      []string
	Name        string
	Prefix      string
}

// CreateAPIToken issues a token for the given person and returns the secret
// exactly once, the way `gh auth token` style tools do.
func (s *Store) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string, expiresIn time.Duration, platformIDs []uuid.UUID, scopes []string, grants []model.IntegrationGrant, actor string) (model.APIToken, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return model.APIToken{}, "", fmt.Errorf("generate token: %w", err)
	}
	secret := APITokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	prefix := secret[:len(APITokenPrefix)+6]

	var expiresAt *time.Time
	if expiresIn > 0 {
		v := time.Now().Add(expiresIn)
		expiresAt = &v
	}
	if platformIDs == nil {
		platformIDs = []uuid.UUID{}
	}
	if scopes == nil {
		scopes = []string{}
	}
	if grants == nil {
		grants = []model.IntegrationGrant{}
	}
	grantsJSON, _ := json.Marshal(grants)
	var out model.APIToken
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `INSERT INTO iam.iam_api_token (user_id, name, prefix, secret_hash, expires_at, platform_ids, scopes, integration_grants)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			RETURNING `+apiTokenColumns,
			userID, strings.TrimSpace(name), prefix, hashAPIToken(secret), expiresAt, platformIDs, scopes, grantsJSON)
		var e error
		out, e = scanAPIToken(row)
		if e != nil {
			return e
		}
		return auditAndOutbox(ctx, tx, actor, "API_TOKEN_CREATED", "USER", userID,
			map[string]any{"token_id": out.ID, "name": out.Name, "scopes": out.Scopes},
			"API_TOKEN_CREATED", "USER", userID)
	})
	if err != nil {
		return model.APIToken{}, "", err
	}
	return out, secret, nil
}

func (s *Store) ListAPITokens(ctx context.Context, userID uuid.UUID) ([]model.APIToken, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+apiTokenColumns+`
		FROM iam.iam_api_token WHERE user_id=$1 AND revoked_at IS NULL ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.APIToken, 0)
	for rows.Next() {
		t, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, mapError(rows.Err())
}

// DeleteAPIToken removes the token row outright (the audit trail keeps the
// record), so a deleted token never shows up anywhere again.
func (s *Store) DeleteAPIToken(ctx context.Context, userID, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var name, prefix string
		if err := tx.QueryRow(ctx, `DELETE FROM iam.iam_api_token WHERE id=$1 AND user_id=$2
			RETURNING name, prefix`, id, userID).Scan(&name, &prefix); err != nil {
			return mapError(err)
		}
		return auditAndOutbox(ctx, tx, actor, "API_TOKEN_DELETED", "USER", userID,
			map[string]any{"token_id": id, "name": name, "prefix": prefix},
			"API_TOKEN_DELETED", "USER", userID)
	})
}

// ResolveAPIToken maps a secret to its owner. Expired and revoked tokens are
// not found, so a stale CLI keeps failing instead of silently acting as anyone.
func (s *Store) ResolveAPIToken(ctx context.Context, secret string) (model.User, uuid.UUID, error) {
	var u model.User
	var tokenID uuid.UUID
	err := s.pool.QueryRow(ctx, `UPDATE iam.iam_api_token t SET last_used_at=now()
		FROM iam.iam_user u
		WHERE t.secret_hash=$1 AND t.user_id=u.id AND t.revoked_at IS NULL
		  AND u.status='active'
		  AND (t.expires_at IS NULL OR t.expires_at > now())
		RETURNING u.id, u.username, u.display_name, COALESCE(u.email,''), COALESCE(u.employee_id,''),
			u.status, u.email_verified, u.created_at, u.updated_at, t.id`,
		hashAPIToken(secret)).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.EmployeeID,
		&u.Status, &u.EmailVerified, &u.CreatedAt, &u.UpdatedAt, &tokenID)
	if err != nil {
		return model.User{}, uuid.Nil, mapError(err)
	}
	return u, tokenID, nil
}

// APITokenMeta returns a token's platform scope, expiry, scopes and name. A
// scoped token can only mint children that are no wider and no longer-lived.
func (s *Store) APITokenMeta(ctx context.Context, tokenID uuid.UUID) (APITokenMeta, error) {
	var m APITokenMeta
	err := s.pool.QueryRow(ctx, `SELECT platform_ids, expires_at, scopes, name, prefix
		FROM iam.iam_api_token WHERE id=$1`, tokenID).
		Scan(&m.PlatformIDs, &m.ExpiresAt, &m.Scopes, &m.Name, &m.Prefix)
	if err != nil {
		return APITokenMeta{}, mapError(err)
	}
	return m, nil
}

// PrimaryIdentity returns the login identity bound to the account, so a bearer
// token minted by IAM (not Keycloak) can act as the same person.
func (s *Store) PrimaryIdentity(ctx context.Context, userID uuid.UUID) (issuer, subject string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT issuer, subject FROM iam.iam_identity
		WHERE user_id=$1 ORDER BY (provider='keycloak') DESC, created_at LIMIT 1`, userID).Scan(&issuer, &subject)
	return issuer, subject, mapError(err)
}

// RenameAPIToken is the GitHub "token note" edit.
func (s *Store) RenameAPIToken(ctx context.Context, userID, id uuid.UUID, name string) (model.APIToken, error) {
	row := s.pool.QueryRow(ctx, `UPDATE iam.iam_api_token SET name=$3
		WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL
		RETURNING `+apiTokenColumns, id, userID, strings.TrimSpace(name))
	return scanAPIToken(row)
}

// RegenerateAPIToken replaces the secret, like GitHub's "regenerate": the old
// token stops working immediately, name/expiry/scope stay the same.
func (s *Store) RegenerateAPIToken(ctx context.Context, userID, id uuid.UUID, actor string) (model.APIToken, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return model.APIToken{}, "", fmt.Errorf("generate token: %w", err)
	}
	secret := APITokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	prefix := secret[:len(APITokenPrefix)+6]
	var out model.APIToken
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE iam.iam_api_token
			SET secret_hash=$3, prefix=$4, last_used_at=NULL
			WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL
			RETURNING `+apiTokenColumns, id, userID, hashAPIToken(secret), prefix)
		var e error
		out, e = scanAPIToken(row)
		if e != nil {
			return e
		}
		return auditAndOutbox(ctx, tx, actor, "API_TOKEN_REGENERATED", "USER", userID,
			map[string]any{"token_id": id}, "API_TOKEN_REGENERATED", "USER", userID)
	})
	if err != nil {
		return model.APIToken{}, "", err
	}
	return out, secret, nil
}
