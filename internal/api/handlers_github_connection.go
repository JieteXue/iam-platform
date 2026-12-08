package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

func (s *Server) githubCallbackURLValue() string {
	if s.githubCallbackURL != "" {
		return s.githubCallbackURL
	}
	return s.publicBaseURL + "/api/v1/github/callback"
}
func itoa(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = digits[v%10]
		v /= 10
	}
	return string(b[i:])
}
func (s *Server) githubConnection(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	out := map[string]any{
		"configured": s.github != nil && s.github.Configured() && s.githubTokenKey != nil,
		"connected":  false, "login": "", "avatar_url": "", "profile_url": "",
		"scopes": "", "can_star": false, "needs_reconnect": false,
		"legacy_connected": false, "legacy_login": "",
	}
	id, err := s.store.GetGitHubIdentity(r.Context(), user.ID)
	if err == nil {
		out["connected"] = true
		out["login"] = id.Login
		out["avatar_url"] = "https://github.com/" + id.Login + ".png?size=64"
		out["profile_url"] = "https://github.com/" + id.Login
		out["scopes"] = id.Scopes
		out["needs_reconnect"] = id.NeedsReconnect
		out["can_star"] = !id.NeedsReconnect && hasScope(id.Scopes, "public_repo")
	} else if !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	if out["connected"] == true {
		if used, err := s.store.GitHubStarUsage(r.Context(), user.ID); err == nil {
			remaining := -1
			if s.githubStarDailyCap > 0 {
				remaining = s.githubStarDailyCap - used
				if remaining < 0 {
					remaining = 0
				}
			}
			out["star_quota"] = map[string]any{
				"limit": s.githubStarDailyCap, "used": used, "remaining": remaining,
			}
		}
	}
	// Legacy Keycloak-only link (no token yet): show it so the UI can ask for a reconnect.
	if legacyLogin, ok := s.legacyGitHubLogin(r.Context(), user); ok {
		out["legacy_connected"] = true
		out["legacy_login"] = legacyLogin
		if out["login"] == "" {
			out["login"] = legacyLogin
			out["avatar_url"] = "https://github.com/" + legacyLogin + ".png?size=64"
			out["profile_url"] = "https://github.com/" + legacyLogin
		}
	}
	writeJSON(w, http.StatusOK, out)
}
func (s *Server) legacyGitHubLogin(ctx context.Context, user model.User) (string, bool) {
	if s.keycloak == nil {
		return "", false
	}
	kcID, err := s.keycloakUserID(ctx, user)
	if err != nil || kcID == "" {
		return "", false
	}
	items, err := s.keycloak.FederatedIdentities(ctx, kcID)
	if err != nil {
		return "", false
	}
	for _, it := range items {
		if it.Provider == "github" && it.Username != "" {
			return it.Username, true
		}
	}
	return "", false
}
func (s *Server) githubDisconnect(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	_ = s.store.DeleteGitHubIdentity(r.Context(), user.ID)
	if s.keycloak != nil {
		if issuer, subject, err := s.store.PrimaryIdentity(r.Context(), user.ID); err == nil &&
			(s.oidcIssuer == "" || strings.TrimRight(issuer, "/") == s.oidcIssuer) {
			_ = s.keycloak.DeleteFederatedIdentity(r.Context(), subject, "github")
		}
	}
	s.store.RecordGitHubAudit(r.Context(), user.Username, "GITHUB_UNLINKED", user.ID, nil)
	s.mirrorGitHubLogin(r, user.ID, "")
	w.WriteHeader(http.StatusNoContent)
}

// mirrorGitHubLogin keeps the Keycloak attribute in step with the binding so a
// platform that asks for github_login can receive it as a token claim.
func (s *Server) mirrorGitHubLogin(r *http.Request, userID uuid.UUID, login string) {
	if s.keycloak == nil {
		return
	}
	issuer, subject, err := s.store.PrimaryIdentity(r.Context(), userID)
	if err != nil || (s.oidcIssuer != "" && strings.TrimRight(issuer, "/") != strings.TrimRight(s.oidcIssuer, "/")) {
		return
	}
	if err := s.keycloak.SetUserAttribute(r.Context(), subject, "githubLogin", login); err != nil {
		log.Printf("github: mirror login claim for %s: %v", userID, err)
	}
}
func (s *Server) githubToken(ctx context.Context, userID uuid.UUID) (string, error) {
	id, err := s.store.GetGitHubIdentity(ctx, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", errGitHubNotConnected
		}
		return "", err
	}
	if id.NeedsReconnect {
		return "", errGitHubReconnect
	}
	if id.AccessExpiresAt != nil && id.AccessExpiresAt.Before(time.Now().Add(60*time.Second)) {
		if len(id.RefreshToken) == 0 {
			_ = s.store.SetGitHubNeedsReconnect(ctx, userID, true)
			return "", errGitHubReconnect
		}
		refresh, err := s.githubTokenKey.Open(id.RefreshToken)
		if err != nil {
			_ = s.store.SetGitHubNeedsReconnect(ctx, userID, true)
			return "", errGitHubReconnect
		}
		tok, err := s.github.Refresh(ctx, string(refresh))
		if err != nil {
			_ = s.store.SetGitHubNeedsReconnect(ctx, userID, true)
			return "", errGitHubReconnect
		}
		access, _ := s.githubTokenKey.Seal([]byte(tok.AccessToken))
		var newRefresh []byte
		if tok.RefreshToken != "" {
			newRefresh, _ = s.githubTokenKey.Seal([]byte(tok.RefreshToken))
		}
		var accessExp, refreshExp *time.Time
		now := time.Now()
		if tok.ExpiresIn > 0 {
			t := now.Add(time.Duration(tok.ExpiresIn) * time.Second)
			accessExp = &t
		}
		if tok.RefreshExpiresIn > 0 {
			t := now.Add(time.Duration(tok.RefreshExpiresIn) * time.Second)
			refreshExp = &t
		}
		_ = s.store.UpdateGitHubTokens(ctx, userID, access, newRefresh, accessExp, refreshExp, tok.Scope)
		s.store.RecordGitHubAudit(ctx, "github", "GITHUB_TOKEN_REFRESHED", userID, nil)
		return tok.AccessToken, nil
	}
	plain, err := s.githubTokenKey.Open(id.AccessToken)
	if err != nil {
		_ = s.store.SetGitHubNeedsReconnect(ctx, userID, true)
		return "", errGitHubReconnect
	}
	return string(plain), nil
}
