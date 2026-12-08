package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Store) ApprovePlatformRequest(ctx context.Context, id uuid.UUID, reviewerID *uuid.UUID, platformID uuid.UUID, clientID, clientSecret, actor string) (model.PlatformRequest, error) {
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_platform_request
			SET status='approved', reviewer_user_id=$2, decision_by_user_id=$2, platform_id=$3,
			    oidc_client_id=$4, oidc_client_secret=$5, decided_at=now()
			WHERE id=$1 AND status='pending'`, id, reviewerID, platformID, clientID, clientSecret)
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: request is not pending", ErrConflict)
		}
		var err2 error
		out, err2 = scanPlatformRequest(tx.QueryRow(ctx, `SELECT `+platformRequestColumns+`
			FROM `+platformRequestFrom+` WHERE r.id=$1`, id))
		if err2 != nil {
			return err2
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_REQUEST_APPROVED", "PLATFORM_REQUEST", id,
			map[string]any{"platform_id": platformID, "oidc_client_id": clientID},
			"PLATFORM_REQUEST_APPROVED", "PLATFORM_REQUEST", id)
	})
	return out, err
}

func (s *Store) RejectPlatformRequest(ctx context.Context, id uuid.UUID, reviewerID *uuid.UUID, note, actor string) (model.PlatformRequest, error) {
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_platform_request
			SET status='rejected', reviewer_user_id=$2, decision_by_user_id=$2, review_note=$3, decided_at=now()
			WHERE id=$1 AND status='pending'`, id, reviewerID, strings.TrimSpace(note))
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: request is not pending", ErrConflict)
		}
		var err2 error
		out, err2 = scanPlatformRequest(tx.QueryRow(ctx, `SELECT `+platformRequestColumns+`
			FROM `+platformRequestFrom+` WHERE r.id=$1`, id))
		if err2 != nil {
			return err2
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_REQUEST_REJECTED", "PLATFORM_REQUEST", id,
			map[string]any{"note": strings.TrimSpace(note)}, "PLATFORM_REQUEST_REJECTED", "PLATFORM_REQUEST", id)
	})
	return out, err
}

func (s *Store) CreatePlatformAttributesRequest(ctx context.Context, platformID uuid.UUID, proposed []string, applicantID uuid.UUID, reason, actor string) (model.PlatformRequest, error) {
	if applicantID == uuid.Nil {
		return model.PlatformRequest{}, fmt.Errorf("%w: an applicant is required", ErrValidation)
	}
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var code, name string
		if err := tx.QueryRow(ctx, `SELECT code, name FROM iam.iam_platform WHERE id=$1 AND status='active'`, platformID).Scan(&code, &name); err != nil {
			return mapError(err)
		}
		row := tx.QueryRow(ctx, `WITH ins AS (
				INSERT INTO iam.iam_platform_request
					(kind, code, name, reason, applicant_user_id, target_platform_id, requested_attributes)
				VALUES ('platform_attributes',$1,$2,$3,$4,$5,$6)
				RETURNING *
			) SELECT `+platformRequestColumns+` FROM ins r
			JOIN iam.iam_user a ON a.id=r.applicant_user_id
			LEFT JOIN iam.iam_platform tp ON tp.id=r.target_platform_id`,
			code, name, strings.TrimSpace(reason), applicantID, platformID, attributes.Expand(proposed))
		var err error
		out, err = scanPlatformRequest(row)
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_ATTRIBUTES_REQUESTED", "PLATFORM_REQUEST", out.ID,
			map[string]any{"platform_id": platformID, "requested_attributes": out.RequestedAttributes},
			"PLATFORM_ATTRIBUTES_REQUESTED", "PLATFORM_REQUEST", out.ID)
	})
	return out, err
}

// ApprovePlatformAttributesRequest applies the (possibly edited) attribute list
// and closes the request.
func (s *Store) ApprovePlatformAttributesRequest(ctx context.Context, id uuid.UUID, reviewerID *uuid.UUID, final []string, note, actor string) (model.PlatformRequest, error) {
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var platformID *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT target_platform_id FROM iam.iam_platform_request
			WHERE id=$1 AND status='pending' AND kind='platform_attributes' FOR UPDATE`, id).Scan(&platformID); err != nil {
			return mapError(err)
		}
		if platformID == nil {
			return fmt.Errorf("%w: request has no target platform", ErrValidation)
		}
		applied := attributes.Expand(final)
		var before []string
		if err := tx.QueryRow(ctx, `SELECT requested_attributes FROM iam.iam_platform WHERE id=$1 FOR UPDATE`,
			*platformID).Scan(&before); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_platform SET requested_attributes=$2 WHERE id=$1`,
			*platformID, applied); err != nil {
			return mapError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_platform_request
			SET status='approved', reviewer_user_id=$2, decision_by_user_id=$2, review_note=$3,
			    requested_attributes=$4, decided_at=now()
			WHERE id=$1`, id, reviewerID, strings.TrimSpace(note), applied); err != nil {
			return mapError(err)
		}
		var err error
		out, err = scanPlatformRequest(tx.QueryRow(ctx, `SELECT `+platformRequestColumns+`
			FROM `+platformRequestFrom+` WHERE r.id=$1`, id))
		if err != nil {
			return err
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_ATTRIBUTES_APPROVED", "PLATFORM_REQUEST", id,
			map[string]any{"platform_id": *platformID, "from": before, "to": applied, "note": strings.TrimSpace(note)},
			"PLATFORM_ATTRIBUTES_APPROVED", "PLATFORM_REQUEST", id)
	})
	return out, err
}

// PendingAttributesRequest returns the proposed attribute list of the open
// change request for a platform, if any.
func (s *Store) PendingAttributesRequest(ctx context.Context, platformID uuid.UUID) ([]string, uuid.UUID, error) {
	var id uuid.UUID
	var attrs []string
	err := s.pool.QueryRow(ctx, `SELECT id, requested_attributes FROM iam.iam_platform_request
		WHERE target_platform_id=$1 AND kind='platform_attributes' AND status='pending'
		ORDER BY created_at DESC LIMIT 1`, platformID).Scan(&id, &attrs)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, uuid.Nil, ErrNotFound
		}
		return nil, uuid.Nil, mapError(err)
	}
	return attrs, id, nil
}

// UpdatePlatformAttributesRequest replaces the proposed list of an open change
// request (the owner edited again before a decision).
func (s *Store) UpdatePlatformAttributesRequest(ctx context.Context, id uuid.UUID, proposed []string, reason, actor string) (model.PlatformRequest, error) {
	if len(proposed) == 0 {
		proposed = []string{}
	}
	var out model.PlatformRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.iam_platform_request SET requested_attributes=$2, reason=$3
			WHERE id=$1 AND status='pending' AND kind='platform_attributes'`,
			id, attributes.Expand(proposed), strings.TrimSpace(reason))
		if err != nil {
			return mapError(err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: request is not pending", ErrConflict)
		}
		var err2 error
		out, err2 = scanPlatformRequest(tx.QueryRow(ctx, `SELECT `+platformRequestColumns+`
			FROM `+platformRequestFrom+` WHERE r.id=$1`, id))
		if err2 != nil {
			return err2
		}
		return auditAndOutbox(ctx, tx, actor, "PLATFORM_ATTRIBUTES_REQUEST_UPDATED", "PLATFORM_REQUEST", id,
			map[string]any{"requested_attributes": out.RequestedAttributes},
			"PLATFORM_ATTRIBUTES_REQUEST_UPDATED", "PLATFORM_REQUEST", id)
	})
	return out, err
}
