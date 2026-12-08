package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// EmailJob is one queued transactional message. Body is decrypted on claim and
// never persisted in clear text.
type EmailJob struct {
	ID         uuid.UUID  `json:"id"`
	Kind       string     `json:"kind"`
	PlatformID *uuid.UUID `json:"platform_id,omitempty"`
	To         string     `json:"to"`
	Subject    string     `json:"subject"`
	Body       string     `json:"-"`
	Attempts   int        `json:"attempts"`
	CreatedAt  time.Time  `json:"created_at"`
}

type EmailJobInput struct {
	Kind       string
	PlatformID *uuid.UUID
	To         string
	Subject    string
	Body       string
}

// EnqueueEmailJob seals the body and inserts a pending job. The caller has
// already applied the per-recipient throttle.
func (s *Store) EnqueueEmailJob(ctx context.Context, in EmailJobInput) (uuid.UUID, error) {
	sealed, err := encodeSecret(s.notifyKey, in.Body)
	if err != nil {
		return uuid.Nil, fmt.Errorf("seal email body: %w", err)
	}
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `INSERT INTO iam.iam_email_job
		(kind, platform_id, to_email, subject, body_enc)
		VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		in.Kind, in.PlatformID, in.To, in.Subject, []byte(sealed)).Scan(&id)
	return id, mapError(err)
}

// ClaimEmailJobs moves up to limit due jobs to 'sending' and returns them with
// decrypted bodies. SKIP LOCKED keeps parallel workers from double-sending.
func (s *Store) ClaimEmailJobs(ctx context.Context, limit int) ([]EmailJob, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		WITH picked AS (
			SELECT id FROM iam.iam_email_job
			WHERE status='pending' AND next_attempt_at <= now()
			ORDER BY created_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE iam.iam_email_job j
		SET status='sending', attempts=j.attempts+1
		FROM picked
		WHERE j.id = picked.id
		RETURNING j.id, j.kind, j.platform_id, j.to_email, j.subject, j.body_enc, j.attempts, j.created_at`,
		limit)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]EmailJob, 0)
	for rows.Next() {
		var job EmailJob
		var sealed []byte
		if err := rows.Scan(&job.ID, &job.Kind, &job.PlatformID, &job.To, &job.Subject, &sealed, &job.Attempts, &job.CreatedAt); err != nil {
			return nil, mapError(err)
		}
		body, err := decodeSecret(s.notifyKey, string(sealed))
		if err != nil {
			return nil, err
		}
		job.Body = body
		out = append(out, job)
	}
	return out, mapError(rows.Err())
}

func (s *Store) MarkEmailJobSent(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE iam.iam_email_job
		SET status='sent', sent_at=now(), body_enc=NULL, last_error=''
		WHERE id=$1`, id)
	return mapError(err)
}

// MarkEmailJobFailed schedules the next attempt or gives up after maxAttempts,
// in which case the body is cleared.
func (s *Store) MarkEmailJobFailed(ctx context.Context, id uuid.UUID, lastError string, retryIn time.Duration, maxAttempts int) error {
	_, err := s.pool.Exec(ctx, `UPDATE iam.iam_email_job
		SET last_error=$2,
		    status = CASE WHEN attempts >= $3 THEN 'failed' ELSE 'pending' END,
		    next_attempt_at = CASE WHEN attempts >= $3 THEN next_attempt_at ELSE now() + $4::interval END,
		    body_enc = CASE WHEN attempts >= $3 THEN NULL ELSE body_enc END
		WHERE id=$1`, id, lastError, maxAttempts, retryIn.String())
	return mapError(err)
}

// PurgeEmailJobsBefore deletes terminal jobs older than cutoff.
func (s *Store) PurgeEmailJobsBefore(ctx context.Context, cutoff time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM iam.iam_email_job
		WHERE status IN ('sent','failed') AND created_at < $1`, cutoff)
	if err != nil {
		return 0, mapError(err)
	}
	return int(tag.RowsAffected()), nil
}

// EmailJobCounts returns pending/failed totals for status and metrics.
func (s *Store) EmailJobCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT status, count(*) FROM iam.iam_email_job GROUP BY status`)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, mapError(err)
		}
		out[status] = n
	}
	return out, mapError(rows.Err())
}
