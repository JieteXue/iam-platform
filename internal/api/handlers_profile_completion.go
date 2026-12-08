package api

import (
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/store"
)

// The "complete your profile" flow exists for people whose sign-in identity
// has no real name or student/staff id yet (the registration policy requires
// both). It writes the missing fields into Keycloak — the source of truth for
// the profile — and then provisions the IAM row, so the account page never has
// to bounce the user into Keycloak's account console.

type profileCompletion struct {
	Required    bool     `json:"required"`
	Missing     []string `json:"missing"`
	EmployeeID  string   `json:"employee_id"`
	FirstName   string   `json:"first_name"`
	LastName    string   `json:"last_name"`
	ChineseName string   `json:"chinese_name"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
}

// profileCompletionState reads the identity provider's copy of the profile and
// reports what the registration policy is still missing.
func (s *Server) profileCompletionState(r *http.Request) (profileCompletion, bool) {
	id := authn.IdentityFrom(r.Context())
	state := profileCompletion{Username: id.Username, Email: id.Email}
	if s.keycloak == nil || strings.TrimSpace(id.Subject) == "" {
		return state, false
	}
	profile, err := s.keycloak.GetUser(r.Context(), id.Subject)
	if err != nil {
		return state, false
	}
	state.Username = firstNonEmptyString(profile.Username, id.Username)
	state.Email = firstNonEmptyString(profile.BestEmail(), id.Email)
	state.FirstName = profile.FirstName
	state.LastName = profile.LastName
	state.ChineseName = profile.ChineseName()
	state.EmployeeID = profile.EmployeeID()

	realName := strings.TrimSpace(state.ChineseName) != "" ||
		(strings.TrimSpace(state.FirstName) != "" && strings.TrimSpace(state.LastName) != "")
	if s.registration.RequireEmployeeID && !realName {
		state.Missing = append(state.Missing, "real_name")
	}
	if s.registration.RequireEmployeeID && strings.TrimSpace(state.EmployeeID) == "" {
		state.Missing = append(state.Missing, "employee_id")
	}
	state.Required = len(state.Missing) > 0
	return state, true
}

// getProfileCompletion is callable before the IAM row exists: it only reads the
// identity provider and the token.
func (s *Server) getProfileCompletion(w http.ResponseWriter, r *http.Request) {
	state, ok := s.profileCompletionState(r)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "keycloak_unavailable",
			"the identity provider profile is not reachable")
		return
	}
	writeJSON(w, http.StatusOK, state)
}

type profileCompletionRequest struct {
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	ChineseName string `json:"chinese_name"`
	EmployeeID  string `json:"employee_id"`
}

// putProfileCompletion writes the missing fields into Keycloak and provisions
// the account. It deliberately does not require a provisioned IAM user: a
// person whose row cannot be created yet is exactly who needs this.
func (s *Server) putProfileCompletion(w http.ResponseWriter, r *http.Request) {
	if s.keycloak == nil {
		writeError(w, http.StatusServiceUnavailable, "keycloak_unavailable", "the identity provider is not configured")
		return
	}
	id := authn.IdentityFrom(r.Context())
	if strings.TrimSpace(id.Subject) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing identity subject")
		return
	}
	var in profileCompletionRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.ChineseName = strings.TrimSpace(in.ChineseName)
	in.EmployeeID = strings.TrimSpace(in.EmployeeID)
	if in.ChineseName == "" && (in.FirstName == "" || in.LastName == "") {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed",
			"give a Chinese name or both first and last name")
		return
	}
	if s.registration.RequireEmployeeID {
		if !employeeIDPattern.MatchString(in.EmployeeID) {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed",
				"student/staff id must be 3-64 letters, digits, dashes or underscores")
			return
		}
	}
	if len([]rune(in.FirstName)) > 100 || len([]rune(in.LastName)) > 100 || len([]rune(in.ChineseName)) > 100 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "names must be at most 100 characters")
		return
	}
	// A disabled or pending IAM row keeps its state: completing the profile
	// must not reactivate an account an administrator has put on hold.
	if u, err := s.store.GetUserByIdentity(r.Context(), id.Issuer, id.Subject); err == nil {
		if u.Status != "active" {
			writeError(w, http.StatusForbidden, "account_not_active",
				"this account is not active; contact an administrator")
			return
		}
	} else if err != nil && err != store.ErrNotFound {
		s.fail(w, r, err)
		return
	}
	cur, err := s.keycloak.GetUser(r.Context(), id.Subject)
	if err != nil {
		writeError(w, http.StatusBadGateway, "keycloak_unavailable", err.Error())
		return
	}
	if err := s.keycloak.UpdateUserProfile(r.Context(), id.Subject, keycloak.ProfileUpdate{
		Username:    cur.Username,
		FirstName:   in.FirstName,
		LastName:    in.LastName,
		ChineseName: in.ChineseName,
		EmployeeID:  in.EmployeeID,
	}); err != nil {
		writeError(w, http.StatusBadGateway, "keycloak_unavailable", err.Error())
		return
	}
	res, err := s.provisionCaller(r)
	if err != nil {
		s.writeProvisionError(w, err)
		return
	}
	state, _ := s.profileCompletionState(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       res.User,
		"completion": state,
	})
}
