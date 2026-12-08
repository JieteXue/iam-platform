package store

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Usernames follow GitHub's rules: letters and digits, single hyphens between
// them, no leading/trailing hyphen, 1–39 characters. Uniqueness is still
// case-insensitive (Keycloak stores them lowercased).
const (
	usernameMinLen = 1
	usernameMaxLen = 39
)

var usernameUnsafe = regexp.MustCompile(`[^A-Za-z0-9]+`)

// ValidUsername reports whether raw satisfies the GitHub-style rules.
func ValidUsername(raw string) bool {
	return validUsername(raw)
}

func validUsername(s string) bool {
	if len(s) < usernameMinLen || len(s) > usernameMaxLen {
		return false
	}
	prevHyphen := true // a leading hyphen is invalid
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			prevHyphen = false
		case r == '-':
			if prevHyphen || i == len(s)-1 {
				return false
			}
			prevHyphen = true
		default:
			return false
		}
	}
	return !prevHyphen
}

// NormalizeUsername produces a safe IAM username from an OIDC username, email
// or subject. The casing the person chose is preserved (usernames are compared
// case-insensitively); only an email-derived fallback is lowercased.
func NormalizeUsername(raw, email, subject string) string {
	candidate := strings.TrimSpace(raw)
	if candidate == "" && email != "" {
		if at := strings.Index(email, "@"); at > 0 {
			candidate = strings.ToLower(email[:at])
		}
	}
	if candidate == "" && subject != "" {
		candidate = "user-" + strings.ToLower(subject)
		if len(candidate) > 60 {
			candidate = candidate[:60]
		}
	}
	candidate = usernameUnsafe.ReplaceAllString(candidate, "-")
	candidate = strings.Trim(candidate, "-")
	if candidate == "" {
		candidate = "user"
	}
	if len(candidate) > usernameMaxLen {
		candidate = strings.TrimRight(candidate[:usernameMaxLen], "-")
	}
	return candidate
}

// uniqueUsernameTx returns base, or base-2, base-3... when the name is taken.
func uniqueUsernameTx(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	candidate := base
	for i := 2; i < 100; i++ {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.iam_user WHERE lower(username)=lower($1))`, candidate).Scan(&exists); err != nil {
			return "", mapError(err)
		}
		if !exists {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
	return "", fmt.Errorf("%w: cannot derive a unique username", ErrValidation)
}
