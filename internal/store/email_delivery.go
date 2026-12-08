package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReserveEmailDelivery reserves one send for (email, kind) if it is inside the
// per-recipient limits. It returns (0, reason) when the send should be
// suppressed, and an id the caller releases if SMTP fails.
func (s *Store) ReserveEmailDelivery(ctx context.Context, email, kind, subject string, minInterval, dedupeWindow time.Duration, dailyCap int) (int64, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "generic"
	}
	if email == "" {
		return 0, "empty_recipient", nil
	}
	var id int64
	var reason string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		// Serialise decisions for one recipient so concurrent requests cannot
		// both slip under the limit.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, email); err != nil {
			return mapError(err)
		}
		var today int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM iam.iam_email_delivery
			WHERE email=$1 AND sent_at > date_trunc('day', now())`, email).Scan(&today); err != nil {
			return mapError(err)
		}
		if dailyCap > 0 && today >= dailyCap {
			reason = "daily_cap"
			return nil
		}
		if dedupeWindow > 0 && subject != "" {
			var duplicate bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM iam.iam_email_delivery
				WHERE email=$1 AND kind=$2 AND subject=$3 AND sent_at > $4)`,
				email, kind, subject, time.Now().Add(-dedupeWindow)).Scan(&duplicate); err != nil {
				return mapError(err)
			}
			if duplicate {
				reason = "duplicate"
				return nil
			}
		}
		if minInterval > 0 {
			var last *time.Time
			if err := tx.QueryRow(ctx, `SELECT max(sent_at) FROM iam.iam_email_delivery
				WHERE email=$1 AND kind=$2`, email, kind).Scan(&last); err != nil {
				return mapError(err)
			}
			if last != nil && time.Since(*last) < minInterval {
				reason = "min_interval"
				return nil
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_email_delivery WHERE sent_at < now() - interval '30 days'`); err != nil {
			return mapError(err)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO iam.iam_email_delivery(email, kind, subject)
			VALUES ($1,$2,$3) RETURNING id`, email, kind, subject).Scan(&id); err != nil {
			return mapError(err)
		}
		return nil
	})
	if err != nil {
		return 0, "", fmt.Errorf("reserve email: %w", err)
	}
	return id, reason, nil
}

// ReleaseEmailDelivery removes a reservation after a failed send so the next
// attempt is not blocked by the throttle.
func (s *Store) ReleaseEmailDelivery(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM iam.iam_email_delivery WHERE id=$1`, id)
	return mapError(err)
}
