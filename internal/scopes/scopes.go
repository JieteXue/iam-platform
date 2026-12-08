// Package scopes defines the fine-grained permissions a personal access token
// can carry. They mirror GitHub's fine-grained PAT model: six resource groups,
// each with read and write, plus a platform allow-list handled separately.
package scopes

import "strings"

const (
	ProfileRead   = "profile:read"
	ProfileWrite  = "profile:write"
	SessionsRead  = "sessions:read"
	SessionsWrite = "sessions:write"
	TokensRead    = "tokens:read"
	TokensWrite   = "tokens:write"
	GitHubRead    = "github:read"
	GitHubWrite   = "github:write"
	PlatformRead  = "platform:read"
	PlatformWrite = "platform:write"
	AdminRead     = "admin:read"
	AdminWrite    = "admin:write"
)

// Full is the sentinel stored on tokens that predate scopes: it means "the
// same as the owner", so old automation keeps working. It is never selectable.
const Full = "*"

// All is every grantable scope, in display order.
var All = []string{
	ProfileRead, ProfileWrite,
	SessionsRead, SessionsWrite,
	TokensRead, TokensWrite,
	GitHubRead, GitHubWrite,
	PlatformRead, PlatformWrite,
	AdminRead, AdminWrite,
}

// AllRead is the read scope of every group.
func AllRead() []string {
	return []string{ProfileRead, SessionsRead, TokensRead, GitHubRead, PlatformRead, AdminRead}
}

// DefaultNew is what a freshly created token gets before the person removes
// anything: read everywhere they can read, plus the ability to manage tokens.
func DefaultNew() []string {
	return []string{ProfileRead, SessionsRead, TokensRead, TokensWrite, GitHubRead, PlatformRead, AdminRead}
}

// Valid reports whether s is a known grantable scope (the sentinel is not).
func Valid(s string) bool {
	for _, v := range All {
		if v == s {
			return true
		}
	}
	return false
}

// Normalize trims, de-duplicates and keeps only known scopes. It returns the
// cleaned list and whether any unknown scope was dropped.
func Normalize(in []string) (out []string, dropped bool) {
	seen := map[string]bool{}
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if !Valid(s) {
			dropped = true
			continue
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, dropped
}

// IsFull reports whether the list contains the owner-equivalent sentinel.
func IsFull(list []string) bool {
	for _, s := range list {
		if s == Full {
			return true
		}
	}
	return false
}

// Has reports whether granted permits need. A full token permits everything.
func Has(granted []string, need string) bool {
	if need == "" || IsFull(granted) {
		return true
	}
	for _, s := range granted {
		if s == need {
			return true
		}
	}
	return false
}

// IsSubset reports whether every requested scope is already held (a child
// token may never widen its parent). An empty/full parent allows anything.
func IsSubset(parent, requested []string) bool {
	if IsFull(parent) || len(parent) == 0 {
		return true
	}
	have := map[string]bool{}
	for _, s := range parent {
		have[s] = true
	}
	for _, s := range requested {
		if !have[s] {
			return false
		}
	}
	return true
}

// HasGroup reports whether any scope in group (prefix before ':') is granted.
func HasGroup(granted []string, group string) bool {
	if IsFull(granted) {
		return true
	}
	for _, s := range granted {
		if strings.HasPrefix(s, group+":") {
			return true
		}
	}
	return false
}
