package model

import (
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Integration verbs are the fixed, platform-independent action set. A platform
// declares which resource types it supports and which verbs apply to each.
var IntegrationVerbs = []string{"list", "get", "create", "update", "delete"}

func ValidVerb(v string) bool {
	for _, want := range IntegrationVerbs {
		if v == want {
			return true
		}
	}
	return false
}

// IntegrationResource is one resource type a platform exposes over the agent
// API, with the standard verbs it implements.
type IntegrationResource struct {
	Type  string   `json:"type"`
	Verbs []string `json:"verbs"`
}

// IntegrationCapabilities is what a platform says it implements under
// {base_url}/iam/v1. profile=true exposes GET /iam/v1/profile.
type IntegrationCapabilities struct {
	Profile   bool                  `json:"profile"`
	Resources []IntegrationResource `json:"resources"`
}

// ActionIDs flattens capabilities into the grantable action identifiers an
// agent selects, e.g. ["profile.read","event.list","event.create"].
func (c IntegrationCapabilities) ActionIDs() []string {
	out := make([]string, 0, len(c.Resources)*len(IntegrationVerbs)+1)
	if c.Profile {
		out = append(out, "profile.read")
	}
	for _, r := range c.Resources {
		for _, v := range r.Verbs {
			out = append(out, r.Type+"."+v)
		}
	}
	sort.Strings(out)
	return out
}

// Supports reports whether the platform implements the given action.
func (c IntegrationCapabilities) Supports(action string) bool {
	for _, a := range c.ActionIDs() {
		if a == action {
			return true
		}
	}
	return false
}

// SplitAction parses "<type>.<verb>" or "profile.read" into its parts.
func SplitAction(action string) (resourceType, verb string, ok bool) {
	action = strings.TrimSpace(action)
	if action == "profile.read" {
		return "", "profile", true
	}
	dot := strings.LastIndex(action, ".")
	if dot <= 0 || dot == len(action)-1 {
		return "", "", false
	}
	return action[:dot], action[dot+1:], true
}

// PlatformIntegration is the agent API a platform registers so tokens can call
// it on a user's behalf, proxied through IAM.
type PlatformIntegration struct {
	PlatformID   uuid.UUID `json:"platform_id"`
	PlatformCode string    `json:"platform_code,omitempty"`
	PlatformName string    `json:"platform_name,omitempty"`
	BaseURL      string    `json:"base_url"`
	// Audience is the Keycloak client the exchanged token is minted for
	// (defaults to <code>-web).
	Audience     string                  `json:"audience"`
	Capabilities IntegrationCapabilities `json:"capabilities"`
	Status       string                  `json:"status"` // active | disabled
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`
}

// IntegrationGrant is one platform's action set granted to a token. The single
// element "*" means "every action this platform currently supports".
type IntegrationGrant struct {
	PlatformID uuid.UUID `json:"platform_id"`
	Actions    []string  `json:"actions"`
}

// Allows reports whether the grant covers action (wildcard or explicit).
func (g IntegrationGrant) Allows(action string) bool {
	for _, a := range g.Actions {
		if a == "*" || a == action {
			return true
		}
	}
	return false
}

// IsWildcard reports whether the grant is "all actions".
func (g IntegrationGrant) IsWildcard() bool {
	for _, a := range g.Actions {
		if a == "*" {
			return true
		}
	}
	return false
}
