// Package identity holds the rules that decide how a first-time OIDC login
// becomes an IAM account. They are pure functions so the same rules can be
// exercised without a database and reused by provisioning tools.
package identity

import "strings"

// Policy is the registration policy a realm runs with.
type Policy struct {
	// Mode is open (activate immediately), invite (pending until approved) or
	// closed (never create an account on login).
	Mode string
	// AllowedEmailDomains, when set, restricts new self-registered accounts to
	// these email suffixes (an entry may be written with or without "@").
	AllowedEmailDomains []string
	// RequireEmployeeID also requires a usable real name.
	RequireEmployeeID   bool
	LinkByVerifiedEmail bool
	LinkByUsername      bool
}

// ApproveImmediately reports whether a new account starts active.
func ApprovalStatus(mode string) string {
	if mode == "open" {
		return "active"
	}
	return "pending"
}

// DomainAllowed reports whether email belongs to one of allowed.
func DomainAllowed(email string, allowed []string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	for _, entry := range allowed {
		entry = strings.ToLower(strings.TrimSpace(entry))
		entry = strings.TrimPrefix(entry, "@")
		if entry == "" {
			continue
		}
		if domain == entry || strings.HasSuffix(domain, "."+entry) {
			return true
		}
	}
	return false
}

// UsableDisplayName reports whether value may be stored as a person's display
// name: non-empty, not the username itself and not an email address.
func UsableDisplayName(value, username string) bool {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, strings.TrimSpace(username)) {
		return false
	}
	return !(strings.Contains(value, "@") && strings.Contains(value, "."))
}
