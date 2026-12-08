package store

import "context"

// OutboxStatusCounts returns outbox event counts grouped by status.
func (s *Store) OutboxStatusCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT status, count(*) FROM iam.iam_outbox_event GROUP BY status`)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, mapError(err)
		}
		out[status] = count
	}
	return out, mapError(rows.Err())
}
