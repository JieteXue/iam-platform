package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/store"
)

// The IAM row is the single upstream for profile data; Keycloak keeps a
// projection that every IAM client reads at sign-in. This endpoint re-projects
// one user's IAM row onto Keycloak, so drift (a stale name, a missing staff id)
// can be repaired without opening the Keycloak console.

type profileSyncRequest struct {
	DryRun        bool `json:"dry_run"`
	IncludeGitHub bool `json:"include_github"`
}

type profileSyncResult struct {
	Subject string            `json:"subject"`
	Changed []string          `json:"changed"`
	DryRun  bool              `json:"dry_run"`
	Profile map[string]string `json:"profile"`
}

// syncUserProfile compares the IAM row with the Keycloak profile and only
// touches fields where IAM has a value that differs. An empty IAM value means
// "nothing known upstream", so the existing Keycloak value is left alone.
// The username is never changed here: renaming goes through the profile editor.
func (s *Server) syncUserProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if s.keycloak == nil {
		writeError(w, http.StatusServiceUnavailable, "keycloak_unavailable", "the identity provider is not configured")
		return
	}
	var in profileSyncRequest
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	_ = r.Body.Close()
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
	}
	ctx := r.Context()
	u, err := s.store.GetUser(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	issuer, subject, err := s.store.PrimaryIdentity(ctx, id)
	if err != nil || strings.TrimSpace(subject) == "" {
		writeError(w, http.StatusUnprocessableEntity, "identity_not_managed",
			"this account has no sign-in identity bound to the IAM identity provider")
		return
	}
	if s.oidcIssuer != "" && strings.TrimRight(issuer, "/") != s.oidcIssuer {
		writeError(w, http.StatusUnprocessableEntity, "identity_not_managed",
			"this account signs in through another identity provider; its profile is not managed here")
		return
	}
	cur, err := s.keycloak.GetUser(ctx, subject)
	if err != nil {
		writeError(w, http.StatusBadGateway, "keycloak_unavailable", "the identity provider could not be read")
		return
	}

	first, last, chinese := splitDisplayName(u.DisplayName, u.Username)
	projected := map[string]string{
		"first_name":   cur.FirstName,
		"last_name":    cur.LastName,
		"chinese_name": cur.ChineseName(),
		"employee_id":  cur.EmployeeID(),
		"email":        cur.BestEmail(),
		"github_login": cur.FirstAttribute("githubLogin"),
	}
	expected := []struct{ name, upstream, current string }{
		{"first_name", first, cur.FirstName},
		{"last_name", last, cur.LastName},
		{"chinese_name", chinese, cur.ChineseName()},
		{"employee_id", u.EmployeeID, cur.EmployeeID()},
		{"email", u.Email, cur.BestEmail()},
	}
	changed := []string{}
	for _, f := range expected {
		want := strings.TrimSpace(f.upstream)
		if want == "" || strings.EqualFold(want, strings.TrimSpace(f.current)) {
			continue
		}
		changed = append(changed, f.name)
		projected[f.name] = want
	}
	githubLogin := ""
	if in.IncludeGitHub {
		gh, err := s.store.GetGitHubIdentity(ctx, id)
		switch {
		case err == nil:
			githubLogin = strings.TrimSpace(gh.Login)
			if githubLogin != "" && !strings.EqualFold(githubLogin, projected["github_login"]) {
				changed = append(changed, "github_login")
				projected["github_login"] = githubLogin
			}
		case !errors.Is(err, store.ErrNotFound):
			s.fail(w, r, err)
			return
		}
	}

	if !in.DryRun && len(changed) > 0 {
		upd := keycloak.ProfileUpdate{
			Username:    cur.Username,
			FirstName:   cur.FirstName,
			LastName:    cur.LastName,
			ChineseName: cur.ChineseName(),
			EmployeeID:  cur.EmployeeID(),
			Email:       cur.BestEmail(),
		}
		for _, name := range changed {
			switch name {
			case "first_name":
				upd.FirstName = projected["first_name"]
			case "last_name":
				upd.LastName = projected["last_name"]
			case "chinese_name":
				upd.ChineseName = projected["chinese_name"]
			case "employee_id":
				upd.EmployeeID = projected["employee_id"]
			case "email":
				upd.Email = projected["email"]
				verified := u.EmailVerified
				upd.EmailVerified = &verified
			}
		}
		if err := s.keycloak.UpdateUserProfile(ctx, subject, upd); err != nil {
			writeError(w, http.StatusBadGateway, "keycloak_unavailable", "the identity provider rejected the update")
			return
		}
		if containsString(changed, "github_login") {
			if err := s.keycloak.SetUserAttribute(ctx, subject, "githubLogin", githubLogin); err != nil {
				writeError(w, http.StatusBadGateway, "keycloak_unavailable", "the identity provider rejected the update")
				return
			}
		}
		_ = s.store.RecordAudit(ctx, authn.Actor(ctx), "PROFILE_PROJECTED", "USER", id,
			map[string]any{"source": "admin-sync", "changed": changed})
	}

	writeJSON(w, http.StatusOK, profileSyncResult{
		Subject: subject, Changed: changed, DryRun: in.DryRun, Profile: projected,
	})
}
