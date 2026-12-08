package store

import (
	"context"
	"time"
)

// CountDeletedGroupsBefore reports how many soft-deleted groups are older than
// cutoff (by last update). DeleteGroup keeps a tombstone row — code rewritten to
// "<code>~del-…" — so the code stays reusable while history is preserved. Those
// tombstones are only useful for a while; this is the retention counterpart.
func (s *Store) CountDeletedGroupsBefore(ctx context.Context, cutoff time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM iam.iam_group WHERE status='deleted' AND updated_at < $1`, cutoff).Scan(&n)
	return n, err
}

// PurgeDeletedGroupsBefore hard-deletes tombstones older than cutoff. Child
// relations (members, role bindings, inclusions) cascade; DeleteGroup already
// detached children and revoked bindings, so no live data is affected.
func (s *Store) PurgeDeletedGroupsBefore(ctx context.Context, cutoff time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM iam.iam_group WHERE status='deleted' AND updated_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
