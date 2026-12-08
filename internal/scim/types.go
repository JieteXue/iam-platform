// Package scim implements a minimal SCIM 2.0 server for IAM users and groups.
//
// The package owns the protocol types, the supported filter subset, the
// attribute mapping to IAM records and the resource logic. Persistence is
// behind the Store interface so the PostgreSQL adapter (internal/api) and tests
// (in-memory fakes) share exactly the same behaviour.
package scim

import (
	"encoding/json"
	"fmt"
	"time"
)

// SCIM 2.0 schema URNs.
const (
	SchemaUser                  = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaGroup                 = "urn:ietf:params:scim:schemas:core:2.0:Group"
	SchemaEnterpriseUser        = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"
	SchemaListResponse          = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	SchemaError                 = "urn:ietf:params:scim:api:messages:2.0:Error"
	SchemaPatchOp               = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	SchemaServiceProviderConfig = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	SchemaResourceType          = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	SchemaSchema                = "urn:ietf:params:scim:schemas:core:2.0:Schema"
)

// MediaType is the SCIM content type; handlers echo it on every response.
const MediaType = "application/scim+json; charset=utf-8"

// BasePath is the default mount point used for meta.location values.
const BasePath = "/api/v1/scim/v2"

// Name is the SCIM structured name. IAM stores a single display name, so
// givenName/familyName are accepted on input only when a caller explicitly
// splits a name; they are never persisted.
type Name struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

// Email is one entry of the SCIM emails multi-valued attribute.
type Email struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

// Meta is the common SCIM resource metadata.
type Meta struct {
	ResourceType string `json:"resourceType"`
	Created      string `json:"created,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
	Location     string `json:"location,omitempty"`
}

// User is the SCIM core User resource.
type User struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id,omitempty"`
	ExternalID  string   `json:"externalId,omitempty"`
	UserName    string   `json:"userName"`
	Name        *Name    `json:"name,omitempty"`
	DisplayName string   `json:"displayName,omitempty"`
	Emails      []Email  `json:"emails,omitempty"`
	Active      bool     `json:"active"`
	Meta        Meta     `json:"meta,omitempty"`
}

// Member is one entry of the SCIM Group members attribute.
type Member struct {
	Value   string `json:"value"`
	Display string `json:"display,omitempty"`
	Type    string `json:"type,omitempty"`
	Ref     string `json:"$ref,omitempty"`
}

// Group is the SCIM core Group resource.
type Group struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id,omitempty"`
	ExternalID  string   `json:"externalId,omitempty"`
	DisplayName string   `json:"displayName"`
	Members     []Member `json:"members"`
	Meta        Meta     `json:"meta,omitempty"`
}

// ListResponse is the SCIM list envelope.
type ListResponse struct {
	Schemas      []string `json:"schemas"`
	TotalResults int      `json:"totalResults"`
	StartIndex   int      `json:"startIndex"`
	ItemsPerPage int      `json:"itemsPerPage"`
	Resources    []any    `json:"Resources"`
}

// NewListResponse assembles a list envelope with a non-nil Resources slice.
func NewListResponse(total, startIndex, itemsPerPage int, resources []any) *ListResponse {
	if resources == nil {
		resources = []any{}
	}
	return &ListResponse{
		Schemas:      []string{SchemaListResponse},
		TotalResults: total,
		StartIndex:   startIndex,
		ItemsPerPage: itemsPerPage,
		Resources:    resources,
	}
}

// PatchRequest is the SCIM PATCH operation envelope.
type PatchRequest struct {
	Schemas    []string         `json:"schemas"`
	Operations []PatchOperation `json:"Operations"`
}

// PatchOperation is a single add/replace/remove operation.
type PatchOperation struct {
	Op    string          `json:"op"`
	Path  string          `json:"path,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

// Error is a SCIM protocol error. Status is the HTTP status code; Type carries
// the optional scimType keyword (invalidFilter, uniqueness, invalidPath, ...).
type Error struct {
	Schemas  []string `json:"schemas"`
	Detail   string   `json:"detail,omitempty"`
	Status   int      `json:"status,omitempty"`
	Type     string   `json:"scimType,omitempty"`
	internal error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Type != "" {
		return fmt.Sprintf("scim %d (%s): %s", e.Status, e.Type, e.Detail)
	}
	return fmt.Sprintf("scim %d: %s", e.Status, e.Detail)
}

// Unwrap exposes the wrapped cause, if any.
func (e *Error) Unwrap() error { return e.internal }

// NewError builds a SCIM error document.
func NewError(status int, scimType, detail string) *Error {
	return &Error{Schemas: []string{SchemaError}, Status: status, Type: scimType, Detail: detail}
}

// BadRequest reports a malformed or unsupported request (HTTP 400).
func BadRequest(detail string) *Error { return NewError(400, "", detail) }

// BadRequestf is BadRequest with formatting.
func BadRequestf(format string, args ...any) *Error {
	return NewError(400, "", fmt.Sprintf(format, args...))
}

// InvalidFilter reports an unsupported filter expression (HTTP 400).
func InvalidFilter(detail string) *Error { return NewError(400, "invalidFilter", detail) }

// InvalidPath reports an unsupported PATCH path (HTTP 400).
func InvalidPath(detail string) *Error { return NewError(400, "invalidPath", detail) }

// InvalidValue reports a rejected attribute value (HTTP 400).
func InvalidValue(detail string) *Error { return NewError(400, "invalidValue", detail) }

// NotFound reports a missing resource (HTTP 404).
func NotFound(detail string) *Error { return NewError(404, "", detail) }

// Conflict reports a uniqueness violation (HTTP 409).
func Conflict(detail string) *Error { return NewError(409, "uniqueness", detail) }

// RFC3339 renders an IAM timestamp for SCIM meta fields.
func RFC3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
