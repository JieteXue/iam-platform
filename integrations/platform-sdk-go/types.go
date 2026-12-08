package iamclient

import "time"

// Resource identifies the business resource involved in an authorization check.
// Leave both fields empty for a platform-level operation.
type Resource struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type CheckRequest struct {
	UserID string `json:"user_id,omitempty"`
	// Issuer/Subject may replace UserID; IAM resolves them to an IAM user.
	Issuer   string         `json:"issuer,omitempty"`
	Subject  string         `json:"subject,omitempty"`
	Platform string         `json:"platform"`
	Resource Resource       `json:"resource"`
	Action   string         `json:"action"`
	Context  map[string]any `json:"context,omitempty"`
}

type PermissionSource struct {
	Type      string `json:"type"`
	BindingID string `json:"binding_id"`
	GroupID   string `json:"group_id,omitempty"`
	GroupName string `json:"group_name,omitempty"`
	RoleCode  string `json:"role_code"`
	RoleName  string `json:"role_name"`
	ScopeType string `json:"scope_type"`
	ScopeID   string `json:"scope_id,omitempty"`
}

type Decision struct {
	Allowed       bool               `json:"allowed"`
	DecisionID    string             `json:"decision_id"`
	UserID        string             `json:"user_id"`
	Platform      string             `json:"platform"`
	ResourceType  string             `json:"resource_type"`
	ResourceID    string             `json:"resource_id"`
	Action        string             `json:"action"`
	Reason        string             `json:"reason"`
	PolicyVersion int                `json:"policy_version"`
	Sources       []PermissionSource `json:"sources,omitempty"`
	// CheckedAt is set locally by the SDK, not by the IAM API.
	CheckedAt time.Time `json:"-"`
}

// Meta describes the IAM deployment (public endpoint, no token required).
type Meta struct {
	Service          string         `json:"service"`
	APIVersion       string         `json:"api_version"`
	ServerVersion    string         `json:"server_version"`
	AuthzEngine      string         `json:"authz_engine"`
	RegistrationMode string         `json:"registration_mode"`
	Capabilities     []string       `json:"capabilities"`
	Limits           map[string]int `json:"limits"`
}

// ResolvedUser is the minimal identity returned by /api/v1/identity/resolve.
type ResolvedUser struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Status      string `json:"status"`
}
