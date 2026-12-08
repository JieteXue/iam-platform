// Package store implements PostgreSQL persistence for the IAM domain.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JieteXue/iam-platform/internal/secretbox"

	"github.com/JieteXue/iam-platform/database"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrConflict   = errors.New("conflict")
	ErrValidation = errors.New("validation failed")
	ErrForbidden  = errors.New("forbidden")
)

type Store struct {
	pool *pgxpool.Pool
	// notifyKey encrypts platform SMTP passwords and queued email bodies.
	// Nil keeps legacy plaintext behaviour (tests, local dev).
	notifyKey *secretbox.Key
}

// SetNotifySecretKey installs the AES-256-GCM key used for notification
// secrets. Bootstrap calls it once; a nil key leaves values in plaintext.
func (s *Store) SetNotifySecretKey(key *secretbox.Key) { s.notifyKey = key }

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MaxConnLifetime = time.Hour
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Migrate applies embedded SQL migrations in lexical order exactly once.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.schema_migrations (
		version text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(database.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.schema_migrations WHERE version=$1)`, name).Scan(&exists); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if exists {
			continue
		}
		body, err := database.Migrations.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		err = s.withTx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO public.schema_migrations(version) VALUES ($1)`, name)
			return err
		})
		if err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("%w: %s", ErrConflict, pgErr.Detail)
		case "23503", "23514", "22P02":
			return fmt.Errorf("%w: %s", ErrValidation, pgErr.Message)
		}
	}
	return err
}

func jsonBytes(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// writeAudit records an audit entry and advances the authorization cache
// generation. Used by flows that do not emit domain events (login, profile).
func writeAudit(ctx context.Context, tx pgx.Tx, actor, action, subjectType string, subjectID uuid.UUID, detail map[string]any) error {
	if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_audit_log(actor, action, subject_type, subject_id, detail)
		VALUES ($1,$2,$3,$4,$5::jsonb)`, actor, action, subjectType, subjectID, jsonBytes(detail)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE iam.iam_authz_version SET version=version+1 WHERE id=true`); err != nil {
		return err
	}
	return nil
}

// bumpAuthzState advances both fingerprints of the authorization state: the
// internal cache generation and the public policy_version that integration
// clients use to invalidate their own decision caches.
func bumpAuthzState(ctx context.Context, tx pgx.Tx, description string) error {
	if _, err := tx.Exec(ctx, `UPDATE iam.iam_authz_version SET version=version+1 WHERE id=true`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO iam.iam_policy_version(version, description)
		SELECT COALESCE(MAX(version),0)+1, $1 FROM iam.iam_policy_version`, description)
	return err
}

// auditAndOutbox records an audit entry and an outbox event in the same transaction.
func auditAndOutbox(ctx context.Context, tx pgx.Tx, actor, action, subjectType string, subjectID uuid.UUID, detail map[string]any, eventType, aggregateType string, aggregateID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_audit_log(actor, action, subject_type, subject_id, detail)
		VALUES ($1,$2,$3,$4,$5::jsonb)`, actor, action, subjectType, subjectID, jsonBytes(detail)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_outbox_event(event_type, aggregate_type, aggregate_id, payload, platform_id)
		VALUES ($1,$2,$3,$4::jsonb,$5)`, eventType, aggregateType, aggregateID, jsonBytes(detail), platformFromDetail(detail)); err != nil {
		return err
	}
	// Every authorization-relevant mutation advances the cache generation and
	// the public policy_version.
	return bumpAuthzState(ctx, tx, action)
}

// Exec runs a raw SQL statement against the pool (used by the seed command).
func (s *Store) Exec(ctx context.Context, sql string) error {
	_, err := s.pool.Exec(ctx, sql)
	return err
}

func (s *Store) PolicyVersion(ctx context.Context) (int, error) {
	var v int
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM iam.iam_policy_version`).Scan(&v)
	return v, err
}

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// platformFromDetail extracts an optional platform scope from an audit/outbox
// detail map so webhook subscriptions can filter by platform.
func platformFromDetail(detail map[string]any) any {
	v, ok := detail["platform_id"]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case uuid.UUID:
		if t == uuid.Nil {
			return nil
		}
		return t
	case *uuid.UUID:
		if t == nil || *t == uuid.Nil {
			return nil
		}
		return *t
	case string:
		if id, err := uuid.Parse(t); err == nil {
			return id
		}
	}
	return nil
}

// groupPlatformID resolves the platform of a group (nil for global groups).
func groupPlatformID(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (any, error) {
	var platformID *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT g.platform_id FROM iam.iam_group g WHERE g.id=$1`, groupID).Scan(&platformID)
	if err != nil {
		return nil, mapError(err)
	}
	if platformID == nil {
		return nil, nil
	}
	return *platformID, nil
}

// RecordAudit writes an audit entry outside a domain transaction (e.g. session
// operations performed against Keycloak).
func (s *Store) RecordAudit(ctx context.Context, actor, action, subjectType string, subjectID uuid.UUID, detail map[string]any) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		return writeAudit(ctx, tx, actor, action, subjectType, subjectID, detail)
	})
}
