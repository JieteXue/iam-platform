package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Tuple is an OpenFGA tuple key (user, relation, object).
type Tuple struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

// RoleObjectKey builds the OpenFGA object id for a role binding.
// Global bindings use "<platform>_<role>"; scoped bindings include the scope.
func RoleObjectKey(platformCode, roleCode, scopeType string, scopeID *uuid.UUID) string {
	base := platformCode + "_" + roleCode
	if scopeType == "" || scopeType == "GLOBAL" {
		return base
	}
	scope := "global"
	if scopeID != nil {
		scope = scopeID.String()
	}
	// The role code is part of the key: without it two different roles scoped to
	// the same resource would collapse into one OpenFGA object.
	return fmt.Sprintf("%s_%s_%s_%s", platformCode, strings.ToLower(scopeType), scope, roleCode)
}

// ExportTuples projects the current IAM relations into OpenFGA tuples.
// IAM PostgreSQL remains the source of truth; this is a rebuild of the projection.
func (s *Store) ExportTuples(ctx context.Context) ([]Tuple, error) {
	out := make([]Tuple, 0, 256)

	// Materialise *effective* membership: direct rows, frozen inclusion
	// snapshots, live inclusions (recursively) and dynamic filter groups. The SQL
	// authorizer uses the same rules, so the projection must agree or openfga
	// mode would deny legitimate members.
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE eff(group_id, user_id) AS (
			SELECT gm.group_id, gm.user_id
			FROM iam.iam_group_member gm
			JOIN iam.iam_group g ON g.id=gm.group_id AND g.status='active'
			JOIN iam.iam_user u ON u.id=gm.user_id AND u.status='active'
			WHERE gm.status='active' AND (gm.expires_at IS NULL OR gm.expires_at > now())
			UNION
			SELECT i.target_group_id, im.user_id
			FROM iam.iam_group_inclusion i
			JOIN iam.iam_group_inclusion_member im ON im.inclusion_id=i.id
			JOIN iam.iam_group tg ON tg.id=i.target_group_id AND tg.status='active'
			JOIN iam.iam_user u ON u.id=im.user_id AND u.status='active'
			WHERE i.mode='FROZEN'
			UNION
			SELECT g.id, u.id
			FROM iam.iam_group g
			JOIN iam.iam_user u ON u.status='active'
			WHERE g.status='active' AND g.member_filter IS NOT NULL
			  AND iam.user_matches_group_filter(u.id, g.member_filter)
			UNION
			SELECT i.target_group_id, e.user_id
			FROM iam.iam_group_inclusion i
			JOIN iam.iam_group tg ON tg.id=i.target_group_id AND tg.status='active'
			JOIN iam.iam_group sg ON sg.id=i.source_group_id AND sg.status='active'
			JOIN eff e ON e.group_id=i.source_group_id
			WHERE i.mode='LIVE'
		)
		SELECT DISTINCT group_id, user_id FROM eff`)
	if err != nil {
		return nil, mapError(err)
	}
	for rows.Next() {
		var groupID, userID uuid.UUID
		if err := rows.Scan(&groupID, &userID); err != nil {
			rows.Close()
			return nil, mapError(err)
		}
		out = append(out, Tuple{
			User:     "user:" + userID.String(),
			Relation: "member",
			Object:   "group:" + groupID.String(),
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}

	rows, err = s.pool.Query(ctx, `
		SELECT g.id, g.parent_group_id
		FROM iam.iam_group g
		JOIN iam.iam_group pg ON pg.id=g.parent_group_id AND pg.status='active'
		WHERE g.parent_group_id IS NOT NULL AND g.status='active'`)
	if err != nil {
		return nil, mapError(err)
	}
	for rows.Next() {
		var childID, parentID uuid.UUID
		if err := rows.Scan(&childID, &parentID); err != nil {
			rows.Close()
			return nil, mapError(err)
		}
		out = append(out, Tuple{
			User:     "group:" + childID.String() + "#member",
			Relation: "member",
			Object:   "group:" + parentID.String(),
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}

	rows, err = s.pool.Query(ctx, `
		SELECT p.code, r.code, b.scope_type, b.scope_id, b.user_id, NULL::uuid
		FROM iam.iam_user_role_binding b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		JOIN iam.iam_platform p ON p.id=b.platform_id AND p.status='active'
		JOIN iam.iam_user u ON u.id=b.user_id AND u.status='active'
		WHERE b.status='active' AND b.valid_from <= now() AND (b.valid_until IS NULL OR b.valid_until > now())
		UNION ALL
		SELECT p.code, r.code, b.scope_type, b.scope_id, NULL::uuid, b.group_id
		FROM iam.iam_group_role_binding b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		JOIN iam.iam_platform p ON p.id=b.platform_id AND p.status='active'
		JOIN iam.iam_group g ON g.id=b.group_id AND g.status='active'
		WHERE b.status='active' AND b.valid_from <= now() AND (b.valid_until IS NULL OR b.valid_until > now())`)
	if err != nil {
		return nil, mapError(err)
	}
	rolePlatforms := map[string]bool{}
	for rows.Next() {
		var platformCode, roleCode, scopeType string
		var scopeID, userID, groupID *uuid.UUID
		if err := rows.Scan(&platformCode, &roleCode, &scopeType, &scopeID, &userID, &groupID); err != nil {
			rows.Close()
			return nil, mapError(err)
		}
		key := RoleObjectKey(platformCode, roleCode, scopeType, scopeID)
		if !rolePlatforms[key] {
			rolePlatforms[key] = true
			out = append(out, Tuple{
				User:     "platform:" + platformCode,
				Relation: "platform",
				Object:   "role:" + key,
			})
		}
		subject := ""
		if userID != nil {
			subject = "user:" + userID.String()
		} else if groupID != nil {
			subject = "group:" + groupID.String() + "#member"
		}
		if subject != "" {
			out = append(out, Tuple{
				User:     subject,
				Relation: "assignee",
				Object:   "role:" + key,
			})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}
	return out, nil
}
