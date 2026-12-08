// Package model contains the domain types shared by the store and HTTP layers.
package model

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID            uuid.UUID  `json:"id"`
	Username      string     `json:"username"`
	DisplayName   string     `json:"display_name"`
	Email         string     `json:"email"`
	EmployeeID    string     `json:"employee_id,omitempty"`
	Status        string     `json:"status"`
	EmailVerified bool       `json:"email_verified"`
	ProvisionedBy string     `json:"provisioned_by"`
	LastLoginAt   *time.Time `json:"last_login_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Identity struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Issuer    string    `json:"issuer"`
	Subject   string    `json:"subject"`
	Provider  string    `json:"provider"`
	CreatedAt time.Time `json:"created_at"`
}

type Platform struct {
	ID               uuid.UUID  `json:"id"`
	Code             string     `json:"code"`
	Name             string     `json:"name"`
	Status           string     `json:"status"`
	SuperAdminRoleID *uuid.UUID `json:"super_admin_role_id,omitempty"`
	// PrimaryOwnerID is the 平台主管理员: the one person who appoints, removes
	// and hands over platform administrators.
	PrimaryOwnerID *uuid.UUID `json:"primary_owner_id,omitempty"`
	// RequestedAttributes lists the user attributes this platform may receive.
	// nil means legacy: the full profile (clients keep their current scopes).
	RequestedAttributes []string  `json:"requested_attributes"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type PlatformOwner struct {
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Since       time.Time `json:"since"`
	// Primary marks the 平台主管理员 (exactly one per platform).
	Primary bool `json:"primary"`
}

type UserPlatformRole struct {
	PlatformID   uuid.UUID `json:"platform_id"`
	PlatformCode string    `json:"platform_code"`
	PlatformName string    `json:"platform_name"`
	RoleID       uuid.UUID `json:"role_id"`
	RoleCode     string    `json:"role_code"`
	RoleName     string    `json:"role_name"`
	IsSuperAdmin bool      `json:"is_super_admin"`
	ScopeType    string    `json:"scope_type"`
	SourceType   string    `json:"source_type"`
}

type AuditLog struct {
	ID          int64          `json:"id"`
	Actor       string         `json:"actor"`
	Action      string         `json:"action"`
	SubjectType string         `json:"subject_type"`
	SubjectID   *uuid.UUID     `json:"subject_id,omitempty"`
	Detail      map[string]any `json:"detail"`
	CreatedAt   time.Time      `json:"created_at"`
}

type OutboxEvent struct {
	ID            int64          `json:"id"`
	EventID       uuid.UUID      `json:"event_id"`
	EventType     string         `json:"event_type"`
	AggregateType string         `json:"aggregate_type"`
	AggregateID   uuid.UUID      `json:"aggregate_id"`
	Payload       map[string]any `json:"payload"`
	Status        string         `json:"status"`
	Attempts      int            `json:"attempts"`
	LastError     string         `json:"last_error,omitempty"`
	OccurredAt    time.Time      `json:"occurred_at"`
	ProcessedAt   *time.Time     `json:"processed_at,omitempty"`
}

type Webhook struct {
	ID          uuid.UUID  `json:"id"`
	PlatformID  *uuid.UUID `json:"platform_id,omitempty"`
	URL         string     `json:"url"`
	Description string     `json:"description"`
	Events      []string   `json:"events"`
	Enabled     bool       `json:"enabled"`
	MaxRetries  int        `json:"max_retries"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	SecretSet   bool       `json:"secret_set"`
}

type WebhookDelivery struct {
	ID             int64      `json:"id"`
	WebhookID      uuid.UUID  `json:"webhook_id"`
	EventID        int64      `json:"event_id"`
	EventType      string     `json:"event_type"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  time.Time  `json:"next_attempt_at"`
	LastError      string     `json:"last_error"`
	ResponseStatus *int       `json:"response_status,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	DeliveredAt    *time.Time `json:"delivered_at,omitempty"`
}

type CreateWebhookInput struct {
	PlatformID  *uuid.UUID `json:"platform_id"`
	URL         string     `json:"url"`
	Description string     `json:"description"`
	Events      []string   `json:"events"`
	MaxRetries  int        `json:"max_retries"`
	Secret      string     `json:"secret"`
}

type UpdateWebhookInput struct {
	URL         *string   `json:"url"`
	Description *string   `json:"description"`
	Events      *[]string `json:"events"`
	Enabled     *bool     `json:"enabled"`
	MaxRetries  *int      `json:"max_retries"`
}
