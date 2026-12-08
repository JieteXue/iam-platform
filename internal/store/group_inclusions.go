package store

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
)

func normalizeInclusionMode(mode string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case "", "LIVE":
		return "LIVE", nil
	case "FROZEN", "SNAPSHOT":
		return "FROZEN", nil
	default:
		return "", fmt.Errorf("%w: mode must be LIVE or FROZEN", ErrValidation)
	}
}

func validateInclusionTx(ctx context.Context, tx pgx.Tx, target, source uuid.UUID) error {
	if target == source {
		return fmt.Errorf("%w: a group cannot include itself", ErrValidation)
	}
	type groupInfo struct {
		groupType string
		status    string
		isPublic  bool
		platform  *uuid.UUID
	}
	load := func(id uuid.UUID) (groupInfo, error) {
		var g groupInfo
		err := tx.QueryRow(ctx, `SELECT group_type, status, is_public, platform_id FROM iam.iam_group WHERE id=$1`, id).
			Scan(&g.groupType, &g.status, &g.isPublic, &g.platform)
		if err != nil {
			return g, mapError(err)
		}
		return g, nil
	}
	targetInfo, err := load(target)
	if err != nil {
		return fmt.Errorf("%w: target group not found", ErrValidation)
	}
	sourceInfo, err := load(source)
	if err != nil {
		return fmt.Errorf("%w: source group not found", ErrValidation)
	}
	if targetInfo.status != "active" || sourceInfo.status != "active" {
		return fmt.Errorf("%w: both groups must be active", ErrValidation)
	}
	switch targetInfo.groupType {
	case "GLOBAL":
		if sourceInfo.groupType != "GLOBAL" {
			return fmt.Errorf("%w: global groups may only include other global groups", ErrValidation)
		}
	case "PLATFORM":
		if sourceInfo.groupType != "GLOBAL" && !(sourceInfo.groupType == "PLATFORM" && sourceInfo.isPublic) {
			return fmt.Errorf("%w: a platform group may include global groups or public platform groups", ErrValidation)
		}
	default:
		return fmt.Errorf("%w: unsupported group type", ErrValidation)
	}
	// A live cycle would make membership infinite.
	var cycle bool
	err = tx.QueryRow(ctx, `WITH RECURSIVE live(group_id) AS (
			SELECT source_group_id FROM iam.iam_group_inclusion WHERE target_group_id=$1 AND mode='LIVE'
			UNION
			SELECT i.source_group_id FROM live l
			JOIN iam.iam_group_inclusion i ON i.target_group_id=l.group_id AND i.mode='LIVE'
		) SELECT EXISTS(SELECT 1 FROM live WHERE group_id=$2)`, source, target).Scan(&cycle)
	if err != nil {
		return err
	}
	if cycle {
		return fmt.Errorf("%w: that inclusion would create a cycle", ErrValidation)
	}
	return nil
}

func sourceEffectiveUserIDsTx(ctx context.Context, tx pgx.Tx, source uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT user_id FROM iam.group_effective_members($1) ORDER BY user_id`, source)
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

func snapshotInclusionTx(ctx context.Context, tx pgx.Tx, inclusionID, source uuid.UUID) ([]uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_group_inclusion_member WHERE inclusion_id=$1`, inclusionID); err != nil {
		return nil, mapError(err)
	}
	ids, err := sourceEffectiveUserIDsTx(ctx, tx, source)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO iam.iam_group_inclusion_member(inclusion_id,user_id)
			VALUES ($1,$2) ON CONFLICT DO NOTHING`, inclusionID, id); err != nil {
			return nil, mapError(err)
		}
	}
	return ids, nil
}

func createInclusionTx(ctx context.Context, tx pgx.Tx, target, source uuid.UUID, mode, actor string) (model.GroupInclusion, error) {
	var out model.GroupInclusion
	mode, err := normalizeInclusionMode(mode)
	if err != nil {
		return out, err
	}
	if err := validateInclusionTx(ctx, tx, target, source); err != nil {
		return out, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO iam.iam_group_inclusion(target_group_id, source_group_id, mode, created_by)
		VALUES ($1,$2,$3,$4) RETURNING id, target_group_id, source_group_id, mode, created_by, created_at, updated_at`,
		target, source, mode, actor).
		Scan(&out.ID, &out.TargetGroupID, &out.SourceGroupID, &out.Mode, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return out, mapError(err)
	}
	var frozen []uuid.UUID
	if mode == "FROZEN" {
		frozen, err = snapshotInclusionTx(ctx, tx, out.ID, source)
		if err != nil {
			return out, err
		}
	}
	eventType := "GROUP_INCLUSION_SET"
	if mode == "FROZEN" {
		eventType = "GROUP_INCLUSION_FROZEN"
	}
	platformID, perr := groupPlatformID(ctx, tx, target)
	if perr != nil {
		return out, perr
	}
	if err := auditAndOutbox(ctx, tx, actor, "GROUP_INCLUSION_ADDED", "GROUP", target,
		map[string]any{"platform_id": platformID, "inclusion_id": out.ID, "target_group_id": target, "source_group_id": source,
			"mode": mode, "user_ids": frozen},
		eventType, "GROUP", target); err != nil {
		return out, err
	}
	return out, nil
}

// CreateGroupInclusion adds a dynamic or frozen source group to a target group.
func (s *Store) CreateGroupInclusion(ctx context.Context, target, source uuid.UUID, mode, actor string) (model.GroupInclusion, error) {
	var out model.GroupInclusion
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = createInclusionTx(ctx, tx, target, source, mode, actor)
		return err
	})
	return out, err
}

func (s *Store) ListGroupInclusions(ctx context.Context, target uuid.UUID) ([]model.GroupInclusion, error) {
	rows, err := s.pool.Query(ctx, `SELECT i.id, i.target_group_id, i.source_group_id, g.name, g.code, g.group_type,
			COALESCE(p.name,''), i.mode, i.created_by, i.created_at, i.updated_at,
			CASE WHEN i.mode='FROZEN'
			     THEN (SELECT count(*) FROM iam.iam_group_inclusion_member im WHERE im.inclusion_id=i.id)
			     ELSE (SELECT count(DISTINCT user_id) FROM iam.group_effective_members(i.source_group_id))
			END
		FROM iam.iam_group_inclusion i
		JOIN iam.iam_group g ON g.id=i.source_group_id
		LEFT JOIN iam.iam_platform p ON p.id=g.platform_id
		WHERE i.target_group_id=$1
		ORDER BY i.created_at`, target)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := []model.GroupInclusion{}
	for rows.Next() {
		var inc model.GroupInclusion
		if err := rows.Scan(&inc.ID, &inc.TargetGroupID, &inc.SourceGroupID, &inc.SourceGroupName,
			&inc.SourceGroupCode, &inc.SourceGroupType, &inc.SourcePlatform, &inc.Mode,
			&inc.CreatedBy, &inc.CreatedAt, &inc.UpdatedAt, &inc.MemberCount); err != nil {
			return nil, err
		}
		out = append(out, inc)
	}
	return out, mapError(rows.Err())
}

func loadInclusionTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (model.GroupInclusion, error) {
	var inc model.GroupInclusion
	err := tx.QueryRow(ctx, `SELECT id, target_group_id, source_group_id, mode FROM iam.iam_group_inclusion WHERE id=$1 FOR UPDATE`, id).
		Scan(&inc.ID, &inc.TargetGroupID, &inc.SourceGroupID, &inc.Mode)
	return inc, mapError(err)
}

func inclusionMemberIDsTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT user_id FROM iam.iam_group_inclusion_member WHERE inclusion_id=$1 ORDER BY user_id`, id)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var uid uuid.UUID
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		out = append(out, uid)
	}
	return out, mapError(rows.Err())
}

// FreezeGroupInclusion snapshots the source's current members and pauses sync.
func (s *Store) FreezeGroupInclusion(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		inc, err := loadInclusionTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if inc.Mode == "FROZEN" {
			return nil
		}
		ids, err := snapshotInclusionTx(ctx, tx, inc.ID, inc.SourceGroupID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group_inclusion SET mode='FROZEN', updated_at=now() WHERE id=$1`, id); err != nil {
			return mapError(err)
		}
		platformID, perr := groupPlatformID(ctx, tx, inc.TargetGroupID)
		if perr != nil {
			return perr
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_INCLUSION_FROZEN", "GROUP", inc.TargetGroupID,
			map[string]any{"platform_id": platformID, "inclusion_id": id, "target_group_id": inc.TargetGroupID, "source_group_id": inc.SourceGroupID,
				"mode": "FROZEN", "user_ids": ids}, "GROUP_INCLUSION_FROZEN", "GROUP", inc.TargetGroupID)
	})
}

// ResumeGroupInclusion drops the snapshot and follows the source group again.
func (s *Store) ResumeGroupInclusion(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		inc, err := loadInclusionTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if inc.Mode == "LIVE" {
			return nil
		}
		ids, err := inclusionMemberIDsTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_group_inclusion_member WHERE inclusion_id=$1`, id); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_group_inclusion SET mode='LIVE', updated_at=now() WHERE id=$1`, id); err != nil {
			return mapError(err)
		}
		platformID, perr := groupPlatformID(ctx, tx, inc.TargetGroupID)
		if perr != nil {
			return perr
		}
		return auditAndOutbox(ctx, tx, actor, "GROUP_INCLUSION_RESUMED", "GROUP", inc.TargetGroupID,
			map[string]any{"platform_id": platformID, "inclusion_id": id, "target_group_id": inc.TargetGroupID, "source_group_id": inc.SourceGroupID,
				"mode": "LIVE", "user_ids": ids}, "GROUP_INCLUSION_RESUMED", "GROUP", inc.TargetGroupID)
	})
}

func deleteInclusionTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, actor string) error {
	inc, err := loadInclusionTx(ctx, tx, id)
	if err != nil {
		return err
	}
	ids, err := inclusionMemberIDsTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM iam.iam_group_inclusion WHERE id=$1`, id); err != nil {
		return mapError(err)
	}
	platformID, perr := groupPlatformID(ctx, tx, inc.TargetGroupID)
	if perr != nil {
		return perr
	}
	return auditAndOutbox(ctx, tx, actor, "GROUP_INCLUSION_REMOVED", "GROUP", inc.TargetGroupID,
		map[string]any{"platform_id": platformID, "inclusion_id": id, "target_group_id": inc.TargetGroupID, "source_group_id": inc.SourceGroupID,
			"mode": inc.Mode, "user_ids": ids}, "GROUP_INCLUSION_REMOVED", "GROUP", inc.TargetGroupID)
}

// DeleteGroupInclusion removes the link (and any frozen snapshot members).
func (s *Store) DeleteGroupInclusion(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		return deleteInclusionTx(ctx, tx, id, actor)
	})
}

func jsonUUIDs(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

var _ = json.Marshal

// --- member filter ---------------------------------------------------------

// GetGroupInclusion returns the link's target for authorization checks.
func (s *Store) GetGroupInclusion(ctx context.Context, id uuid.UUID) (model.GroupInclusion, error) {
	var inc model.GroupInclusion
	err := s.pool.QueryRow(ctx, `SELECT id, target_group_id, source_group_id, mode FROM iam.iam_group_inclusion WHERE id=$1`, id).
		Scan(&inc.ID, &inc.TargetGroupID, &inc.SourceGroupID, &inc.Mode)
	return inc, mapError(err)
}
