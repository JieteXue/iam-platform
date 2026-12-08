package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Group struct {
	ID              uuid.UUID       `json:"id"`
	Code            string          `json:"code"`
	Name            string          `json:"name"`
	GroupType       string          `json:"group_type"`
	PlatformID      *uuid.UUID      `json:"platform_id,omitempty"`
	PlatformName    string          `json:"platform_name,omitempty"`
	ParentGroupID   *uuid.UUID      `json:"parent_group_id,omitempty"`
	ParentGroupName string          `json:"parent_group_name,omitempty"`
	Description     string          `json:"description"`
	Status          string          `json:"status"`
	IsPublic        bool            `json:"is_public"`
	MemberFilter    json.RawMessage `json:"member_filter,omitempty"`
	MemberCount     int             `json:"member_count"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// MemberSource explains where an inherited member came from.

type MemberSource struct {
	InclusionID uuid.UUID `json:"inclusion_id"`
	GroupID     uuid.UUID `json:"group_id"`
	Name        string    `json:"name"`
	Mode        string    `json:"mode"`
}

type GroupMember struct {
	UserID      uuid.UUID      `json:"user_id"`
	Username    string         `json:"username"`
	DisplayName string         `json:"display_name"`
	Email       string         `json:"email"`
	JoinedAt    time.Time      `json:"joined_at"`
	ExpiresAt   *time.Time     `json:"expires_at,omitempty"`
	Status      string         `json:"status"`
	Direct      bool           `json:"direct"`
	Sources     []MemberSource `json:"sources,omitempty"`
}

type GroupInclusion struct {
	ID              uuid.UUID `json:"id"`
	TargetGroupID   uuid.UUID `json:"target_group_id"`
	SourceGroupID   uuid.UUID `json:"source_group_id"`
	SourceGroupName string    `json:"source_group_name"`
	SourceGroupCode string    `json:"source_group_code"`
	SourceGroupType string    `json:"source_group_type"`
	SourcePlatform  string    `json:"source_platform,omitempty"`
	Mode            string    `json:"mode"`
	MemberCount     int       `json:"member_count"`
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type GroupInclusionInput struct {
	SourceGroupID uuid.UUID `json:"source_group_id"`
	Mode          string    `json:"mode"`
}

// MemberFilter is the advanced "select a class of people" filter. Every field
// is optional and conditions are combined with AND.

type MemberFilter struct {
	Q                string     `json:"q"`
	EmployeeIDPrefix string     `json:"employee_id_prefix"`
	EmployeeIDFrom   string     `json:"employee_id_from"`
	EmployeeIDTo     string     `json:"employee_id_to"`
	SourceGroupID    *uuid.UUID `json:"source_group_id"`
	PlatformID       *uuid.UUID `json:"platform_id"`
}

type CreateGroupInput struct {
	Code          string                `json:"code"`
	Name          string                `json:"name"`
	GroupType     string                `json:"group_type"`
	PlatformID    *uuid.UUID            `json:"platform_id"`
	ParentGroupID *uuid.UUID            `json:"parent_group_id"`
	Description   string                `json:"description"`
	IsPublic      bool                  `json:"is_public"`
	Inclusions    []GroupInclusionInput `json:"inclusions,omitempty"`
	MemberFilter  json.RawMessage       `json:"member_filter,omitempty"`
}

type UpdateGroupInput struct {
	Name              *string         `json:"name"`
	Description       *string         `json:"description"`
	IsPublic          *bool           `json:"is_public"`
	MemberFilter      json.RawMessage `json:"member_filter,omitempty"`
	ClearMemberFilter bool            `json:"clear_member_filter,omitempty"`
}

type ImportGroupInput struct {
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	GroupType    string     `json:"group_type"`
	PlatformID   *uuid.UUID `json:"platform_id"`
	PlatformCode string     `json:"platform_code"`
	Description  string     `json:"description"`
}

type ImportMemberEntry struct {
	UserID   *uuid.UUID `json:"user_id"`
	Username string     `json:"username"`
	Email    string     `json:"email"`
}

type ImportResult struct {
	Key    string     `json:"key"`
	ID     *uuid.UUID `json:"id,omitempty"`
	Status string     `json:"status"`
	Error  string     `json:"error,omitempty"`
}
