package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GitHubIdentity is the credential-vault row (tokens stay encrypted).
type GitHubIdentity struct {
	UserID           uuid.UUID
	GitHubID         int64
	Login            string
	AccessToken      []byte
	RefreshToken     []byte
	AccessExpiresAt  *time.Time
	RefreshExpiresAt *time.Time
	Scopes           string
	NeedsReconnect   bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
	LastUsedAt       *time.Time
}

// GitHubIdentityInput is what the OAuth callback stores.
type GitHubIdentityInput struct {
	UserID           uuid.UUID
	GitHubID         int64
	Login            string
	AccessToken      []byte
	RefreshToken     []byte
	AccessExpiresAt  *time.Time
	RefreshExpiresAt *time.Time
	Scopes           string
}

// UpsertGitHubIdentity stores (or replaces) the user's GitHub token.
func (s *Store) UpsertGitHubIdentity(ctx context.Context, in GitHubIdentityInput) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO iam.iam_github_identity
		(user_id, github_id, github_login, access_token, refresh_token, access_expires_at, refresh_expires_at, scopes, needs_reconnect, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,false,now())
		ON CONFLICT (user_id) DO UPDATE SET
			github_id=EXCLUDED.github_id, github_login=EXCLUDED.github_login,
			access_token=EXCLUDED.access_token, refresh_token=EXCLUDED.refresh_token,
			access_expires_at=EXCLUDED.access_expires_at, refresh_expires_at=EXCLUDED.refresh_expires_at,
			scopes=EXCLUDED.scopes, needs_reconnect=false, updated_at=now()`,
		in.UserID, in.GitHubID, in.Login, in.AccessToken, in.RefreshToken, in.AccessExpiresAt, in.RefreshExpiresAt, in.Scopes)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return mapError(err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "23505") || strings.Contains(err.Error(), "duplicate key value")
}

// GetGitHubIdentity returns ErrNotFound when the user has no token.
func (s *Store) GetGitHubIdentity(ctx context.Context, userID uuid.UUID) (GitHubIdentity, error) {
	var g GitHubIdentity
	err := s.pool.QueryRow(ctx, `SELECT user_id, github_id, github_login, access_token, refresh_token,
		access_expires_at, refresh_expires_at, scopes, needs_reconnect, created_at, updated_at, last_used_at
		FROM iam.iam_github_identity WHERE user_id=$1`, userID).Scan(
		&g.UserID, &g.GitHubID, &g.Login, &g.AccessToken, &g.RefreshToken,
		&g.AccessExpiresAt, &g.RefreshExpiresAt, &g.Scopes, &g.NeedsReconnect, &g.CreatedAt, &g.UpdatedAt, &g.LastUsedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return g, ErrNotFound
		}
		return g, mapError(err)
	}
	return g, nil
}

// UpdateGitHubTokens refreshes stored tokens after a refresh.
func (s *Store) UpdateGitHubTokens(ctx context.Context, userID uuid.UUID, access []byte, refresh []byte, accessExp, refreshExp *time.Time, scopes string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE iam.iam_github_identity SET
		access_token=$2, refresh_token=$3, access_expires_at=$4, refresh_expires_at=$5,
		scopes=CASE WHEN $6='' THEN scopes ELSE $6 END, needs_reconnect=false, updated_at=now()
		WHERE user_id=$1`, userID, access, refresh, accessExp, refreshExp, scopes)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetGitHubNeedsReconnect flags a token that can no longer be used.
func (s *Store) SetGitHubNeedsReconnect(ctx context.Context, userID uuid.UUID, needs bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE iam.iam_github_identity SET needs_reconnect=$2, updated_at=now() WHERE user_id=$1`, userID, needs)
	return mapError(err)
}

// TouchGitHubLastUsed records usage for display/audit purposes.
func (s *Store) TouchGitHubLastUsed(ctx context.Context, userID uuid.UUID) {
	_, _ = s.pool.Exec(ctx, `UPDATE iam.iam_github_identity SET last_used_at=now() WHERE user_id=$1`, userID)
}

// DeleteGitHubIdentity removes the stored token.
func (s *Store) DeleteGitHubIdentity(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM iam.iam_github_identity WHERE user_id=$1`, userID)
	return mapError(err)
}

// --- OAuth state -----------------------------------------------------------

// CreateGitHubOAuthState records a single-use state for 10 minutes.
func (s *Store) CreateGitHubOAuthState(ctx context.Context, state string, userID uuid.UUID, returnTo string) error {
	// Opportunistic cleanup of old rows keeps the table tiny.
	_, _ = s.pool.Exec(ctx, `DELETE FROM iam.iam_github_oauth_state WHERE created_at < now() - interval '1 hour'`)
	_, err := s.pool.Exec(ctx, `INSERT INTO iam.iam_github_oauth_state(state, user_id, return_to) VALUES ($1,$2,$3)`, state, userID, returnTo)
	return mapError(err)
}

// ConsumeGitHubOAuthState atomically marks a state used and returns its owner.
func (s *Store) ConsumeGitHubOAuthState(ctx context.Context, state string) (uuid.UUID, string, error) {
	var userID uuid.UUID
	var returnTo string
	err := s.pool.QueryRow(ctx, `UPDATE iam.iam_github_oauth_state SET used_at=now()
		WHERE state=$1 AND used_at IS NULL AND created_at > now() - interval '10 minutes'
		RETURNING user_id, return_to`, state).Scan(&userID, &returnTo)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, "", ErrNotFound
		}
		return uuid.Nil, "", mapError(err)
	}
	return userID, returnTo, nil
}

// --- repo allow-list -------------------------------------------------------

type GitHubRepo struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
	// Kind is "allow" (only enforced in strict mode) or "block" (always denies).
	Kind      string    `json:"kind"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) ListGitHubRepos(ctx context.Context) ([]GitHubRepo, error) {
	rows, err := s.pool.Query(ctx, `SELECT owner, name, kind, created_by, created_at FROM iam.iam_github_repo ORDER BY owner, name`)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := []GitHubRepo{}
	for rows.Next() {
		var r GitHubRepo
		if err := rows.Scan(&r.Owner, &r.Name, &r.Kind, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, mapError(err)
		}
		out = append(out, r)
	}
	return out, mapError(rows.Err())
}

func (s *Store) AddGitHubRepo(ctx context.Context, owner, name, kind, actor string) error {
	owner = strings.ToLower(strings.TrimSpace(owner))
	name = strings.ToLower(strings.TrimSpace(name))
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "allow"
	}
	if owner == "" || name == "" || (kind != "allow" && kind != "block") {
		return ErrValidation
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO iam.iam_github_repo(owner, name, kind, created_by) VALUES ($1,$2,$3,$4)
		ON CONFLICT (owner, name) DO UPDATE SET kind=EXCLUDED.kind`, owner, name, kind, actor)
	return mapError(err)
}

func (s *Store) RemoveGitHubRepo(ctx context.Context, owner, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM iam.iam_github_repo WHERE owner=$1 AND name=$2`,
		strings.ToLower(owner), strings.ToLower(name))
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GitHubRepoPolicy returns the configured kind for a repo ("" when absent).
func (s *Store) GitHubRepoPolicy(ctx context.Context, owner, name string) (string, error) {
	var kind string
	err := s.pool.QueryRow(ctx, `SELECT kind FROM iam.iam_github_repo WHERE owner=$1 AND name=$2`,
		strings.ToLower(owner), strings.ToLower(name)).Scan(&kind)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", mapError(err)
	}
	return kind, nil
}

// GitHubRepoAllowed reports whether the repo is in the allow-list.
func (s *Store) GitHubRepoAllowed(ctx context.Context, owner, name string) (bool, error) {
	kind, err := s.GitHubRepoPolicy(ctx, owner, name)
	return kind == "allow", err
}

// ReserveGitHubStar consumes one daily star from the user's budget.
// It returns (used, true) when the call may proceed, or (cap, false) when the
// budget for today is exhausted. cap <= 0 disables the limit.
func (s *Store) ReserveGitHubStar(ctx context.Context, userID uuid.UUID, cap int) (int, bool, error) {
	if cap <= 0 {
		return 0, true, nil
	}
	var used int
	err := s.pool.QueryRow(ctx, `INSERT INTO iam.iam_github_star_quota(user_id, day, count)
		VALUES ($1, current_date, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET count = iam.iam_github_star_quota.count + 1
		WHERE iam.iam_github_star_quota.count < $2
		RETURNING count`, userID, cap).Scan(&used)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Budget exhausted: report what is already spent today.
			_ = s.pool.QueryRow(ctx, `SELECT count FROM iam.iam_github_star_quota
				WHERE user_id=$1 AND day=current_date`, userID).Scan(&used)
			if used == 0 {
				used = cap
			}
			return used, false, nil
		}
		return 0, false, mapError(err)
	}
	// Opportunistic cleanup: keep two days of counters.
	_, _ = s.pool.Exec(ctx, `DELETE FROM iam.iam_github_star_quota WHERE day < current_date - 2`)
	return used, true, nil
}

// GitHubStarUsage returns how many stars the user already used today.
func (s *Store) GitHubStarUsage(ctx context.Context, userID uuid.UUID) (int, error) {
	var used int
	err := s.pool.QueryRow(ctx, `SELECT COALESCE((SELECT count FROM iam.iam_github_star_quota
		WHERE user_id=$1 AND day=current_date), 0)`, userID).Scan(&used)
	return used, mapError(err)
}

// RecordGitHubAudit writes an audit entry outside a domain transaction.
func (s *Store) RecordGitHubAudit(ctx context.Context, actor, action string, userID uuid.UUID, detail map[string]any) {
	_ = s.withTx(ctx, func(tx pgx.Tx) error {
		detailCopy := detail
		if detailCopy == nil {
			detailCopy = map[string]any{}
		}
		return writeAudit(ctx, tx, actor, action, "USER", userID, detailCopy)
	})
}

// --- smart-group filter templates -----------------------------------------

type FilterTemplate struct {
	ID           uuid.UUID       `json:"id"`
	Name         string          `json:"name"`
	MemberFilter json.RawMessage `json:"member_filter"`
	PlatformID   *uuid.UUID      `json:"platform_id,omitempty"`
	CreatedBy    string          `json:"created_by"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// ListFilterTemplates returns global templates plus, when platformID is set,
// that platform's own templates.
func (s *Store) ListFilterTemplates(ctx context.Context, platformID *uuid.UUID) ([]FilterTemplate, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, member_filter, platform_id, created_by, created_at, updated_at
		FROM iam.iam_group_filter_template
		WHERE platform_id IS NULL OR ($1::uuid IS NOT NULL AND platform_id = $1)
		ORDER BY platform_id NULLS FIRST, name`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := []FilterTemplate{}
	for rows.Next() {
		var t FilterTemplate
		var raw []byte
		if err := rows.Scan(&t.ID, &t.Name, &raw, &t.PlatformID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, mapError(err)
		}
		t.MemberFilter = append(json.RawMessage(nil), raw...)
		out = append(out, t)
	}
	return out, mapError(rows.Err())
}

// CreateFilterTemplate upserts a template in the global (nil) or platform scope.
func (s *Store) CreateFilterTemplate(ctx context.Context, name string, filter json.RawMessage, actor string, platformID *uuid.UUID) (FilterTemplate, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return FilterTemplate{}, ErrValidation
	}
	var t FilterTemplate
	var raw []byte
	var err error
	if platformID == nil {
		err = s.pool.QueryRow(ctx, `INSERT INTO iam.iam_group_filter_template(name, member_filter, created_by, platform_id)
			VALUES ($1,$2,$3,NULL)
			ON CONFLICT (name) WHERE platform_id IS NULL DO UPDATE SET member_filter=EXCLUDED.member_filter, updated_at=now()
			RETURNING id, name, member_filter, platform_id, created_by, created_at, updated_at`,
			name, []byte(filter), actor).Scan(&t.ID, &t.Name, &raw, &t.PlatformID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt)
	} else {
		err = s.pool.QueryRow(ctx, `INSERT INTO iam.iam_group_filter_template(name, member_filter, created_by, platform_id)
			VALUES ($1,$2,$3,$4)
			ON CONFLICT (platform_id, name) WHERE platform_id IS NOT NULL DO UPDATE SET member_filter=EXCLUDED.member_filter, updated_at=now()
			RETURNING id, name, member_filter, platform_id, created_by, created_at, updated_at`,
			name, []byte(filter), actor, *platformID).Scan(&t.ID, &t.Name, &raw, &t.PlatformID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt)
	}
	if err != nil {
		return t, mapError(err)
	}
	t.MemberFilter = append(json.RawMessage(nil), raw...)
	return t, nil
}

// RenameFilterTemplate changes a template's name within its scope.
func (s *Store) RenameFilterTemplate(ctx context.Context, id uuid.UUID, name string, platformID *uuid.UUID) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrValidation
	}
	var tag interface{ RowsAffected() int64 }
	var err error
	if platformID == nil {
		tag, err = s.pool.Exec(ctx, `UPDATE iam.iam_group_filter_template SET name=$2, updated_at=now() WHERE id=$1`, id, name)
	} else {
		tag, err = s.pool.Exec(ctx, `UPDATE iam.iam_group_filter_template SET name=$2, updated_at=now() WHERE id=$1 AND platform_id=$3`, id, name, *platformID)
	}
	if err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteFilterTemplate removes a template. platformID nil deletes by id only
// (global administrator); otherwise the template must belong to that platform.
func (s *Store) DeleteFilterTemplate(ctx context.Context, id uuid.UUID, platformID *uuid.UUID) error {
	var tag interface{ RowsAffected() int64 }
	var err error
	if platformID == nil {
		tag, err = s.pool.Exec(ctx, `DELETE FROM iam.iam_group_filter_template WHERE id=$1`, id)
	} else {
		tag, err = s.pool.Exec(ctx, `DELETE FROM iam.iam_group_filter_template WHERE id=$1 AND platform_id=$2`, id, *platformID)
	}
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
