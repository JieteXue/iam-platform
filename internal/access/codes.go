// Package access holds the rules around the authorization vocabulary: codes
// that become permission keys and OpenFGA object names, and (later) the role
// catalogue. They are pure functions so callers can validate before touching
// the database.
package access

import (
	"fmt"
	"regexp"
	"unicode/utf8"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

// codePattern is the shared format for identifiers that become permission keys
// and OpenFGA object names. Platform codes have their own rule.
var codePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// ValidateCode rejects codes that would poison the authorization keyspace:
// wrong case, whitespace, punctuation or invalid UTF-8.
func ValidateCode(field, code string) error {
	if !utf8.ValidString(code) {
		return errs.New(errs.Invalid, "validation_failed",
			fmt.Sprintf("%s must be valid UTF-8", field))
	}
	if !codePattern.MatchString(code) {
		return errs.New(errs.Invalid, "validation_failed",
			fmt.Sprintf("%s must be 1-64 characters matching ^[a-z0-9][a-z0-9._-]{0,63}$", field))
	}
	return nil
}
