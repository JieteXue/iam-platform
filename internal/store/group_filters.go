package store

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Filter rules (flat legacy or nested tree) are evaluated by
// iam.user_matches_group_filter so preview, apply and dynamic groups share one
// implementation.
const memberFilterBase = `u.status='active' AND iam.user_matches_group_filter(u.id, $1::jsonb)`

// FilterGroupMembers previews the people a filter selects, skipping people who
// are already effective members of `exclude`.
func (s *Store) FilterGroupMembers(ctx context.Context, f json.RawMessage, exclude *uuid.UUID, limit, offset int) ([]model.User, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	where := memberFilterBase
	args := []any{filterArg(f)}
	if exclude != nil {
		where += ` AND NOT EXISTS (SELECT 1 FROM iam.group_effective_members($2::uuid) e WHERE e.user_id=u.id)`
		args = append(args, *exclude)
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_user u WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	n := len(args)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `SELECT `+userColumnsU+` FROM iam.iam_user u WHERE `+where+
		fmt.Sprintf(` ORDER BY u.username LIMIT $%d OFFSET $%d`, n+1, n+2), args...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	out := []model.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, mapError(rows.Err())
}

// filterArg passes an empty filter through as SQL NULL (matches nobody).
func filterArg(f json.RawMessage) any {
	if len(f) == 0 {
		return nil
	}
	return []byte(f)
}

func filterUserIDsTx(ctx context.Context, tx pgx.Tx, f json.RawMessage, exclude *uuid.UUID) ([]uuid.UUID, error) {
	where := memberFilterBase
	args := []any{filterArg(f)}
	if exclude != nil {
		where += ` AND NOT EXISTS (SELECT 1 FROM iam.group_effective_members($2::uuid) e WHERE e.user_id=u.id)`
		args = append(args, *exclude)
	}
	rows, err := tx.Query(ctx, `SELECT u.id FROM iam.iam_user u WHERE `+where+` ORDER BY u.id`, args...)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, mapError(rows.Err())
}

func applyFilterToGroupTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, f json.RawMessage, actor string) (int, error) {
	ids, err := filterUserIDsTx(ctx, tx, f, &groupID)
	if err != nil {
		return 0, err
	}
	// The audit/outbox row must carry the platform so the platform-scoped
	// audit view (which filters on lower(detail->>'platform_id')) sees it.
	platformID, err := groupPlatformID(ctx, tx, groupID)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, uid := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_group_member(group_id,user_id) VALUES ($1,$2)
			ON CONFLICT (group_id,user_id) DO NOTHING`, groupID, uid); err != nil {
			return added, mapError(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_outbox_event(event_type,aggregate_type,aggregate_id,payload,platform_id)
			VALUES ('GROUP_MEMBER_ADDED','GROUP',$1,$2::jsonb,$3)`, groupID,
			jsonBytes(map[string]any{"platform_id": platformID, "group_id": groupID, "user_id": uid}),
			platformID); err != nil {
			return added, err
		}
		added++
	}
	if added > 0 {
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_authz_version SET version=version+1 WHERE id=true`); err != nil {
			return added, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_audit_log(actor,action,subject_type,subject_id,detail)
			VALUES ($1,'GROUP_MEMBERS_ADDED_BY_FILTER','GROUP',$2,$3::jsonb)`,
			actor, groupID, jsonBytes(map[string]any{"platform_id": platformID, "group_id": groupID, "added": added})); err != nil {
			return added, err
		}
	}
	return added, nil
}

// AddGroupMembersByFilter adds every active person the filter selects, skipping
// people who are already effective members (direct or inherited).
func (s *Store) AddGroupMembersByFilter(ctx context.Context, groupID uuid.UUID, f json.RawMessage, actor string) (int, error) {
	added := 0
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		added, err = applyFilterToGroupTx(ctx, tx, groupID, f, actor)
		return err
	})
	return added, err
}

// MemberFilterImpact reports how many people a new rule would add to a group
// and how many current effective members it would drop.
func (s *Store) MemberFilterImpact(ctx context.Context, groupID uuid.UUID, f json.RawMessage) (added, removed int, err error) {
	arg := filterArg(f)
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_user u
		WHERE u.status='active'
		  AND iam.user_matches_group_filter(u.id, $2::jsonb)
		  AND NOT EXISTS (SELECT 1 FROM iam.group_effective_members($1) e WHERE e.user_id=u.id)`,
		groupID, arg).Scan(&added); err != nil {
		return 0, 0, mapError(err)
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM iam.group_effective_members($1) e
		WHERE NOT iam.user_matches_group_filter(e.user_id, $2::jsonb)`,
		groupID, arg).Scan(&removed); err != nil {
		return added, 0, mapError(err)
	}
	return added, removed, nil
}

// MemberFilterDiff returns the people a rule would add / drop for a group.
func (s *Store) MemberFilterDiff(ctx context.Context, groupID uuid.UUID, f json.RawMessage, limit int) (added, removed []model.User, err error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	arg := filterArg(f)
	rows, err := s.pool.Query(ctx, `SELECT `+userColumnsU+` FROM iam.iam_user u
		WHERE u.status='active'
		  AND iam.user_matches_group_filter(u.id, $2::jsonb)
		  AND NOT EXISTS (SELECT 1 FROM iam.group_effective_members($1) e WHERE e.user_id=u.id)
		ORDER BY u.username LIMIT $3`, groupID, arg, limit)
	if err != nil {
		return nil, nil, mapError(err)
	}
	added = []model.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			rows.Close()
			return nil, nil, err
		}
		added = append(added, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, mapError(err)
	}

	rows, err = s.pool.Query(ctx, `SELECT `+userColumnsU+` FROM iam.iam_user u
		WHERE EXISTS (SELECT 1 FROM iam.group_effective_members($1) e WHERE e.user_id=u.id)
		  AND NOT iam.user_matches_group_filter(u.id, $2::jsonb)
		ORDER BY u.username LIMIT $3`, groupID, arg, limit)
	if err != nil {
		return nil, nil, mapError(err)
	}
	defer rows.Close()
	removed = []model.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, nil, err
		}
		removed = append(removed, u)
	}
	return added, removed, mapError(rows.Err())
}
