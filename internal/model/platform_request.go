package model

import (
	"time"

	"github.com/google/uuid"
)

// PlatformRequest is a person asking for a new platform. The applicant becomes
// the platform's first owner (super administrator) once a global administrator
// approves it; nothing exists before that decision.
type PlatformRequest struct {
	ID uuid.UUID `json:"id"`
	// Kind is "platform" (create a new platform, decided by a global admin) or
	// "platform_admin" (become an administrator of an existing platform, decided
	// by that platform's primary owner).
	Kind   string `json:"kind"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	// TargetPlatformID/Name identify the platform of a "platform_admin" request.
	TargetPlatformID   *uuid.UUID `json:"target_platform_id,omitempty"`
	TargetPlatformName string     `json:"target_platform_name,omitempty"`
	RedirectURIs       []string   `json:"redirect_uris"`
	PostLogoutURIs     []string   `json:"post_logout_uris"`
	// RequestedAttributes is the field list the applicant (or the platform's
	// primary administrator) asks to receive; nil means legacy/full.
	RequestedAttributes []string `json:"requested_attributes"`

	ApplicantUserID   uuid.UUID `json:"applicant_user_id"`
	ApplicantUsername string    `json:"applicant_username"`
	ApplicantName     string    `json:"applicant_display_name"`

	Status         string     `json:"status"` // pending | approved | rejected
	ReviewerUserID *uuid.UUID `json:"reviewer_user_id,omitempty"`
	// DecisionByUserID is who decided a "platform_admin" request (the platform's
	// primary owner at that moment).
	DecisionByUserID *uuid.UUID `json:"decision_by_user_id,omitempty"`
	ReviewNote       string     `json:"review_note"`

	PlatformID *uuid.UUID `json:"platform_id,omitempty"`
	// OIDCClientID/Secret are filled on approval and exposed to the applicant
	// (they own the platform) and to global administrators.
	OIDCClientID     string `json:"oidc_client_id,omitempty"`
	OIDCClientSecret string `json:"oidc_client_secret,omitempty"`

	CreatedAt time.Time  `json:"created_at"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
}

// CreatePlatformRequestInput is the applicant's submission.
type CreatePlatformRequestInput struct {
	Kind           string   `json:"kind"` // "" = platform
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	PlatformCode   string   `json:"platform_code"`
	Reason         string   `json:"reason"`
	RedirectURIs   []string `json:"redirect_uris"`
	PostLogoutURIs []string `json:"post_logout_uris"`
	// RequestedAttributes is honoured only for a new platform application.
	RequestedAttributes []string `json:"requested_attributes"`
}
