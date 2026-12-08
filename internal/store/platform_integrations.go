package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

const integrationColumns = `i.platform_id, p.code, p.name, i.base_url, i.audience, i.capabilities, i.status, i.created_at, i.updated_at`

func scanIntegration(row pgx.Row) (model.PlatformIntegration, error) {
	var out model.PlatformIntegration
	var caps []byte
	if err := row.Scan(&out.PlatformID, &out.PlatformCode, &out.PlatformName, &out.BaseURL,
		&out.Audience, &caps, &out.Status, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return model.PlatformIntegration{}, mapError(err)
	}
	if len(caps) > 0 {
		_ = json.Unmarshal(caps, &out.Capabilities)
	}
	return out, nil
}

// UpsertPlatformIntegration registers or updates a platform's agent API.
func (s *Store) UpsertPlatformIntegration(ctx context.Context, in model.PlatformIntegration, actor string) (model.PlatformIntegration, error) {
	caps, err := json.Marshal(in.Capabilities)
	if err != nil {
		return model.PlatformIntegration{}, err
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "active"
	}
	var out model.PlatformIntegration
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `WITH up AS (
				INSERT INTO iam.iam_platform_integration (platform_id, base_url, audience, capabilities, status)
				VALUES ($1,$2,$3,$4,$5)
				ON CONFLICT (platform_id) DO UPDATE
				  SET base_url=EXCLUDED.base_url, audience=EXCLUDED.audience,
				      capabilities=EXCLUDED.capabilities, status=EXCLUDED.status, updated_at=now()
				RETURNING platform_id, base_url, audience, capabilities, status, created_at, updated_at
			) SELECT `+integrationColumns+` FROM up i JOIN iam.iam_platform p ON p.id=i.platform_id`,
			in.PlatformID, strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"), strings.TrimSpace(in.Audience), caps, status)
		var e error
		out, e = scanIntegration(row)
		if e != nil {
			return e
		}
		return auditAndOutbox(ctx, tx, actor, "INTEGRATION_REGISTERED", "PLATFORM", in.PlatformID,
			map[string]any{"base_url": out.BaseURL, "status": out.Status},
			"INTEGRATION_REGISTERED", "PLATFORM", in.PlatformID)
	})
	return out, err
}

// GetPlatformIntegration returns one platform's integration or ErrNotFound.
func (s *Store) GetPlatformIntegration(ctx context.Context, platformID uuid.UUID) (model.PlatformIntegration, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+integrationColumns+`
		FROM iam.iam_platform_integration i JOIN iam.iam_platform p ON p.id=i.platform_id
		WHERE i.platform_id=$1`, platformID)
	return scanIntegration(row)
}

// GetPlatformIntegrationByCode resolves by the platform's stable code.
func (s *Store) GetPlatformIntegrationByCode(ctx context.Context, code string) (model.PlatformIntegration, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+integrationColumns+`
		FROM iam.iam_platform_integration i JOIN iam.iam_platform p ON p.id=i.platform_id
		WHERE p.code=$1 AND p.status='active'`, strings.TrimSpace(code))
	return scanIntegration(row)
}

// ListActiveIntegrations lists every active integration (for token pickers).
func (s *Store) ListActiveIntegrations(ctx context.Context) ([]model.PlatformIntegration, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+integrationColumns+`
		FROM iam.iam_platform_integration i JOIN iam.iam_platform p ON p.id=i.platform_id
		WHERE i.status='active' AND p.status='active' ORDER BY p.name`)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.PlatformIntegration, 0)
	for rows.Next() {
		it, err := scanIntegration(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, mapError(rows.Err())
}

// APITokenGrants returns the platform API grants attached to a token.
func (s *Store) APITokenGrants(ctx context.Context, tokenID uuid.UUID) ([]model.IntegrationGrant, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT integration_grants FROM iam.iam_api_token WHERE id=$1`, tokenID).Scan(&raw); err != nil {
		return nil, mapError(err)
	}
	var grants []model.IntegrationGrant
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &grants); err != nil {
			return nil, fmt.Errorf("decode integration grants: %w", err)
		}
	}
	return grants, nil
}
