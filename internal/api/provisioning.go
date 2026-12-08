package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

var errEmailNotVerified = errors.New("email address is not verified")

// provisionCaller maps the authenticated identity to an IAM user, applying the
// configured registration policy (open / invite / closed).
func (s *Server) provisionCaller(r *http.Request) (store.ProvisionResult, error) {
	id := authn.IdentityFrom(r.Context())
	// Start from the token: the access token mirrors the current Keycloak
	// profile (name, employeeId, Chinese name) through protocol mappers.
	claims := store.OIDCClaims{
		Issuer:        id.Issuer,
		Subject:       id.Subject,
		Username:      id.Username,
		DisplayName:   firstNonEmptyString(id.DisplayName, id.Name),
		Email:         id.Email,
		EmailVerified: id.EmailVerified,
		EmployeeID:    id.EmployeeID,
	}
	// Keycloak owns the registration form. The Admin API is authoritative when
	// it is reachable; when it is not we keep the token claims instead of
	// silently provisioning an account with a placeholder name.
	if s.keycloak != nil && strings.TrimSpace(id.Subject) != "" {
		if p, err := s.keycloak.GetUser(r.Context(), id.Subject); err == nil {
			if email := p.BestEmail(); email != "" {
				claims.Email = email
				claims.EmailVerified = p.EmailVerified || id.EmailVerified
			}
			if name := p.RealName(); name != "" {
				claims.DisplayName = name
			}
			if employeeID := p.EmployeeID(); employeeID != "" {
				claims.EmployeeID = employeeID
			}
			if p.Username != "" && strings.EqualFold(p.Username, claims.Username) {
				// Adopt the current casing from the Admin API (the token may
				// predate a case-only rename); ignore a different account name.
				claims.Username = p.Username
			}
		} else {
			log.Printf("provision: keycloak profile lookup for %s failed: %v", id.Subject, err)
		}
	}
	// Self-heal: the IAM row may already know this person (real name, staff id)
	// while the Keycloak profile drifted — e.g. the Keycloak user was deleted
	// and re-registered without the custom attributes. Push IAM's copy back
	// instead of making the person retype what we already store.
	if s.keycloak != nil && strings.TrimSpace(id.Subject) != "" && s.claimsIncomplete(claims) {
		if u, uerr := s.store.GetUserByIdentity(r.Context(), id.Issuer, id.Subject); uerr == nil {
			if s.backfillKeycloakProfile(r.Context(), id.Subject, u) {
				claims = s.claimsFromKeycloak(r.Context(), id, claims)
			}
		}
	}
	// No IAM account (and no password-reset-able identity) may exist until the
	// mailbox is verified. Keycloak still keeps the pending registration, but
	// IAM only receives the user after verification.
	if !claims.EmailVerified && !id.ServiceAccount {
		return store.ProvisionResult{}, errEmailNotVerified
	}
	if claims.DisplayName == "" {
		claims.DisplayName = id.Username
	}
	res, err := s.store.ProvisionUser(r.Context(), claims, s.registration)
	if err == nil || !errors.Is(err, store.ErrConflict) || s.keycloak == nil || !claims.EmailVerified {
		return res, err
	}
	// The account is bound to a login identity the IdP no longer knows (the
	// Keycloak user was deleted and registered again). Drop that stale binding
	// and retry, otherwise the person could never sign in again.
	if repaired, rerr := s.unlinkStaleIdentities(r.Context(), claims); rerr != nil {
		log.Printf("provision: stale identity repair for %s failed: %v", claims.Email, rerr)
		return res, err
	} else if !repaired {
		return res, err
	}
	return s.store.ProvisionUser(r.Context(), claims, s.registration)
}

// claimsIncomplete reports whether the profile still lacks what the
// registration policy requires.
func (s *Server) claimsIncomplete(claims store.OIDCClaims) bool {
	if !s.registration.RequireEmployeeID {
		return false
	}
	usableName := strings.TrimSpace(claims.DisplayName) != "" &&
		!strings.EqualFold(strings.TrimSpace(claims.DisplayName), strings.TrimSpace(claims.Username)) &&
		!strings.Contains(claims.DisplayName, "@")
	return strings.TrimSpace(claims.EmployeeID) == "" || !usableName
}

// claimsFromKeycloak re-reads the profile so the caller sees the repaired data.
func (s *Server) claimsFromKeycloak(ctx context.Context, id authn.Identity, claims store.OIDCClaims) store.OIDCClaims {
	p, err := s.keycloak.GetUser(ctx, id.Subject)
	if err != nil {
		return claims
	}
	if email := p.BestEmail(); email != "" {
		claims.Email = email
		claims.EmailVerified = p.EmailVerified || claims.EmailVerified
	}
	if name := p.RealName(); name != "" {
		claims.DisplayName = name
	}
	if employeeID := p.EmployeeID(); employeeID != "" {
		claims.EmployeeID = employeeID
	}
	if p.Username != "" && strings.EqualFold(p.Username, claims.Username) {
		claims.Username = p.Username
	}
	return claims
}

// backfillKeycloakProfile copies the IAM row's name and staff id into Keycloak
// when they are missing there. It only ever fills blanks, never overwrites.
func (s *Server) backfillKeycloakProfile(ctx context.Context, subject string, u model.User) bool {
	p, err := s.keycloak.GetUser(ctx, subject)
	if err != nil {
		return false
	}
	first, last, chinese := splitDisplayName(u.DisplayName, u.Username)
	update := keycloak.ProfileUpdate{
		Username:    p.Username,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		ChineseName: p.ChineseName(),
		EmployeeID:  p.EmployeeID(),
	}
	changed := false
	if strings.TrimSpace(update.FirstName) == "" && first != "" {
		update.FirstName = first
		changed = true
	}
	if strings.TrimSpace(update.LastName) == "" && last != "" {
		update.LastName = last
		changed = true
	}
	if strings.TrimSpace(update.ChineseName) == "" && chinese != "" {
		update.ChineseName = chinese
		changed = true
	}
	if strings.TrimSpace(update.EmployeeID) == "" && strings.TrimSpace(u.EmployeeID) != "" {
		update.EmployeeID = u.EmployeeID
		changed = true
	}
	if !changed {
		return false
	}
	if err := s.keycloak.UpdateUserProfile(ctx, subject, update); err != nil {
		log.Printf("provision: keycloak backfill for %s failed: %v", subject, err)
		return false
	}
	log.Printf("provision: backfilled keycloak profile for %s from the IAM row", u.Username)
	return true
}

// unlinkStaleIdentities removes identity bindings of the account that matches
// claims.Email when Keycloak reports their subject as gone. A binding that
// still resolves is a real conflict and is left alone.
func (s *Server) unlinkStaleIdentities(ctx context.Context, claims store.OIDCClaims) (bool, error) {
	var (
		u   model.User
		err error
	)
	if claims.Email != "" {
		u, err = s.store.FindUserByEmail(ctx, claims.Email)
	}
	if claims.Email == "" || errors.Is(err, store.ErrNotFound) {
		u, err = s.store.FindUserByUsername(ctx, claims.Username)
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	identities, err := s.store.ListIdentities(ctx, u.ID)
	if err != nil {
		return false, err
	}
	repaired := false
	for _, identity := range identities {
		if identity.Issuer != claims.Issuer || identity.Subject == claims.Subject {
			continue
		}
		if _, err := s.keycloak.GetUser(ctx, identity.Subject); err == nil {
			return false, nil // live identity: genuine conflict
		} else if !errors.Is(err, keycloak.ErrNotFound) {
			return false, err
		}
		if err := s.store.DeleteIdentity(ctx, identity.ID, "self-registration"); err != nil {
			return false, err
		}
		log.Printf("provision: unlinked stale identity %s for %s", identity.Subject, u.Username)
		repaired = true
	}
	return repaired, nil
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func (s *Server) requireActiveCaller(w http.ResponseWriter, r *http.Request) (model.User, bool) {
	res, err := s.provisionCaller(r)
	if err != nil {
		s.writeProvisionError(w, err)
		return model.User{}, false
	}
	if !activeOrReject(w, res.User) {
		return model.User{}, false
	}
	return res.User, true
}

// activeOrReject writes the 403 for a pending/disabled account.
func activeOrReject(w http.ResponseWriter, user model.User) bool {
	switch user.Status {
	case "active":
		return true
	case "pending":
		writeError(w, http.StatusForbidden, "pending_approval", "account is waiting for administrator approval")
	default:
		writeError(w, http.StatusForbidden, "user_disabled", "account is disabled")
	}
	return false
}

func (s *Server) writeProvisionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrRegistrationClosed):
		writeError(w, http.StatusForbidden, "registration_closed", "self-registration is disabled; ask for an invitation")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "registration_not_allowed",
			"self-registration is limited to approved email domains; ask for an invitation or a join code")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusForbidden, "identity_conflict",
			"this account is already linked to another login identity; contact an administrator")
	case errors.Is(err, errEmailNotVerified):
		writeError(w, http.StatusForbidden, "email_not_verified",
			"verify your email address first; the verification link was sent to your inbox")
	case errors.Is(err, store.ErrProfileIncomplete):
		writeError(w, http.StatusForbidden, "profile_incomplete", err.Error())
	case errors.Is(err, store.ErrValidation):
		writeError(w, http.StatusForbidden, "identity_invalid", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "cannot resolve identity")
	}
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sharedAttributes resolves what the calling client may receive. declared is
// false for the portal, admins, service accounts and legacy platforms.
func (s *Server) sharedAttributes(r *http.Request) (map[string]bool, bool) {
	identity := authn.IdentityFrom(r.Context())
	if identity.GlobalAdmin || identity.ServiceAccount {
		return nil, false
	}
	azp := strings.TrimSpace(identity.Azp)
	if azp == "" || (s.publicLoginClientID != "" && azp == s.publicLoginClientID) {
		return nil, false
	}
	if !strings.HasSuffix(azp, "-web") {
		// Unknown client: share nothing beyond the protocol-level fields.
		return map[string]bool{}, true
	}
	code := strings.TrimSuffix(azp, "-web")
	platform, err := s.store.GetPlatformByCode(r.Context(), code)
	if err != nil || platform.RequestedAttributes == nil {
		return nil, false
	}
	set := map[string]bool{}
	for _, key := range attributes.Expand(platform.RequestedAttributes) {
		set[key] = true
	}
	return set, true
}

func userWithExtras(user model.User, extra map[string]any) map[string]any {
	out := map[string]any{
		"id": user.ID, "username": user.Username, "display_name": user.DisplayName,
		"email": user.Email, "status": user.Status, "email_verified": user.EmailVerified,
		"provisioned_by": user.ProvisionedBy, "created_at": user.CreatedAt, "updated_at": user.UpdatedAt,
	}
	if user.EmployeeID != "" {
		out["employee_id"] = user.EmployeeID
	}
	if user.LastLoginAt != nil {
		out["last_login_at"] = user.LastLoginAt
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func filterUserPayload(user map[string]any, shared map[string]bool) map[string]any {
	out := map[string]any{"status": user["status"]}
	for field, key := range map[string]string{
		"id": "user_id", "username": "username", "display_name": "display_name",
		"email": "email", "email_verified": "email_verified",
		"employee_id": "employee_id", "github_login": "github_login",
	} {
		if shared[key] {
			if v, ok := user[field]; ok {
				out[field] = v
			}
		}
	}
	return out
}

func filterProfilePayload(profile map[string]any, shared map[string]bool) map[string]any {
	out := map[string]any{}
	for field, key := range map[string]string{
		"first_name": "first_name", "last_name": "last_name", "chinese_name": "chinese_name",
		"employee_id": "employee_id",
	} {
		if shared[key] {
			if v, ok := profile[field]; ok {
				out[field] = v
			}
		}
	}
	return out
}

func filterIdentityPayload(m map[string]any, shared map[string]bool) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"issuer", "subject"} {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	if shared["username"] {
		if v, ok := m["username"]; ok {
			out["username"] = v
		}
	}
	if shared["email"] {
		if v, ok := m["email"]; ok {
			out["email"] = v
		}
	}
	return out
}
