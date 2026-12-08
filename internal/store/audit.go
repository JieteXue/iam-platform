package store

import (
	"context"

	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/model"
)

// AuditFilter narrows audit queries; zero values mean "no constraint".
type AuditFilter struct {
	Q      string
	Action string
	Actor  string
	From   *time.Time
	To     *time.Time
	// PlatformID keeps only events about that platform (detail.platform_id).
	PlatformID string
}

func (f AuditFilter) where() (string, []any) {
	conds := []string{"TRUE"}
	args := []any{}
	if f.Q = strings.TrimSpace(f.Q); f.Q != "" {
		args = append(args, "%"+f.Q+"%")
		conds = append(conds, fmt.Sprintf(`(actor ILIKE $%d OR action ILIKE $%d OR subject_id::text ILIKE $%d OR detail::text ILIKE $%d)`, len(args), len(args), len(args), len(args)))
	}
	if f.Action = strings.TrimSpace(f.Action); f.Action != "" {
		args = append(args, f.Action)
		conds = append(conds, fmt.Sprintf("action = $%d", len(args)))
	}
	if f.Actor = strings.TrimSpace(f.Actor); f.Actor != "" {
		args = append(args, "%"+f.Actor+"%")
		conds = append(conds, fmt.Sprintf("actor ILIKE $%d", len(args)))
	}
	if f.PlatformID = strings.TrimSpace(f.PlatformID); f.PlatformID != "" {
		args = append(args, f.PlatformID)
		conds = append(conds, fmt.Sprintf("lower(detail->>'platform_id') = lower($%d)", len(args)))
	}
	if f.From != nil {
		args = append(args, *f.From)
		conds = append(conds, fmt.Sprintf("created_at >= $%d", len(args)))
	}
	if f.To != nil {
		args = append(args, *f.To)
		conds = append(conds, fmt.Sprintf("created_at < $%d", len(args)))
	}
	return strings.Join(conds, " AND "), args
}

// ListAuditLogsPage returns one page of audit events plus the total count.
func (s *Store) ListAuditLogsPage(ctx context.Context, filter AuditFilter, limit, offset int) ([]model.AuditLog, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where, args := filter.where()
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_audit_log WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `SELECT id, actor, action, subject_type, subject_id, detail, created_at
		FROM iam.iam_audit_log WHERE `+where+`
		ORDER BY id DESC LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	out := make([]model.AuditLog, 0)
	for rows.Next() {
		a, err := scanAuditLog(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, mapError(rows.Err())
}

// ExportAuditLogs returns up to max matching events, oldest first.
func (s *Store) ExportAuditLogs(ctx context.Context, filter AuditFilter, max int) ([]model.AuditLog, error) {
	if max <= 0 {
		max = 100000
	}
	where, args := filter.where()
	args = append(args, max)
	rows, err := s.pool.Query(ctx, `SELECT id, actor, action, subject_type, subject_id, detail, created_at
		FROM iam.iam_audit_log WHERE `+where+`
		ORDER BY id ASC LIMIT $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.AuditLog, 0)
	for rows.Next() {
		a, err := scanAuditLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapError(rows.Err())
}

// PurgeAuditLogs deletes events older than the cutoff and returns the count.
func (s *Store) PurgeAuditLogs(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM iam.iam_audit_log WHERE created_at < $1`, before)
	if err != nil {
		return 0, mapError(err)
	}
	return tag.RowsAffected(), nil
}

func scanAuditLog(row interface{ Scan(...any) error }) (model.AuditLog, error) {
	var a model.AuditLog
	var detail []byte
	if err := row.Scan(&a.ID, &a.Actor, &a.Action, &a.SubjectType, &a.SubjectID, &detail, &a.CreatedAt); err != nil {
		return a, mapError(err)
	}
	a.Detail = map[string]any{}
	_ = json.Unmarshal(detail, &a.Detail)
	return a, nil
}

func (s *Store) ListAuditLogs(ctx context.Context, limit, offset int) ([]model.AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `SELECT id, actor, action, subject_type, subject_id, detail, created_at
		FROM iam.iam_audit_log ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.AuditLog, 0)
	for rows.Next() {
		a, err := scanAuditLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapError(rows.Err())
}

func (s *Store) ListOutboxEvents(ctx context.Context, limit int, status string) ([]model.OutboxEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `SELECT id, event_id, event_type, aggregate_type, aggregate_id, payload, status, attempts,
		COALESCE(last_error,''), occurred_at, processed_at
		FROM iam.iam_outbox_event WHERE ($2='' OR status=$2) ORDER BY id DESC LIMIT $1`, limit, status)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.OutboxEvent, 0)
	for rows.Next() {
		var e model.OutboxEvent
		var payload []byte
		if err := rows.Scan(&e.ID, &e.EventID, &e.EventType, &e.AggregateType, &e.AggregateID, &payload,
			&e.Status, &e.Attempts, &e.LastError, &e.OccurredAt, &e.ProcessedAt); err != nil {
			return nil, mapError(err)
		}
		e.Payload = map[string]any{}
		_ = json.Unmarshal(payload, &e.Payload)
		out = append(out, e)
	}
	return out, mapError(rows.Err())
}

// ListAuditForUser returns recent audit entries that concern one person: the
// actions they performed and the events recorded against their account.
func (s *Store) ListAuditForUser(ctx context.Context, userID uuid.UUID, username string, limit int) ([]model.AuditLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `SELECT id, actor, action, subject_type, subject_id, detail, created_at
		FROM iam.iam_audit_log
		WHERE subject_id=$1 OR lower(actor)=lower($2)
		ORDER BY id DESC LIMIT $3`, userID, username, limit)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.AuditLog, 0, limit)
	for rows.Next() {
		a, err := scanAuditLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapError(rows.Err())
}
