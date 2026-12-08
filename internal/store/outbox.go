package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// ClaimOutboxEvents atomically leases pending events to this worker.
// Stale processing rows are reclaimed after five minutes.
func (s *Store) ClaimOutboxEvents(ctx context.Context, limit int) ([]model.OutboxEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		UPDATE iam.iam_outbox_event e
		SET status='processing', claimed_at=now()
		WHERE e.id IN (
			SELECT id FROM iam.iam_outbox_event
			WHERE (status='pending' OR (status='processing' AND claimed_at < now() - interval '5 minutes'))
			  AND attempts < 10
			ORDER BY id
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING e.id, e.event_id, e.event_type, e.aggregate_type, e.aggregate_id,
		          e.payload, e.status, e.attempts, COALESCE(e.last_error,''), e.occurred_at, e.processed_at`,
		limit)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.OutboxEvent, 0, limit)
	for rows.Next() {
		var e model.OutboxEvent
		var payload []byte
		if err := rows.Scan(&e.ID, &e.EventID, &e.EventType, &e.AggregateType, &e.AggregateID,
			&payload, &e.Status, &e.Attempts, &e.LastError, &e.OccurredAt, &e.ProcessedAt); err != nil {
			return nil, mapError(err)
		}
		e.Payload = map[string]any{}
		_ = jsonUnmarshal(payload, &e.Payload)
		out = append(out, e)
	}
	return out, mapError(rows.Err())
}

func (s *Store) MarkOutboxDone(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE iam.iam_outbox_event
		SET status='done', processed_at=now(), claimed_at=NULL, last_error=NULL
		WHERE id=$1`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkOutboxFailed(ctx context.Context, id int64, cause error) error {
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	tag, err := s.pool.Exec(ctx, `UPDATE iam.iam_outbox_event
		SET attempts=attempts+1,
		    status=CASE WHEN attempts+1 >= 10 THEN 'failed' ELSE 'pending' END,
		    last_error=$2,
		    claimed_at=NULL
		WHERE id=$1`, id, msg)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RetryOutboxEvent moves a failed event back to pending.
func (s *Store) RetryOutboxEvent(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE iam.iam_outbox_event
		SET status='pending', attempts=0, last_error=NULL, claimed_at=NULL
		WHERE id=$1 AND status='failed'`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAllOutboxDone is used after a full rebuild: existing relations are
// already projected, so historical events do not need replaying.
func (s *Store) MarkAllOutboxDone(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE iam.iam_outbox_event
		SET status='done', processed_at=now(), claimed_at=NULL
		WHERE status IN ('pending','processing')`)
	if err != nil {
		return 0, mapError(err)
	}
	return tag.RowsAffected(), nil
}

// BindingProjection is the data needed to build an OpenFGA role tuple.
type BindingProjection struct {
	SubjectType  string
	SubjectID    uuid.UUID
	PlatformCode string
	RoleCode     string
	ScopeType    string
	ScopeID      *uuid.UUID
}

func (s *Store) LoadGroupBindingProjection(ctx context.Context, bindingID uuid.UUID) (BindingProjection, error) {
	var p BindingProjection
	err := s.pool.QueryRow(ctx, `
		SELECT 'GROUP', b.group_id, pl.code, r.code, b.scope_type, b.scope_id
		FROM iam.iam_group_role_binding b
		JOIN iam.iam_platform pl ON pl.id=b.platform_id
		JOIN iam.iam_role r ON r.id=b.role_id
		WHERE b.id=$1`, bindingID).
		Scan(&p.SubjectType, &p.SubjectID, &p.PlatformCode, &p.RoleCode, &p.ScopeType, &p.ScopeID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return p, ErrNotFound
		}
		return p, mapError(err)
	}
	return p, nil
}

func (s *Store) LoadUserBindingProjection(ctx context.Context, bindingID uuid.UUID) (BindingProjection, error) {
	var p BindingProjection
	err := s.pool.QueryRow(ctx, `
		SELECT 'USER', b.user_id, pl.code, r.code, b.scope_type, b.scope_id
		FROM iam.iam_user_role_binding b
		JOIN iam.iam_platform pl ON pl.id=b.platform_id
		JOIN iam.iam_role r ON r.id=b.role_id
		WHERE b.id=$1`, bindingID).
		Scan(&p.SubjectType, &p.SubjectID, &p.PlatformCode, &p.RoleCode, &p.ScopeType, &p.ScopeID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return p, ErrNotFound
		}
		return p, mapError(err)
	}
	return p, nil
}
