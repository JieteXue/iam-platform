package model

import (
	"time"

	"github.com/google/uuid"
)

type Role struct {
	ID           uuid.UUID `json:"id"`
	PlatformID   uuid.UUID `json:"platform_id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Status       string    `json:"status"`
	IsSuperAdmin bool      `json:"is_super_admin"`
	// PermissionCount is how many permissions the role grants (filled on list).
	PermissionCount int `json:"permission_count"`
	// BindingCount is how many people and groups hold the role.
	BindingCount int       `json:"binding_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Permission struct {
	ID           uuid.UUID `json:"id"`
	PlatformID   uuid.UUID `json:"platform_id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	ResourceType string    `json:"resource_type"`
	Action       string    `json:"action"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type Resource struct {
	ID           uuid.UUID  `json:"id"`
	PlatformID   uuid.UUID  `json:"platform_id"`
	ResourceType string     `json:"resource_type"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	ParentID     *uuid.UUID `json:"parent_id,omitempty"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
}

type GroupRoleBinding struct {
	ID           uuid.UUID  `json:"id"`
	GroupID      uuid.UUID  `json:"group_id"`
	GroupCode    string     `json:"group_code"`
	GroupName    string     `json:"group_name"`
	PlatformID   uuid.UUID  `json:"platform_id"`
	PlatformCode string     `json:"platform_code"`
	RoleID       uuid.UUID  `json:"role_id"`
	RoleCode     string     `json:"role_code"`
	RoleName     string     `json:"role_name"`
	ScopeType    string     `json:"scope_type"`
	ScopeID      *uuid.UUID `json:"scope_id,omitempty"`
	Status       string     `json:"status"`
	ValidFrom    time.Time  `json:"valid_from"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
}

type UserRoleBinding struct {
	ID           uuid.UUID  `json:"id"`
	UserID       uuid.UUID  `json:"user_id"`
	Username     string     `json:"username"`
	DisplayName  string     `json:"display_name"`
	PlatformID   uuid.UUID  `json:"platform_id"`
	PlatformCode string     `json:"platform_code"`
	RoleID       uuid.UUID  `json:"role_id"`
	RoleCode     string     `json:"role_code"`
	RoleName     string     `json:"role_name"`
	ScopeType    string     `json:"scope_type"`
	ScopeID      *uuid.UUID `json:"scope_id,omitempty"`
	Status       string     `json:"status"`
	ValidFrom    time.Time  `json:"valid_from"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
}

type EffectiveRole struct {
	BindingID    uuid.UUID  `json:"binding_id"`
	SourceType   string     `json:"source_type"`
	GroupID      *uuid.UUID `json:"group_id,omitempty"`
	GroupName    string     `json:"group_name,omitempty"`
	PlatformID   uuid.UUID  `json:"platform_id"`
	PlatformCode string     `json:"platform_code"`
	RoleID       uuid.UUID  `json:"role_id"`
	RoleCode     string     `json:"role_code"`
	RoleName     string     `json:"role_name"`
	ScopeType    string     `json:"scope_type"`
	ScopeID      *uuid.UUID `json:"scope_id,omitempty"`
	ValidFrom    time.Time  `json:"valid_from"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
}

type PermissionSource struct {
	Type      string     `json:"type"`
	BindingID uuid.UUID  `json:"binding_id"`
	GroupID   *uuid.UUID `json:"group_id,omitempty"`
	GroupName string     `json:"group_name,omitempty"`
	RoleCode  string     `json:"role_code"`
	RoleName  string     `json:"role_name"`
	ScopeType string     `json:"scope_type"`
	ScopeID   *uuid.UUID `json:"scope_id,omitempty"`
}

type EffectivePermission struct {
	Code         string             `json:"code"`
	Name         string             `json:"name"`
	ResourceType string             `json:"resource_type"`
	Action       string             `json:"action"`
	Sources      []PermissionSource `json:"sources"`
}

type Scope struct {
	Type string     `json:"type"`
	ID   *uuid.UUID `json:"id"`
}

type CreateGroupBindingInput struct {
	GroupID    uuid.UUID  `json:"group_id"`
	PlatformID uuid.UUID  `json:"platform_id"`
	RoleID     uuid.UUID  `json:"role_id"`
	Scope      Scope      `json:"scope"`
	ValidFrom  *time.Time `json:"valid_from"`
	ValidUntil *time.Time `json:"valid_until"`
}

type CreateUserBindingInput struct {
	UserID     uuid.UUID  `json:"user_id"`
	PlatformID uuid.UUID  `json:"platform_id"`
	RoleID     uuid.UUID  `json:"role_id"`
	Scope      Scope      `json:"scope"`
	ValidFrom  *time.Time `json:"valid_from"`
	ValidUntil *time.Time `json:"valid_until"`
}

type CreateRoleInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type CreatePermissionInput struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	ResourceType string `json:"resource_type"`
	Action       string `json:"action"`
}

type CreateResourceInput struct {
	ResourceType string     `json:"resource_type"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	ParentID     *uuid.UUID `json:"parent_id"`
}

// UpdateRoleInput renames a role. The code is immutable: permission checks
// and integrations refer to it.
type UpdateRoleInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UpdatePermissionInput renames a permission. The code/resource/action triple
// is the contract platforms check, so it is immutable here.
type UpdatePermissionInput struct {
	Name string `json:"name"`
}
