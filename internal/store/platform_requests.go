package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/model"
)

const platformRequestColumns = `r.id, r.kind, r.code, r.name, r.reason, r.redirect_uris, r.post_logout_uris,
	r.requested_attributes,
	r.applicant_user_id, a.username, a.display_name,
	r.status, r.reviewer_user_id, r.decision_by_user_id, r.review_note,
	r.target_platform_id, COALESCE(tp.name, ''),
	r.platform_id, r.oidc_client_id, r.oidc_client_secret,
	r.created_at, r.decided_at`

const platformRequestFrom = `iam.iam_platform_request r
	JOIN iam.iam_user a ON a.id = r.applicant_user_id
	LEFT JOIN iam.iam_platform tp ON tp.id = r.target_platform_id`

func scanPlatformRequest(row pgx.Row) (model.PlatformRequest, error) {
	var r model.PlatformRequest
	err := row.Scan(&r.ID, &r.Kind, &r.Code, &r.Name, &r.Reason, &r.RedirectURIs, &r.PostLogoutURIs,
		&r.RequestedAttributes,
		&r.ApplicantUserID, &r.ApplicantUsername, &r.ApplicantName,
		&r.Status, &r.ReviewerUserID, &r.DecisionByUserID, &r.ReviewNote,
		&r.TargetPlatformID, &r.TargetPlatformName,
		&r.PlatformID, &r.OIDCClientID, &r.OIDCClientSecret,
		&r.CreatedAt, &r.DecidedAt)
	return r, mapError(err)
}

// CreatePlatformRequest records an application. One pending request per person
// and per platform code: a second submission is a conflict, not a queue entry.
func (s *Store) CreatePlatformRequest(ctx context.Context, in model.CreatePlatformRequestInput, applicantID uuid.UUID, actor string) (model.PlatformRequest, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Code == "" || in.Name == "" {
		return model.PlatformRequest{}, fmt.Errorf("%w: code and name are required", ErrValidation)
	}
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var existing int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM iam.iam_platform WHERE lower(code)=lower($1)`, in.Code).Scan(&existing); err != nil {
			return mapError(err)
		}
		if existing > 0 {
			return fmt.Errorf("%w: a platform with this code already exists", ErrConflict)
		}
		var created model.PlatformRequest
		row := tx.QueryRow(ctx, `WITH ins AS (
				INSERT INTO iam.iam_platform_request
					(code, name, reason, redirect_uris, post_logout_uris, applicant_user_id, requested_attributes)
				VALUES ($1,$2,$3,$4,$5,$6,$7)
				RETURNING *
			) SELECT `+platformRequestColumns+` FROM ins r
			JOIN iam.iam_user a ON a.id=r.applicant_user_id
			LEFT JOIN iam.iam_platform tp ON tp.id=r.target_platform_id`,
			in.Code, in.Name, in.Reason, emptyToNil(in.RedirectURIs), emptyToNil(in.PostLogoutURIs), applicantID,
			attributes.Expand(in.RequestedAttributes))
		var err error
		created, err = scanPlatformRequest(row)
		if err != nil {
			return err
		}
		if err := auditAndOutbox(ctx, tx, actor, "PLATFORM_REQUESTED", "PLATFORM_REQUEST", created.ID,
			map[string]any{"code": created.Code, "name": created.Name, "applicant_user_id": applicantID},
			"PLATFORM_REQUESTED", "PLATFORM_REQUEST", created.ID); err != nil {
			return err
		}
		out = created
		return nil
	})
	return out, err
}

// ListPlatformRequests returns requests newest first. applicant != nil limits
// the list to that person's own applications.
func (s *Store) ListPlatformRequests(ctx context.Context, status, kind string, applicant *uuid.UUID) ([]model.PlatformRequest, error) {
	where := "1=1"
	args := []any{}
	if kind != "" {
		args = append(args, kind)
		where += fmt.Sprintf(" AND r.kind=$%d", len(args))
	}
	if status != "" {
		args = append(args, status)
		where += fmt.Sprintf(" AND r.status=$%d", len(args))
	}
	if applicant != nil {
		args = append(args, *applicant)
		where += fmt.Sprintf(" AND r.applicant_user_id=$%d", len(args))
	}
	rows, err := s.pool.Query(ctx, `SELECT `+platformRequestColumns+`
		FROM `+platformRequestFrom+`
		WHERE `+where+` ORDER BY r.created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.PlatformRequest, 0)
	for rows.Next() {
		r, err := scanPlatformRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

func (s *Store) GetPlatformRequest(ctx context.Context, id uuid.UUID) (model.PlatformRequest, error) {
	return scanPlatformRequest(s.pool.QueryRow(ctx, `SELECT `+platformRequestColumns+`
		FROM `+platformRequestFrom+` WHERE r.id=$1`, id))
}

// ApprovePlatformRequest closes a pending request and records what the approval
// created. The platform itself is created by the caller first (it needs the
// same transaction semantics as a hand-made platform plus the OIDC client).

func emptyToNil(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// CreatePlatformAdminRequest records "let me administer this existing platform".
// The platform's primary owner decides; a global administrator is not involved.
func (s *Store) CreatePlatformAdminRequest(ctx context.Context, platformID uuid.UUID, reason string, applicantID uuid.UUID, actor string) (model.PlatformRequest, error) {
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var code, name string
		if err := tx.QueryRow(ctx, `SELECT code, name FROM iam.iam_platform WHERE id=$1 AND status='active'`, platformID).Scan(&code, &name); err != nil {
			return mapError(err)
		}
		roleID, err := platformSuperAdminRoleID(ctx, tx, platformID)
		if err == nil {
			var already bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_user_role_binding
				WHERE user_id=$1 AND role_id=$2 AND platform_id=$3 AND status='active' AND scope_type='GLOBAL')`,
				applicantID, roleID, platformID).Scan(&already); err != nil {
				return mapError(err)
			}
			if already {
				return fmt.Errorf("%w: you already administer this platform", ErrConflict)
			}
		} else if err != ErrNotFound {
			return err
		}
		row := tx.QueryRow(ctx, `WITH ins AS (
				INSERT INTO iam.iam_platform_request (kind, code, name, reason, applicant_user_id, target_platform_id)
				VALUES ('platform_admin', $1, $2, $3, $4, $5)
				RETURNING *
			) SELECT `+platformRequestColumns+` FROM ins r
			JOIN iam.iam_user a ON a.id=r.applicant_user_id
			LEFT JOIN iam.iam_platform tp ON tp.id=r.target_platform_id`,
			code, name, strings.TrimSpace(reason), applicantID, platformID)
		created, err := scanPlatformRequest(row)
		if err != nil {
			return err
		}
		if err := auditAndOutbox(ctx, tx, actor, "PLATFORM_ADMIN_REQUESTED", "PLATFORM_REQUEST", created.ID,
			map[string]any{"platform_id": platformID, "applicant_user_id": applicantID},
			"PLATFORM_ADMIN_REQUESTED", "PLATFORM_REQUEST", created.ID); err != nil {
			return err
		}
		out = created
		return nil
	})
	return out, err
}

// ListPlatformRequestsForTarget lists admin requests aimed at one platform
// (the primary owner's inbox).
func (s *Store) ListPlatformRequestsForTarget(ctx context.Context, platformID uuid.UUID, status string) ([]model.PlatformRequest, error) {
	if status == "" {
		status = "pending"
	}
	rows, err := s.pool.Query(ctx, `SELECT `+platformRequestColumns+`
		FROM `+platformRequestFrom+`
		WHERE r.kind='platform_admin' AND r.target_platform_id=$1 AND r.status=$2
		ORDER BY r.created_at DESC LIMIT 200`, platformID, status)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.PlatformRequest, 0)
	for rows.Next() {
		r, err := scanPlatformRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

// ListAdminRequestsForPrimaryOwner lists pending "let me administer" requests
// across every platform this person is the primary owner of.
func (s *Store) ListAdminRequestsForPrimaryOwner(ctx context.Context, userID uuid.UUID) ([]model.PlatformRequest, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+platformRequestColumns+`
		FROM `+platformRequestFrom+`
		JOIN iam.iam_platform p ON p.id = r.target_platform_id AND p.primary_owner_id = $1
		WHERE r.kind='platform_admin' AND r.status='pending'
		ORDER BY r.created_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]model.PlatformRequest, 0)
	for rows.Next() {
		r, err := scanPlatformRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

// CreatePlatformAttributesRequest records a proposed attribute change that only
// a global administrator can approve. One pending change per platform.
