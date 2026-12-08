package scim

import (
	"context"
	"strings"
	"time"
)

// UserRecord is the IAM view of a user, independent of the SCIM encoding.
type UserRecord struct {
	ID          string
	UserName    string
	DisplayName string
	Email       string
	Active      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// MemberRecord is a group member as seen by IAM.
type MemberRecord struct {
	UserID      string
	UserName    string
	DisplayName string
}

// GroupRecord is the IAM view of a group.
type GroupRecord struct {
	ID          string
	DisplayName string
	Code        string
	Active      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Members     []MemberRecord
}

// NewUser is the create payload after SCIM attribute mapping.
type NewUser struct {
	UserName    string
	DisplayName string
	Email       string
}

// UserUpdate carries optional attribute changes.
type UserUpdate struct {
	DisplayName *string
	Email       *string
}

// NewGroup is the create payload after SCIM attribute mapping.
type NewGroup struct {
	DisplayName string
}

// GroupUpdate carries optional attribute changes.
type GroupUpdate struct {
	DisplayName *string
}

// Store is the persistence contract used by the SCIM service. Implementations
// must return *Error values (or errors that map onto them) so the HTTP layer
// can render standard SCIM error documents.
type Store interface {
	ListUsers(ctx context.Context, f *Filter, limit, offset int) ([]UserRecord, int, error)
	CreateUser(ctx context.Context, in NewUser) (UserRecord, error)
	GetUser(ctx context.Context, id string) (UserRecord, error)
	UpdateUser(ctx context.Context, id string, in UserUpdate) (UserRecord, error)
	SetUserActive(ctx context.Context, id string, active bool) (UserRecord, error)

	ListGroups(ctx context.Context, f *Filter, limit, offset int) ([]GroupRecord, int, error)
	CreateGroup(ctx context.Context, in NewGroup) (GroupRecord, error)
	GetGroup(ctx context.Context, id string) (GroupRecord, error)
	UpdateGroup(ctx context.Context, id string, in GroupUpdate) (GroupRecord, error)
	SetGroupActive(ctx context.Context, id string, active bool) (GroupRecord, error)
	AddGroupMember(ctx context.Context, groupID, userID string) error
	RemoveGroupMember(ctx context.Context, groupID, userID string) error
	ReplaceGroupMembers(ctx context.Context, groupID string, userIDs []string) error
}

// ListRequest is the parsed list query for /Users and /Groups.
type ListRequest struct {
	Filter     *Filter
	StartIndex int // 1-based
	Count      int // page size; 0 means "total only"
}

// Service implements the SCIM resource logic on top of a Store.
type Service struct {
	store    Store
	basePath string
}

// NewService returns a Service. A nil store is only valid for the metadata
// documents (ServiceProviderConfig/ResourceTypes/Schemas).
func NewService(st Store) *Service {
	return &Service{store: st, basePath: BasePath}
}

// WithBasePath changes the prefix used for meta.location values.
func (s *Service) WithBasePath(p string) *Service {
	if p = strings.TrimRight(strings.TrimSpace(p), "/"); p != "" {
		s.basePath = p
	}
	return s
}

func normalizeWindow(start, count int) (int, int) {
	if start < 1 {
		start = 1
	}
	if count < 0 {
		count = 100
	}
	if count > 200 {
		count = 200
	}
	return start, count
}
