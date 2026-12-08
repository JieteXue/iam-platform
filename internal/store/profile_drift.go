package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// ManagedIdentity is one IAM account joined to its primary Keycloak identity.
// It is the input of the profile reconcile job: IAM holds the normalized record
// and Keycloak must mirror it.
type ManagedIdentity struct {
	UserID      uuid.UUID
	Username    string
	DisplayName string
	EmployeeID  string
	Email       string
	Subject     string
}

// ListManagedIdentities returns the active users whose primary identity was
// issued by the given issuer. Only one identity per user is returned (the
// oldest, i.e. the one created when the account was provisioned) so repeated
// sign-ins through a second issuer cannot produce duplicate reconcile work.
func (s *Store) ListManagedIdentities(ctx context.Context, issuer string) ([]ManagedIdentity, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (u.id)
			u.id, u.username, u.display_name,
			COALESCE(u.employee_id,''), COALESCE(u.email,''), i.subject
		FROM iam.iam_user u
		JOIN iam.iam_identity i ON i.user_id = u.id
		WHERE u.status = 'active' AND i.issuer = $1 AND i.provider = 'keycloak'
		ORDER BY u.id, i.created_at, i.subject`, issuer)
	if err != nil {
		return nil, fmt.Errorf("list managed identities: %w", mapError(err))
	}
	defer rows.Close()

	out := make([]ManagedIdentity, 0, 64)
	for rows.Next() {
		var m ManagedIdentity
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.EmployeeID, &m.Email, &m.Subject); err != nil {
			return nil, fmt.Errorf("scan managed identity: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GitHubLogins batches the stored GitHub login names so the reconcile job can
// keep the Keycloak githubLogin attribute in sync without one query per user.
func (s *Store) GitHubLogins(ctx context.Context) (map[uuid.UUID]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id, github_login FROM iam.iam_github_identity`)
	if err != nil {
		return nil, fmt.Errorf("list github logins: %w", mapError(err))
	}
	defer rows.Close()

	out := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var login string
		if err := rows.Scan(&id, &login); err != nil {
			return nil, fmt.Errorf("scan github login: %w", err)
		}
		if login != "" {
			out[id] = login
		}
	}
	return out, rows.Err()
}
