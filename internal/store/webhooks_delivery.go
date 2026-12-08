package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/webhook"
)

func (s *Store) ListWebhookDeliveries(ctx context.Context, webhookID uuid.UUID, status string, limit int) ([]model.WebhookDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `SELECT id, webhook_id, event_id, event_type, status, attempts,
		next_attempt_at, last_error, response_status, created_at, delivered_at
		FROM iam.iam_webhook_delivery
		WHERE webhook_id=$1 AND ($2='' OR status=$2)
		ORDER BY id DESC LIMIT $3`, webhookID, status, limit)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.WebhookDelivery, 0)
	for rows.Next() {
		var d model.WebhookDelivery
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.EventID, &d.EventType, &d.Status, &d.Attempts,
			&d.NextAttemptAt, &d.LastError, &d.ResponseStatus, &d.CreatedAt, &d.DeliveredAt); err != nil {
			return nil, mapError(err)
		}
		out = append(out, d)
	}
	return out, mapError(rows.Err())
}

// EnqueueWebhookDeliveries turns new outbox events into deliveries for matching
// subscriptions and advances the worker cursor.
func (s *Store) EnqueueWebhookDeliveries(ctx context.Context, limit int) (int, int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var inserted int
	var cursor int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT value FROM iam.iam_worker_cursor WHERE name='webhook' FOR UPDATE`).Scan(&cursor); err != nil {
			return mapError(err)
		}
		var maxID int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(id), $1::bigint) FROM iam.iam_outbox_event WHERE id > $1::bigint`, cursor).Scan(&maxID); err != nil {
			return mapError(err)
		}
		if maxID > cursor {
			tag, err := tx.Exec(ctx, `
				INSERT INTO iam.iam_webhook_delivery (webhook_id, event_id, event_type, payload)
				SELECT w.id, e.id, e.event_type, jsonb_build_object(
					'id', e.event_id,
					'type', e.event_type,
					'occurred_at', e.occurred_at,
					'platform_id', e.platform_id,
					'aggregate', jsonb_build_object('type', e.aggregate_type, 'id', e.aggregate_id),
					'data', e.payload)
				FROM iam.iam_outbox_event e
				JOIN iam.iam_webhook w
				  ON w.enabled
				 AND (w.platform_id IS NULL OR w.platform_id = e.platform_id)
				 AND (cardinality(w.events) = 0 OR e.event_type = ANY(w.events))
				WHERE e.id > $1::bigint AND e.id <= $2::bigint
				ON CONFLICT (webhook_id, event_id) DO NOTHING`, cursor, maxID)
			if err != nil {
				return mapError(err)
			}
			inserted = int(tag.RowsAffected())
			if _, err := tx.Exec(ctx, `UPDATE iam.iam_worker_cursor SET value=$1::bigint WHERE name='webhook'`, maxID); err != nil {
				return mapError(err)
			}
			cursor = maxID
		}
		return nil
	})
	return inserted, cursor, err
}

// WebhookJob is a claimed delivery with everything needed to send it.
type WebhookJob struct {
	DeliveryID int64
	WebhookID  uuid.UUID
	EventID    int64
	EventType  string
	URL        string
	Secret     string
	MaxRetries int
	Attempts   int
	Payload    []byte
}

// ClaimWebhookDeliveries leases due deliveries for this worker.
func (s *Store) ClaimWebhookDeliveries(ctx context.Context, limit int) ([]WebhookJob, error) {
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		WITH picked AS (
			SELECT d.id FROM iam.iam_webhook_delivery d
			WHERE d.status='pending' AND d.next_attempt_at <= now()
			ORDER BY d.id
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE iam.iam_webhook_delivery d
		SET next_attempt_at = now() + interval '2 minutes'
		FROM picked, iam.iam_webhook w
		WHERE d.id = picked.id AND w.id = d.webhook_id
		RETURNING d.id, d.webhook_id, d.event_id, d.event_type, d.payload, d.attempts,
		          w.url, w.secret, w.max_retries`, limit)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]WebhookJob, 0)
	for rows.Next() {
		var j WebhookJob
		if err := rows.Scan(&j.DeliveryID, &j.WebhookID, &j.EventID, &j.EventType, &j.Payload,
			&j.Attempts, &j.URL, &j.Secret, &j.MaxRetries); err != nil {
			return nil, mapError(err)
		}
		out = append(out, j)
	}
	return out, mapError(rows.Err())
}

// CompleteWebhookDelivery records the outcome of one attempt.
func (s *Store) CompleteWebhookDelivery(ctx context.Context, job WebhookJob, ok bool, responseStatus int, errMsg string, retryIn time.Duration) error {
	attempts := job.Attempts + 1
	switch {
	case ok:
		_, err := s.pool.Exec(ctx, `UPDATE iam.iam_webhook_delivery SET
			status='delivered', attempts=$2, response_status=$3, last_error='', delivered_at=now()
			WHERE id=$1`, job.DeliveryID, attempts, responseStatus)
		return mapError(err)
	case attempts >= job.MaxRetries:
		_, err := s.pool.Exec(ctx, `UPDATE iam.iam_webhook_delivery SET
			status='failed', attempts=$2, response_status=$3, last_error=$4, next_attempt_at=now()
			WHERE id=$1`, job.DeliveryID, attempts, responseStatus, errMsg)
		return mapError(err)
	default:
		if retryIn <= 0 {
			retryIn = webhook.Backoff(attempts)
		}
		_, err := s.pool.Exec(ctx, `UPDATE iam.iam_webhook_delivery SET
			status='pending', attempts=$2, response_status=$3, last_error=$4,
			next_attempt_at=now()+$5::interval
			WHERE id=$1`, job.DeliveryID, attempts, responseStatus, errMsg, retryIn.String())
		return mapError(err)
	}
}

// RetryWebhookDelivery re-queues a delivery (typically one in "failed" state).
func (s *Store) RetryWebhookDelivery(ctx context.Context, webhookID uuid.UUID, deliveryID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE iam.iam_webhook_delivery
		SET status='pending', attempts=0, next_attempt_at=now(), last_error='', response_status=NULL
		WHERE id=$1 AND webhook_id=$2 AND status <> 'pending'`, deliveryID, webhookID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
