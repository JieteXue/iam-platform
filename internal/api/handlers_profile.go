package api

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/store"
)

// splitDisplayName best-effort splits a stored display name into first/last
// name parts (or a Chinese name) when Keycloak cannot be queried.
func splitDisplayName(display, username string) (first, last, chinese string) {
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

func (s *Server) getMyProfile(w http.ResponseWriter, r *http.Request) {
	res, err := s.provisionCaller(r)
	if err != nil {
		s.writeProvisionError(w, err)
		return
	}
	// A disabled account must not read its profile, but a pending one must:
	// the portal shows "waiting for approval" from this very response.
	if res.User.Status == "disabled" || res.User.Status == "deleted" {
		writeError(w, http.StatusForbidden, "user_disabled", "account is disabled")
		return
	}
	identity := authn.IdentityFrom(r.Context())
	// Defaults come from the IAM row so the editor still prefills when the
	// Keycloak Admin API is unreachable.
	profileFields := map[string]any{
		"first_name":   "",
		"last_name":    "",
		"chinese_name": "",
		"employee_id":  res.User.EmployeeID,
	}
	if s.keycloak != nil && strings.TrimSpace(identity.Subject) != "" {
		if p, err := s.keycloak.GetUser(r.Context(), identity.Subject); err == nil {
			profileFields = map[string]any{
				"first_name":   p.FirstName,
				"last_name":    p.LastName,
				"chinese_name": p.ChineseName(),
				"employee_id":  p.EmployeeID(),
			}
		} else {
			log.Printf("profile: keycloak lookup for %s failed: %v", identity.Subject, err)
		}
	}
	// If the Admin API is unavailable, still prefill the editor from the name we
	// already have on the IAM row instead of showing three empty fields.
	if profileFields["first_name"] == "" && profileFields["last_name"] == "" && profileFields["chinese_name"] == "" {
		first, last, chinese := splitDisplayName(res.User.DisplayName, res.User.Username)
		profileFields["first_name"] = first
		profileFields["last_name"] = last
		profileFields["chinese_name"] = chinese
	}
	userMap := userWithExtras(res.User, nil)
	if gh, err := s.store.GetGitHubIdentity(r.Context(), res.User.ID); err == nil {
		userMap["github_login"] = gh.Login
	}
	identityMap := map[string]any{
		"issuer":         identity.Issuer,
		"subject":        identity.Subject,
		"username":       identity.Username,
		"email":          identity.Email,
		"email_verified": identity.EmailVerified,
		"global_admin":   identity.GlobalAdmin,
	}
	payload := map[string]any{
		"user":            userMap,
		"profile":         profileFields,
		"created":         res.Created,
		"linked":          res.Linked,
		"invites_applied": res.InvitesApplied,
		"identity":        identityMap,
	}
	// Tell the client which credential authenticated it, so `iamctl whoami` can
	// show the token's name, scope and expiry instead of guessing.
	if identity.TokenID != "" {
		authInfo := map[string]any{
			"kind":           "pat",
			"token_id":       identity.TokenID,
			"token_name":     identity.TokenName,
			"token_prefix":   identity.TokenPrefix,
			"platform_scope": identity.TokenPlatforms,
			"scopes":         identity.Scopes,
		}
		if identity.TokenExpiresAt != nil {
			authInfo["expires_at"] = identity.TokenExpiresAt
		}
		payload["auth"] = authInfo
	} else {
		payload["auth"] = map[string]any{"kind": "session"}
	}
	if shared, declared := s.sharedAttributes(r); declared {
		payload["shared_attributes"] = sortedKeys(shared)
		payload["user"] = filterUserPayload(userMap, shared)
		payload["profile"] = filterProfilePayload(profileFields, shared)
		payload["identity"] = filterIdentityPayload(identityMap, shared)
	}
	writeJSON(w, http.StatusOK, payload)
}

type updateProfileRequest struct {
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	// Pointer so an omitted field means "keep" while an explicit "" clears it.
	ChineseName *string `json:"chinese_name"`
	EmployeeID  string  `json:"employee_id"`
}

var employeeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,64}$`)

func (s *Server) updateMyProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	var in updateProfileRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	chineseName := ""
	if in.ChineseName != nil {
		chineseName = strings.TrimSpace(*in.ChineseName)
	}
	in.EmployeeID = strings.TrimSpace(in.EmployeeID)

	// PATCH semantics: omitted fields keep their current value. Without this a
	// partial update would erase names in Keycloak and the IAM row.
	identity := authn.IdentityFrom(r.Context())
	var current keycloak.Profile
	if s.keycloak != nil && strings.TrimSpace(identity.Subject) != "" {
		if p, err := s.keycloak.GetUser(r.Context(), identity.Subject); err == nil {
			current = p
		}
	}
	if in.Username == "" {
		in.Username = user.Username
	}
	if in.FirstName == "" {
		in.FirstName = strings.TrimSpace(current.FirstName)
	}
	if in.LastName == "" {
		in.LastName = strings.TrimSpace(current.LastName)
	}
	if in.ChineseName == nil {
		chineseName = current.ChineseName()
	}
	if in.EmployeeID == "" {
		if v := current.EmployeeID(); v != "" {
			in.EmployeeID = v
		} else {
			in.EmployeeID = user.EmployeeID
		}
	}

	if !store.ValidUsername(in.Username) {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "username may use letters, digits and single hyphens only (no leading/trailing hyphen, max 39)")
		return
	}
	if len(in.FirstName) > 100 || len(in.LastName) > 100 || len(chineseName) > 100 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "names must be at most 100 characters")
		return
	}
	for _, value := range []string{in.FirstName, in.LastName, chineseName} {
		if strings.Contains(value, "@") {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "names cannot contain an email address")
			return
		}
	}
	if in.EmployeeID != "" && !employeeIDPattern.MatchString(in.EmployeeID) {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "employee_id may only use letters, digits, underscore or hyphen")
		return
	}

	taken, err := s.store.UsernameTaken(r.Context(), in.Username, user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if taken {
		writeError(w, http.StatusConflict, "username_taken", "that username is already taken")
		return
	}

	if s.keycloak != nil && strings.TrimSpace(identity.Subject) != "" {
		if err := s.keycloak.UpdateUserProfile(r.Context(), identity.Subject, keycloak.ProfileUpdate{
			Username: in.Username, FirstName: in.FirstName, LastName: in.LastName,
			ChineseName: chineseName, EmployeeID: in.EmployeeID,
		}); err != nil {
			if errors.Is(err, keycloak.ErrUsernameTaken) {
				writeError(w, http.StatusConflict, "username_taken", "that username is already taken")
				return
			}
			writeError(w, http.StatusUnprocessableEntity, "profile_rejected", err.Error())
			return
		}
		// Keycloak normalises the username (it stores them lowercased); mirror
		// what it actually saved so the IAM row never drifts from the source.
		if p, err := s.keycloak.GetUser(r.Context(), identity.Subject); err == nil && p.Username != "" {
			in.Username = p.Username
		}
	}

	display := chineseName
	if display == "" {
		display = strings.TrimSpace(in.FirstName + " " + in.LastName)
	}
	if display == "" {
		display = user.DisplayName
	}
	if display == "" {
		display = user.Username
	}
	out, err := s.store.UpdateOwnProfile(r.Context(), user.ID, in.Username, display, in.EmployeeID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": out,
		"profile": map[string]any{
			"first_name": in.FirstName, "last_name": in.LastName,
			"chinese_name": chineseName, "employee_id": in.EmployeeID,
		},
	})
}
