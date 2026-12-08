package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/JieteXue/iam-platform/internal/groups"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/platform/errs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Store) AddGroupMember(ctx context.Context, groupID, userID uuid.UUID, expiresAt *time.Time, actor string) (model.GroupMember, error) {
	var out model.GroupMember
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var userStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_user WHERE id=$1`, userID).Scan(&userStatus); err != nil {
			return mapError(err)
		}
		var groupStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam.iam_group WHERE id=$1 FOR SHARE`, groupID).Scan(&groupStatus); err != nil {
			return mapError(err)
		}
		var direct bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_group_member WHERE group_id=$1 AND user_id=$2)`,
			groupID, userID).Scan(&direct); err != nil {
			return mapError(err)
		}
		inherited := false
		if !direct {
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.group_effective_members($1) WHERE user_id=$2)`,
				groupID, userID).Scan(&inherited); err != nil {
				return mapError(err)
			}
		}
		decision, derr := groups.DecideMemberAdd(userStatus, groupStatus, direct, inherited)
		if derr != nil {
			return mapMemberDecision(derr)
		}
		if !decision.Direct {
			// Already a member via an included group: adding a direct row
			// would make the person look removable here. Keep it inherited.
			err := tx.QueryRow(ctx, `SELECT username, COALESCE(NULLIF(display_name,''), username), COALESCE(email,'')
				FROM iam.iam_user WHERE id=$1`, userID).Scan(&out.Username, &out.DisplayName, &out.Email)
			if err != nil {
				return mapError(err)
			}
			out.UserID = userID
			out.Status = "active"
			out.Direct = false
			return nil
		}
		err := tx.QueryRow(ctx, `INSERT INTO iam.iam_group_member(group_id, user_id, expires_at)
			VALUES ($1,$2,$3)
			ON CONFLICT (group_id, user_id) DO UPDATE SET status='active', expires_at=EXCLUDED.expires_at
			RETURNING joined_at, expires_at, status`, groupID, userID, expiresAt).
			Scan(&out.JoinedAt, &out.ExpiresAt, &out.Status)
		if err != nil {
			return mapError(err)
		}
		out.UserID = userID
		out.Direct = true
		if err := tx.QueryRow(ctx, `SELECT username, COALESCE(NULLIF(display_name,''), username), COALESCE(email,'') FROM iam.iam_user WHERE id=$1`, userID).
			Scan(&out.Username, &out.DisplayName, &out.Email); err != nil {
			return mapError(err)
		}
		platformID, perr := groupPlatformID(ctx, tx, groupID)
		if perr != nil {
			return perr
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_MEMBER_ADDED", "GROUP", groupID,
			map[string]any{"platform_id": platformID, "group_id": groupID, "user_id": userID, "username": out.Username, "expires_at": expiresAt},
			"GROUP_MEMBER_ADDED", "GROUP", groupID)
	})
	return out, err
}

func (s *Store) RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM iam.iam_group_member WHERE group_id=$1 AND user_id=$2`, groupID, userID)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			var inherited bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.group_effective_members($1) WHERE user_id=$2)`,
				groupID, userID).Scan(&inherited); err != nil {
				return mapError(err)
			}
			if inherited {
				return fmt.Errorf("%w: this member is inherited from an included group; freeze or remove that inclusion instead", ErrValidation)
			}
			return ErrNotFound
		}
		platformID, perr := groupPlatformID(ctx, tx, groupID)
		if perr != nil {
			return perr
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_MEMBER_REMOVED", "GROUP", groupID,
			map[string]any{"platform_id": platformID, "group_id": groupID, "user_id": userID},
			"GROUP_MEMBER_REMOVED", "GROUP", groupID)
	})
}

func (s *Store) ListGroupMembers(ctx context.Context, groupID uuid.UUID, q string, limit, offset int) ([]model.GroupMember, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(DISTINCT e.user_id)
		FROM iam.group_effective_members($1) e
		JOIN iam.iam_user u ON u.id=e.user_id
		WHERE ($2='' OR u.username ILIKE '%'||$2||'%' OR u.display_name ILIKE '%'||$2||'%'
		       OR COALESCE(u.email,'') ILIKE '%'||$2||'%')`, groupID, q).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := s.pool.Query(ctx, `
		WITH e AS (SELECT * FROM iam.group_effective_members($1)),
		agg AS (
			SELECT e.user_id,
			       bool_or(e.is_direct) AS direct,
			       min(e.joined_at) AS joined_at,
			       jsonb_agg(DISTINCT jsonb_build_object(
			           'inclusion_id', e.inclusion_id,
			           'group_id', e.source_group_id,
			           'name', sg.name,
			           'mode', i.mode))
			         FILTER (WHERE e.inclusion_id IS NOT NULL) AS sources
			FROM e
			LEFT JOIN iam.iam_group sg ON sg.id=e.source_group_id
			LEFT JOIN iam.iam_group_inclusion i ON i.id=e.inclusion_id
			GROUP BY e.user_id
		)
		SELECT u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username), COALESCE(u.email,''),
		       COALESCE(agg.joined_at, now()), agg.direct, COALESCE(agg.sources, '[]'::jsonb)
		FROM agg JOIN iam.iam_user u ON u.id=agg.user_id
		WHERE ($2='' OR u.username ILIKE '%'||$2||'%' OR u.display_name ILIKE '%'||$2||'%'
		       OR COALESCE(u.email,'') ILIKE '%'||$2||'%')
		ORDER BY u.username LIMIT $3 OFFSET $4`, groupID, q, limit, offset)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	out := make([]model.GroupMember, 0)
	for rows.Next() {
		var m model.GroupMember
		var sources []byte
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Email, &m.JoinedAt, &m.Direct, &sources); err != nil {
			return nil, 0, err
		}
		m.Status = "active"
		if len(sources) > 0 {
			_ = json.Unmarshal(sources, &m.Sources)
		}
		out = append(out, m)
	}
	return out, total, mapError(rows.Err())
}

func (s *Store) ListUserGroups(ctx context.Context, userID uuid.UUID) ([]model.Group, error) {
	rows, err := s.pool.Query(ctx, groupSelect+`
		JOIN iam.iam_group_member m ON m.group_id=g.id
		WHERE m.user_id=$1 AND m.status='active' AND (m.expires_at IS NULL OR m.expires_at > now())
		  AND g.status='active'
		ORDER BY g.group_type, g.code`, userID)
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

// mapMemberDecision turns the domain's classified error into the store's
// sentinels, keeping the historical API messages.
func mapMemberDecision(err error) error {
	if errors.Is(err, groups.ErrUserInactive) {
		return ErrValidation
	}
	if kind, ok := errs.KindOf(err); ok {
		switch kind {
		case errs.NotFound:
			return ErrNotFound
		case errs.Invalid:
			return fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
	}
	return err
}
