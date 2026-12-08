package model

import (
	"time"

	"github.com/google/uuid"
)

type CheckResource struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type CheckRequest struct {
	UserID uuid.UUID `json:"user_id"`
	// Optional: resolve the IAM user from the OIDC identity instead of user_id.
	Issuer   string         `json:"issuer,omitempty"`
	Subject  string         `json:"subject,omitempty"`
	Platform string         `json:"platform"`
	Resource CheckResource  `json:"resource"`
	Action   string         `json:"action"`
	Context  map[string]any `json:"context,omitempty"`
}

type CheckBatchRequest struct {
	Checks []CheckRequest `json:"checks"`
}

type Decision struct {
	Allowed       bool               `json:"allowed"`
	DecisionID    uuid.UUID          `json:"decision_id"`
	UserID        uuid.UUID          `json:"user_id"`
	Platform      string             `json:"platform"`
	ResourceType  string             `json:"resource_type"`
	ResourceID    string             `json:"resource_id"`
	Action        string             `json:"action"`
	Reason        string             `json:"reason"`
	PolicyVersion int                `json:"policy_version"`
	Sources       []PermissionSource `json:"sources,omitempty"`
}

type CreateUserInput struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	EmployeeID  string `json:"employee_id,omitempty"`
	// Optional identity pre-binding, e.g. imported from Keycloak.
	Issuer        string `json:"issuer,omitempty"`
	Subject       string `json:"subject,omitempty"`
	EmailVerified bool   `json:"email_verified,omitempty"`
}

type UpdateUserInput struct {
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
}

type CreatePlatformInput struct {
	Code                string      `json:"code"`
	Name                string      `json:"name"`
	OwnerUserIDs        []uuid.UUID `json:"owner_user_ids"`
	RequestedAttributes *[]string   `json:"requested_attributes,omitempty"`
}

type Invitation struct {
	ID             uuid.UUID   `json:"id"`
	Email          string      `json:"email"`
	PlatformID     uuid.UUID   `json:"platform_id"`
	GroupIDs       []uuid.UUID `json:"group_ids"`
	RoleIDs        []uuid.UUID `json:"role_ids"`
	Status         string      `json:"status"`
	ExpiresAt      time.Time   `json:"expires_at"`
	CreatedBy      string      `json:"created_by"`
	CreatedAt      time.Time   `json:"created_at"`
	AcceptedUserID *uuid.UUID  `json:"accepted_user_id,omitempty"`
	AcceptedAt     *time.Time  `json:"accepted_at,omitempty"`
}

type CreateInvitationInput struct {
	Email      string        `json:"email"`
	PlatformID uuid.UUID     `json:"platform_id"`
	GroupIDs   []uuid.UUID   `json:"group_ids"`
	RoleIDs    []uuid.UUID   `json:"role_ids"`
	ExpiresIn  time.Duration `json:"-"`
}
