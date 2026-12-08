package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// webhookURLHint is what the audit trail may remember about a target: scheme and
// host only. Slack-style endpoints carry their bearer secret in the path, so a
// verbatim URL in an export is a credential leak.
func webhookURLHint(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "***"
	}
	return u.Scheme + "://" + u.Host + "/***"
}

const webhookColumns = `id, platform_id, url, description, events::text[], enabled, max_retries, created_by, created_at, updated_at`

func scanWebhook(row pgx.Row) (model.Webhook, error) {
	var w model.Webhook
	var events []string
	err := row.Scan(&w.ID, &w.PlatformID, &w.URL, &w.Description, &events, &w.Enabled,
		&w.MaxRetries, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		return w, mapError(err)
	}
	if events == nil {
		events = []string{}
	}
	w.Events = events
	w.SecretSet = true
	return w, nil
}

func newWebhookSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "whsec_" + hex.EncodeToString(buf), nil
}

// CreateWebhook stores a subscription and returns the plaintext secret once.
func (s *Store) CreateWebhook(ctx context.Context, in model.CreateWebhookInput, actor string) (model.Webhook, string, error) {
	rawURL, events, retries, err := validateWebhook(in)
	if err != nil {
		return model.Webhook{}, "", err
	}
	secret := strings.TrimSpace(in.Secret)
	if secret == "" {
		secret, err = newWebhookSecret()
		if err != nil {
			return model.Webhook{}, "", err
		}
	}
	var out model.Webhook
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanWebhook(tx.QueryRow(ctx, `INSERT INTO iam.iam_webhook
			(platform_id, url, secret, description, events, max_retries, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING `+webhookColumns,
			in.PlatformID, rawURL, secret, strings.TrimSpace(in.Description), events, retries, actor))
		if err != nil {
			return err
		}
		detail := map[string]any{"url": webhookURLHint(rawURL), "events": events, "platform_id": in.PlatformID}
		return writeAudit(ctx, tx, actor, "WEBHOOK_CREATED", "WEBHOOK", out.ID, detail)
	})
	if err != nil {
		return model.Webhook{}, "", err
	}
	return out, secret, nil
}

func (s *Store) ListWebhooks(ctx context.Context, platformID *uuid.UUID) ([]model.Webhook, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+webhookColumns+` FROM iam.iam_webhook
		WHERE ($1::uuid IS NULL OR platform_id = $1) ORDER BY created_at DESC`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Webhook, 0)
	for rows.Next() {
		w, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, mapError(rows.Err())
}

// GetWebhook returns the subscription including its secret (internal use).
func (s *Store) GetWebhook(ctx context.Context, id uuid.UUID) (model.Webhook, string, error) {
	var w model.Webhook
	var secret string
	var events []string
	err := s.pool.QueryRow(ctx, `SELECT `+webhookColumns+`, secret FROM iam.iam_webhook WHERE id=$1`, id).
		Scan(&w.ID, &w.PlatformID, &w.URL, &w.Description, &events, &w.Enabled, &w.MaxRetries,
			&w.CreatedBy, &w.CreatedAt, &w.UpdatedAt, &secret)
	if err != nil {
		return w, "", mapError(err)
	}
	if events == nil {
		events = []string{}
	}
	w.Events = events
	w.SecretSet = true
	return w, secret, nil
}

func (s *Store) UpdateWebhook(ctx context.Context, id uuid.UUID, in model.UpdateWebhookInput, actor string) (model.Webhook, error) {
	var out model.Webhook
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		current, _, err := scanWebhookSecret(tx.QueryRow(ctx, `SELECT `+webhookColumns+`, secret FROM iam.iam_webhook WHERE id=$1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		rawURL := current.URL
		if in.URL != nil {
			v, _, _, verr := validateWebhook(model.CreateWebhookInput{URL: *in.URL})
			if verr != nil {
				return verr
			}
			rawURL = v
		}
		events := current.Events
		if in.Events != nil {
			_, evs, _, verr := validateWebhook(model.CreateWebhookInput{URL: rawURL, Events: *in.Events})
			if verr != nil {
				return verr
			}
			events = evs
		}
		desc := current.Description
		if in.Description != nil {
			desc = strings.TrimSpace(*in.Description)
		}
		enabled := current.Enabled
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		retries := current.MaxRetries
		if in.MaxRetries != nil {
			if *in.MaxRetries < 0 || *in.MaxRetries > 20 {
				return fmt.Errorf("%w: max_retries must be between 0 and 20", ErrValidation)
			}
			retries = *in.MaxRetries
		}
		out, err = scanWebhook(tx.QueryRow(ctx, `UPDATE iam.iam_webhook SET
			url=$2, description=$3, events=$4, enabled=$5, max_retries=$6
			WHERE id=$1 RETURNING `+webhookColumns,
			id, rawURL, desc, events, enabled, retries))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "WEBHOOK_UPDATED", "WEBHOOK", id,
			map[string]any{"platform_id": out.PlatformID, "url": webhookURLHint(rawURL), "events": events, "enabled": enabled})
	})
	return out, err
}

func scanWebhookSecret(row pgx.Row) (model.Webhook, string, error) {
	var w model.Webhook
	var secret string
	var events []string
	err := row.Scan(&w.ID, &w.PlatformID, &w.URL, &w.Description, &events, &w.Enabled,
		&w.MaxRetries, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt, &secret)
	if err != nil {
		return w, "", mapError(err)
	}
	if events == nil {
		events = []string{}
	}
	w.Events = events
	w.SecretSet = true
	return w, secret, nil
}

func (s *Store) DeleteWebhook(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var platformID *uuid.UUID
		err := tx.QueryRow(ctx, `DELETE FROM iam.iam_webhook WHERE id=$1 RETURNING platform_id`, id).Scan(&platformID)
		if err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "WEBHOOK_DELETED", "WEBHOOK", id, map[string]any{"platform_id": platformID})
	})
}

// RotateWebhookSecret generates a new signing secret and returns it once.
func (s *Store) RotateWebhookSecret(ctx context.Context, id uuid.UUID, actor string) (string, error) {
	secret, err := newWebhookSecret()
	if err != nil {
		return "", err
	}
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var platformID *uuid.UUID
		err := tx.QueryRow(ctx, `UPDATE iam.iam_webhook SET secret=$2 WHERE id=$1 RETURNING platform_id`, id, secret).Scan(&platformID)
		if err != nil {
			return mapError(err)
		}
		return writeAudit(ctx, tx, actor, "WEBHOOK_SECRET_ROTATED", "WEBHOOK", id, map[string]any{"platform_id": platformID})
	})
	return secret, err
}
