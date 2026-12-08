package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

// RecordSessionDevice remembers which browser (User-Agent) a Keycloak session
// belongs to. Keycloak sessions themselves do not carry a User-Agent, so the
// console reports it on its first authenticated call.
func (s *Store) RecordSessionDevice(ctx context.Context, userID uuid.UUID, sessionID, userAgent string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}
	// updated_at is the row's last-activity stamp used by the retention sweep,
	// so refresh it on every authenticated call, throttled to at most once an
	// hour per session to avoid a write on each request.
	_, err := s.pool.Exec(ctx, `INSERT INTO iam.session_device (session_id, user_id, user_agent)
		VALUES ($1, $2, $3)
		ON CONFLICT (session_id) DO UPDATE
		SET user_id = EXCLUDED.user_id,
		    user_agent = EXCLUDED.user_agent,
		    updated_at = now()
		WHERE iam.session_device.user_agent IS DISTINCT FROM EXCLUDED.user_agent
		   OR iam.session_device.updated_at < now() - interval '1 hour'`,
		sessionID, userID, strings.TrimSpace(userAgent))
	return err
}

// SessionDevices returns session id -> User-Agent for the given sessions.
func (s *Store) SessionDevices(ctx context.Context, sessionIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(sessionIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT session_id, user_agent FROM iam.session_device WHERE session_id = ANY($1)`, sessionIDs)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ua string
		if err := rows.Scan(&id, &ua); err != nil {
			return out, err
		}
		out[id] = ua
	}
	return out, rows.Err()
}

// CountSessionsOlderThan reports how many device rows a retention sweep at
// cutoff would remove (dry-run counterpart of DeleteSessionsOlderThan).
func (s *Store) CountSessionsOlderThan(ctx context.Context, cutoff time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM iam.session_device WHERE updated_at < $1`, cutoff).Scan(&n)
	return n, err
}

// DeleteSessionsOlderThan prunes device rows whose last recorded activity is
// older than cutoff and reports how many were removed. RecordSessionDevice
// refreshes updated_at on authenticated calls (at most once an hour per
// session), so a stale row means the Keycloak session it described is long
// gone — provided the auth session lifespan is shorter than the retention
// window. Foreign-key cascade already handles users.
func (s *Store) DeleteSessionsOlderThan(ctx context.Context, cutoff time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM iam.session_device WHERE updated_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
