// Package profile keeps the Keycloak user profile aligned with the record IAM
// stores. IAM owns the normalized account (username, display name, employee id,
// email, GitHub login); Keycloak must mirror it so every client that reads the
// token sees the same person. The reconcile job detects drift and, in fix mode,
// writes the expected values back through the Admin API.
package profile

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/store"
)

// Field names double as metric labels; keep them stable.
const (
	FieldFirstName   = "first_name"
	FieldLastName    = "last_name"
	FieldChineseName = "chinese_name"
	FieldEmployeeID  = "employee_id"
	FieldEmail       = "email"
	FieldGitHubLogin = "github_login"
	FieldMissing     = "missing_in_keycloak"
)

// Result describes one account whose Keycloak profile drifted from IAM.
type Result struct {
	Subject  string
	Username string
	Fields   []string
}

// Store is the read side the job needs (implemented by *store.Store).
type Store interface {
	ListManagedIdentities(ctx context.Context, issuer string) ([]store.ManagedIdentity, error)
	GitHubLogins(ctx context.Context) (map[uuid.UUID]string, error)
}

// Keycloak is the Admin API subset the job uses (implemented by *keycloak.Admin).
type Keycloak interface {
	GetUser(ctx context.Context, userID string) (keycloak.Profile, error)
	UpdateUserProfile(ctx context.Context, userID string, in keycloak.ProfileUpdate) error
	SetUserAttribute(ctx context.Context, userID, key, value string) error
}

// writable lists the fields this job repairs. Names, the Chinese name, the
// employee id and the email travel in the profile PUT; the GitHub login is a
// custom attribute written through SetUserAttribute.
var writable = map[string]bool{
	FieldFirstName:   true,
	FieldLastName:    true,
	FieldChineseName: true,
	FieldEmployeeID:  true,
	FieldEmail:       true,
	FieldGitHubLogin: true,
}

// Reconcile compares every managed identity with its Keycloak profile and, when
// dryRun is false, writes the IAM-derived values back. It returns the drifted
// accounts (empty when the two sides agree) and the number of fields repaired.
func Reconcile(ctx context.Context, st Store, kc Keycloak, issuer string, dryRun, includeGitHub bool) ([]Result, int, error) {
	if kc == nil {
		return nil, 0, errors.New("keycloak admin API is not configured")
	}
	people, err := st.ListManagedIdentities(ctx, issuer)
	if err != nil {
		return nil, 0, err
	}
	logins := map[uuid.UUID]string{}
	if includeGitHub {
		if logins, err = st.GitHubLogins(ctx); err != nil {
			return nil, 0, err
		}
	}

	var results []Result
	fixed, skipped := 0, 0
	for _, p := range people {
		cur, err := kc.GetUser(ctx, p.Subject)
		if err != nil {
			if errors.Is(err, keycloak.ErrNotFound) {
				results = append(results, Result{Subject: p.Subject, Username: p.Username, Fields: []string{FieldMissing}})
				metrics.ObserveProfileDrift(FieldMissing, false)
				continue
			}
			return results, fixed, fmt.Errorf("read profile %s: %w", p.Username, err)
		}
		if cur.IsServiceAccount() {
			// Service accounts have no human name; projecting IAM's placeholder
			// display name would invent one. Leave them alone.
			skipped++
			continue
		}

		expFirst, expLast, expChinese := SplitDisplayName(p.DisplayName, p.Username)
		expLogin := ""
		if includeGitHub {
			expLogin = logins[p.UserID]
		}

		// IAM stores one display name, Keycloak stores first/last/Chinese name.
		// Project only the parts IAM can vouch for: a Latin name splits into
		// first/last, a CJK name fills chineseName, and an absent value means
		// "IAM has nothing to say" rather than "clear it". This keeps the job
		// additive so it never wipes a romanized name with an empty field.
		first, last, chinese := expFirst, expLast, expChinese
		if sameName(first, cur.FirstName) {
			first = ""
		}
		if sameName(last, cur.LastName) {
			last = ""
		}
		if sameName(chinese, cur.FirstAttribute("chineseName")) {
			chinese = ""
		}

		var drifted []string
		if first != "" {
			drifted = append(drifted, FieldFirstName)
		}
		if last != "" {
			drifted = append(drifted, FieldLastName)
		}
		if chinese != "" {
			drifted = append(drifted, FieldChineseName)
		}
		if p.EmployeeID != "" && !sameName(p.EmployeeID, cur.EmployeeID()) {
			drifted = append(drifted, FieldEmployeeID)
		}
		if p.Email != "" && !sameName(p.Email, cur.Email) {
			drifted = append(drifted, FieldEmail)
		}
		if includeGitHub && !sameName(expLogin, cur.FirstAttribute("githubLogin")) {
			drifted = append(drifted, FieldGitHubLogin)
		}
		if len(drifted) == 0 {
			continue
		}

		if dryRun {
			for _, f := range drifted {
				metrics.ObserveProfileDrift(f, false)
			}
			results = append(results, Result{Subject: p.Subject, Username: p.Username, Fields: drifted})
			continue
		}

		// Username is left empty on purpose: UpdateUserProfile keeps the current
		// one, so the job never renames a Keycloak user as a side effect. Email
		// is projected only when IAM holds one (empty keeps Keycloak's).
		// Blank fields fall back to what Keycloak already holds, so a partial
		// IAM record cannot erase a name the IdP learned at registration.
		upd := keycloak.ProfileUpdate{
			FirstName:   orDefault(first, cur.FirstName),
			LastName:    orDefault(last, cur.LastName),
			ChineseName: orDefault(chinese, cur.FirstAttribute("chineseName")),
			EmployeeID:  orDefault(p.EmployeeID, cur.EmployeeID()),
			Email:       p.Email,
		}
		if err := kc.UpdateUserProfile(ctx, p.Subject, upd); err != nil {
			for _, f := range drifted {
				metrics.ObserveProfileDrift(f, false)
			}
			results = append(results, Result{Subject: p.Subject, Username: p.Username, Fields: drifted})
			log.Printf("profile: fix %s failed: %v", p.Username, err)
			continue
		}
		githubOK := true
		if includeGitHub {
			if err := kc.SetUserAttribute(ctx, p.Subject, "githubLogin", expLogin); err != nil {
				githubOK = false
				log.Printf("profile: fix github login for %s failed: %v", p.Username, err)
			}
		}
		for _, f := range drifted {
			ok := writable[f] && (f != FieldGitHubLogin || githubOK)
			metrics.ObserveProfileDrift(f, ok)
			if ok {
				fixed++
			}
		}
		results = append(results, Result{Subject: p.Subject, Username: p.Username, Fields: drifted})
	}
	if skipped > 0 {
		log.Printf("profile: skipped %d service account(s)", skipped)
	}
	return results, fixed, nil
}

// orDefault returns value when the reconcile decided to project it, or the
// current Keycloak value when IAM had nothing authoritative to say.
func orDefault(value, current string) string {
	if strings.TrimSpace(value) == "" {
		return current
	}
	return value
}

// sameName compares trimmed values case-insensitively: a case-only difference
// is not worth rewriting (and the login path preserves the casing as typed).
func sameName(want, got string) bool {
	return strings.EqualFold(strings.TrimSpace(want), strings.TrimSpace(got))
}

// SplitDisplayName best-effort splits a stored display name into first/last
// name parts, or returns it as a Chinese name when it contains CJK characters.
// It mirrors the split the sign-in path uses so the two never disagree.
func SplitDisplayName(display, username string) (first, last, chinese string) {
	display = strings.TrimSpace(display)
	if display == "" || strings.EqualFold(display, username) || strings.Contains(display, "@") {
		return "", "", ""
	}
	for _, r := range display {
		if r >= 0x3400 && r <= 0x9FFF {
			return "", "", display
		}
	}
	parts := strings.Fields(display)
	switch len(parts) {
	case 0:
		return "", "", ""
	case 1:
		return parts[0], "", ""
	default:
		return parts[0], strings.Join(parts[1:], " "), ""
	}
}
