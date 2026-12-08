package keycloak

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ProfileUpdate is the editable subset of a Keycloak user profile.
type ProfileUpdate struct {
	Username    string
	FirstName   string
	LastName    string
	ChineseName string
	EmployeeID  string
	// Email is applied only when non-empty, so callers that project an IAM row
	// can repair a drifted address without clearing it by accident.
	Email string
	// EmailVerified states the verification status that travels with Email.
	// nil keeps whatever Keycloak has already recorded.
	EmailVerified *bool
}

var ErrUsernameTaken = errors.New("username already taken")

// UpdateUserProfile merges name fields and custom attributes into the profile.
func (a *Admin) UpdateUserProfile(ctx context.Context, userID string, in ProfileUpdate) error {
	cur, err := a.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	attrs := map[string][]string{}
	for k, values := range cur.Attributes {
		// displayName was removed from the user profile; drop the stale
		// attribute so Keycloak does not reject it as unmanaged.
		if strings.EqualFold(k, "displayName") || strings.EqualFold(k, "display_name") {
			continue
		}
		attrs[k] = values
	}
	set := func(key, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			delete(attrs, key)
		} else {
			attrs[key] = []string{value}
		}
	}
	set("chineseName", in.ChineseName)
	set("employeeId", in.EmployeeID)
	username := strings.TrimSpace(in.Username)
	if username == "" {
		username = cur.Username
	}
	if username != cur.Username {
		existing, err := a.FindUserID(ctx, username)
		if err == nil && existing != cur.ID {
			return ErrUsernameTaken
		}
		if err != nil && err != ErrNotFound {
			return err
		}
	}
	email := strings.TrimSpace(in.Email)
	if email == "" {
		email = cur.Email
	}
	emailVerified := cur.EmailVerified
	if in.EmailVerified != nil {
		emailVerified = *in.EmailVerified
	} else if email != cur.Email {
		// A changed address has not been proven yet.
		emailVerified = false
	}
	body := map[string]any{
		"id": cur.ID, "username": username, "email": email,
		"emailVerified": emailVerified, "enabled": true,
		"firstName": strings.TrimSpace(in.FirstName), "lastName": strings.TrimSpace(in.LastName),
		"attributes": attrs,
	}
	path := fmt.Sprintf("/admin/realms/%s/users/%s", a.cfg.Realm, url.PathEscape(userID))
	return a.doJSON(ctx, http.MethodPut, path, body, nil)
}

// FindUserID resolves a username to a Keycloak user id (exact match).
func (a *Admin) FindUserID(ctx context.Context, username string) (string, error) {
	var users []struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	q := url.Values{"username": {username}, "exact": {"true"}, "briefRepresentation": {"true"}}
	path := fmt.Sprintf("/admin/realms/%s/users?%s", a.cfg.Realm, q.Encode())
	if err := a.do(ctx, http.MethodGet, path, &users); err != nil {
		return "", err
	}
	for _, u := range users {
		if strings.EqualFold(u.Username, username) {
			return u.ID, nil
		}
	}
	return "", ErrNotFound
}

// Profile is the subset of a Keycloak user used for provisioning.
type Profile struct {
	ID            string              `json:"id"`
	Username      string              `json:"username"`
	Email         string              `json:"email"`
	EmailVerified bool                `json:"emailVerified"`
	FirstName     string              `json:"firstName"`
	LastName      string              `json:"lastName"`
	Name          string              `json:"name"`
	Attributes    map[string][]string `json:"attributes"`
	// ServiceAccountClientID is set on the synthetic user Keycloak creates for
	// a confidential client's service account; those are not people.
	ServiceAccountClientID string `json:"serviceAccountClientId"`
}

// IsServiceAccount reports whether this Keycloak user is the synthetic account
// behind a confidential client rather than a person. Keycloak only exposes
// serviceAccountClientId on some versions, so the username convention is
// checked as well.
func (p Profile) IsServiceAccount() bool {
	return p.ServiceAccountClientID != "" || strings.HasPrefix(p.Username, "service-account-")
}

// GetUser fetches one user profile (including custom attributes such as employeeId).
func (a *Admin) GetUser(ctx context.Context, userID string) (Profile, error) {
	var p Profile
	path := fmt.Sprintf("/admin/realms/%s/users/%s", a.cfg.Realm, url.PathEscape(userID))
	if err := a.do(ctx, http.MethodGet, path, &p); err != nil {
		return p, err
	}
	return p, nil
}

// FirstAttribute returns the first non-empty value of a profile attribute
// (attribute names are matched case-insensitively).
func (p Profile) FirstAttribute(name string) string {
	for key, values := range p.Attributes {
		if !strings.EqualFold(key, name) {
			continue
		}
		for _, v := range values {
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// FirstAttributeAny tries several attribute spellings (legacy/imported data).
func (p Profile) FirstAttributeAny(names ...string) string {
	for _, name := range names {
		if value := p.FirstAttribute(name); value != "" {
			return value
		}
	}
	return ""
}

// EmployeeID accepts the current and legacy attribute names used by imports.
func (p Profile) EmployeeID() string {
	return p.FirstAttributeAny("employeeId", "employee_id", "staffId", "staff_id", "studentId", "student_id")
}

// looksLikeEmail reports whether a profile value was wrongly filled with the
// email address. Early imports did this for lastName, which made display names
// read "Jiete demo-user@example.edu".
func looksLikeEmail(value string) bool {
	value = strings.TrimSpace(value)
	return strings.Contains(value, "@") && strings.Contains(value, ".")
}

// cleanName drops an email-like or placeholder name part.
func cleanName(value, username string) string {
	value = strings.TrimSpace(value)
	if value == "" || looksLikeEmail(value) || strings.EqualFold(value, username) {
		return ""
	}
	return value
}

// RealName returns the person's name as entered, ignoring email addresses and
// the username placeholder. It prefers the Chinese name attribute, then the
// first and last name from the registration form.
func (p Profile) RealName() string {
	if chinese := cleanName(p.FirstAttributeAny("chineseName", "chinese_name"), p.Username); chinese != "" {
		return chinese
	}
	first := cleanName(p.FirstName, p.Username)
	last := cleanName(p.LastName, p.Username)
	if name := strings.TrimSpace(first + " " + last); name != "" {
		return name
	}
	return cleanName(p.Name, p.Username)
}

// ChineseName returns the optional Chinese name attribute.
func (p Profile) ChineseName() string {
	return cleanName(p.FirstAttributeAny("chineseName", "chinese_name"), p.Username)
}

// DisplayName prefers the real name and falls back to the username so callers
// always have something to store.
func (p Profile) DisplayName() string {
	if name := p.RealName(); name != "" {
		return name
	}
	return p.Username
}

// HasRealName reports whether the profile carries an actual person name.
func (p Profile) HasRealName() bool { return p.RealName() != "" }

// BestEmail falls back to an email address that was mistakenly stored in one of
// the name fields, so legacy rows can still be repaired.
func (p Profile) BestEmail() string {
	if email := strings.TrimSpace(p.Email); email != "" {
		return email
	}
	for _, candidate := range []string{p.LastName, p.FirstName, p.Name} {
		if candidate = strings.TrimSpace(candidate); looksLikeEmail(candidate) {
			return candidate
		}
	}
	return ""
}

// Event is one Keycloak event (only the fields IAM reads).
type Event struct {
	Time      int64             `json:"time"`
	Type      string            `json:"type"`
	SessionID string            `json:"sessionId"`
	IPAddress string            `json:"ipAddress"`
	Details   map[string]string `json:"details"`
}

// LoginEvents returns the user's most recent LOGIN events, newest first. The
// realm must have events enabled (eventsEnabled=true); otherwise the list is
// empty and callers simply show less.
func (a *Admin) LoginEvents(ctx context.Context, userID string, max int) ([]Event, error) {
	if max <= 0 || max > 200 {
		max = 50
	}
	path := fmt.Sprintf("/admin/realms/%s/events?type=LOGIN&user=%s&max=%d",
		url.PathEscape(a.cfg.Realm), url.QueryEscape(userID), max)
	var events []Event
	if err := a.do(ctx, http.MethodGet, path, &events); err != nil {
		return nil, err
	}
	return events, nil
}

// FederatedIdentity is one external account linked to a Keycloak user.
type FederatedIdentity struct {
	Provider string `json:"identityProvider"`
	UserID   string `json:"userId"`
	Username string `json:"userName"`
}

// FederatedIdentities lists the external accounts (GitHub, …) linked to a user.
func (a *Admin) FederatedIdentities(ctx context.Context, userID string) ([]FederatedIdentity, error) {
	var out []FederatedIdentity
	path := fmt.Sprintf("/admin/realms/%s/users/%s/federated-identity",
		url.PathEscape(a.cfg.Realm), url.PathEscape(userID))
	if err := a.do(ctx, http.MethodGet, path, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []FederatedIdentity{}
	}
	return out, nil
}

// LinkFederatedIdentity attaches an external account to a Keycloak user without
// going through the broker. Used when IAM itself performs the OAuth exchange.
func (a *Admin) LinkFederatedIdentity(ctx context.Context, userID, provider, idpUserID, username string) error {
	path := fmt.Sprintf("/admin/realms/%s/users/%s/federated-identity/%s",
		url.PathEscape(a.cfg.Realm), url.PathEscape(userID), url.PathEscape(provider))
	body := map[string]string{
		"identityProvider": provider,
		"userId":           idpUserID,
		"userName":         username,
	}
	return a.doJSON(ctx, http.MethodPost, path, body, nil)
}

// DeleteFederatedIdentity removes one linked external account from a user.
func (a *Admin) DeleteFederatedIdentity(ctx context.Context, userID, provider string) error {
	path := fmt.Sprintf("/admin/realms/%s/users/%s/federated-identity/%s",
		url.PathEscape(a.cfg.Realm), url.PathEscape(userID), url.PathEscape(provider))
	return a.do(ctx, http.MethodDelete, path, nil)
}

// IdentityProviderExists reports whether the realm has an identity provider
// with this alias. A missing provider is (false, nil), not an error.
func (a *Admin) IdentityProviderExists(ctx context.Context, alias string) (bool, error) {
	path := fmt.Sprintf("/admin/realms/%s/identity-provider/instances/%s",
		url.PathEscape(a.cfg.Realm), url.PathEscape(alias))
	err := a.do(ctx, http.MethodGet, path, nil)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// RealmRole is the subset of a Keycloak realm role mapping we care about.
type RealmRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// HasRealmRole reports whether the user holds the named realm role. It is how
// a personal access token learns whether its owner is a global administrator,
// since the token carries no Keycloak claims of its own.
func (a *Admin) HasRealmRole(ctx context.Context, userID, role string) (bool, error) {
	var roles []RealmRole
	path := fmt.Sprintf("/admin/realms/%s/users/%s/role-mappings/realm",
		url.PathEscape(a.cfg.Realm), url.PathEscape(userID))
	if err := a.do(ctx, http.MethodGet, path, &roles); err != nil {
		return false, err
	}
	for _, r := range roles {
		if r.Name == role {
			return true, nil
		}
	}
	return false, nil
}
