// Package authn verifies callers for the admin and service APIs.
//
// dev mode trusts local requests and is intended for local development only.
// oidc mode validates Keycloak access tokens against the realm JWKS and limits
// service clients to the platforms listed in OIDC_CLIENT_PLATFORMS.
package authn

import (
	"context"
	"strings"
	"time"
)

type ctxKey int

const (
	actorKey ctxKey = iota
	accessKey
	identityKey
)

type Identity struct {
	Username      string
	Email         string
	EmailVerified bool
	Subject       string
	Issuer        string
	GlobalAdmin   bool
	// Profile claims mirrored from the access token (Keycloak protocol
	// mappers). They let provisioning work even when the Admin API is not
	// reachable, and they always describe the *current* profile.
	DisplayName string
	ChineseName string
	EmployeeID  string
	Name        string
	// TokenPlatforms limits a personal access token to specific platforms
	// (empty = no extra limit). Browser sessions never carry this.
	TokenPlatforms []string
	// ServiceAccount marks Keycloak service-account users (machine clients).
	// They are trusted identities without a mailbox, so the email-verification
	// gate does not apply to them.
	ServiceAccount bool
	// SessionID is the Keycloak user session behind a browser token (the `sid`
	// claim). Empty for personal access tokens and machine clients.
	SessionID string
	// TokenExpiresAt is the expiry of a personal access token (nil = never).
	TokenExpiresAt *time.Time
	// TokenID/TokenName/TokenPrefix identify the personal access token in use
	// (empty for browser sessions and machine clients).
	TokenID     string
	TokenName   string
	TokenPrefix string
	// Scopes are the fine-grained permissions a personal access token carries
	// ("profile:read", "admin:write", ...; the sentinel "*" = same as owner).
	Scopes []string
	// Azp is the OIDC client the token was issued to. It identifies which
	// platform is asking, so /me/profile can narrow the shared attributes.
	Azp string
}

// WithIdentity returns a context carrying the caller identity. It exists for
// tests and internal wiring; HTTP entry points set it via the middlewares.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey, id)
}

func IdentityFrom(ctx context.Context) Identity {
	if v, ok := ctx.Value(identityKey).(Identity); ok {
		return v
	}
	return Identity{}
}

type access struct {
	all       bool
	platforms map[string]bool
}

// TokenResolver maps an IAM-issued personal access token to the identity of its
// owner. It is set by the API (which owns the database); authn itself only knows
// Keycloak tokens.
type TokenResolver func(ctx context.Context, secret string) (Identity, bool)

// APITokenPrefix marks personal access tokens issued by IAM.
const APITokenPrefix = "iam_pat_"

type claims struct {
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	Azp               string `json:"azp"`
	Subject           string `json:"sub"`
	Issuer            string `json:"iss"`
	EmailVerified     bool   `json:"email_verified"`
	Name              string `json:"name"`
	GivenName         string `json:"given_name"`
	FamilyName        string `json:"family_name"`
	DisplayName       string `json:"displayName"`
	DisplayNameAlt    string `json:"display_name"`
	ChineseName       string `json:"chineseName"`
	ChineseNameAlt    string `json:"chinese_name"`
	EmployeeID        string `json:"employeeId"`
	EmployeeIDAlt     string `json:"employee_id"`
	Sid               string `json:"sid"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	ResourceAccess map[string]struct {
		Roles []string `json:"roles"`
	} `json:"resource_access"`
}

// serviceAccount reports whether the token belongs to a Keycloak service
// account user (`service-account-<client>`).
func (c *claims) serviceAccount() bool {
	name := firstNonEmpty(c.PreferredUsername)
	return strings.HasPrefix(strings.ToLower(name), "service-account-")
}

// fullName returns the display name carried by standard OIDC profile claims.
func (c *claims) fullName() string {
	if name := strings.TrimSpace(firstNonEmpty(c.Name, c.DisplayName, c.DisplayNameAlt)); name != "" {
		return name
	}
	return strings.TrimSpace(strings.TrimSpace(c.GivenName) + " " + strings.TrimSpace(c.FamilyName))
}

// displayName prefers the dedicated attribute, then the standard name claim.
func (c *claims) displayName() string {
	return strings.TrimSpace(firstNonEmpty(c.DisplayName, c.DisplayNameAlt, c.Name))
}
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
func hasRole(c *claims, role string) bool {
	if role == "" {
		return false
	}
	for _, r := range c.RealmAccess.Roles {
		if r == role {
			return true
		}
	}
	for _, ra := range c.ResourceAccess {
		for _, r := range ra.Roles {
			if r == role {
				return true
			}
		}
	}
	return false
}
func actorOf(c *claims, raw string) string {
	if c.PreferredUsername != "" {
		return c.PreferredUsername
	}
	if c.Email != "" {
		return c.Email
	}
	return "oidc:" + raw[:min(8, len(raw))]
}

// Actor returns the authenticated actor recorded in audit logs.
func Actor(ctx context.Context) string {
	if v, ok := ctx.Value(actorKey).(string); ok && v != "" {
		return v
	}
	return "unknown"
}

// AllowedPlatforms reports whether the caller may query all platforms, or the
// explicit platform allowlist for a business platform client.
func AllowedPlatforms(ctx context.Context) (bool, map[string]bool) {
	if v, ok := ctx.Value(accessKey).(access); ok {
		if v.all {
			return true, nil
		}
		return false, v.platforms
	}
	return false, nil
}
func parseClientPlatforms(raw string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 {
			continue
		}
		client := strings.TrimSpace(parts[0])
		set := map[string]bool{}
		for _, p := range strings.Split(parts[1], "+") {
			if p = strings.TrimSpace(p); p != "" {
				set[p] = true
			}
		}
		if client != "" && len(set) > 0 {
			out[client] = set
		}
	}
	return out
}
