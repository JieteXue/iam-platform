package store

import (
	"context"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
)

// ExportPlatformScopedGroups is the unpaginated variant used by CSV export.
func (s *Store) ExportPlatformScopedGroups(ctx context.Context, platformID uuid.UUID, q string) ([]model.Group, error) {
	rows, err := s.pool.Query(ctx, groupSelect+` WHERE `+platformGroupScope+`
		AND ($2 = '' OR g.code ILIKE '%'||$2||'%' OR g.name ILIKE '%'||$2||'%')
		ORDER BY g.group_type, g.code`, platformID, q)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.Group, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, mapError(rows.Err())
}
