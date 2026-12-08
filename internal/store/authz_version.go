package store

import "context"

// AuthzVersion is a monotonically increasing version bumped by every
// authorization-relevant mutation. It is used as a cache generation.
func (s *Store) AuthzVersion(ctx context.Context) (int64, error) {
	var version int64
	err := s.pool.QueryRow(ctx, `SELECT version FROM iam.iam_authz_version WHERE id=true`).Scan(&version)
	return version, mapError(err)
}
