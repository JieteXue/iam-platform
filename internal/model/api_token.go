package model

import (
	"time"

	"github.com/google/uuid"
)

// APIToken is a personal access token. The plain secret exists only in the
// response that created it; the database keeps a hash.
type APIToken struct {
	ID     uuid.UUID `json:"id"`
	UserID uuid.UUID `json:"user_id"`
	Name   string    `json:"name"`
	Prefix string    `json:"prefix"`
	// PlatformIDs limits the token to those platforms (empty = all the person
	// administers). Names are filled in for display.
	PlatformIDs   []uuid.UUID `json:"platform_ids"`
	PlatformNames []string    `json:"platform_names,omitempty"`
	// Scopes is the fine-grained permission set (e.g. "profile:read"); the
	// sentinel "*" means the legacy "same as the owner".
	Scopes []string `json:"scopes"`
	// IntegrationGrants are the platform API actions this token may invoke.
	IntegrationGrants []IntegrationGrant `json:"integration_grants"`
	CreatedAt         time.Time          `json:"created_at"`
	LastUsedAt        *time.Time         `json:"last_used_at,omitempty"`
	ExpiresAt         *time.Time         `json:"expires_at,omitempty"`
	RevokedAt         *time.Time         `json:"revoked_at,omitempty"`
}
