package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/store"
)

var (
	errGitHubNotConfigured = errors.New("github is not configured on this server")
	errGitHubNotConnected  = errors.New("github is not connected")
	errGitHubReconnect     = errors.New("github token is no longer valid; reconnect required")
	errGitHubRateLimited   = errors.New("github rate limit reached")
	errGitHubSSORequired   = errors.New("github organization requires SAML SSO authorization")
	errRepoNotAllowed      = errors.New("repository is not in the IAM allow-list")
	errRepoBlocked         = errors.New("this repository is blocked by IAM policy")
	errStarQuotaExceeded   = errors.New("daily GitHub star limit reached")
)

func (s *Server) githubReady(w http.ResponseWriter) bool {
	if s.github == nil || !s.github.Configured() || s.githubTokenKey == nil {
		writeError(w, http.StatusServiceUnavailable, "github_unavailable", errGitHubNotConfigured.Error())
		return false
	}
	return true
}
func (s *Server) githubFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errGitHubNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "github_unavailable", err.Error())
	case errors.Is(err, errGitHubNotConnected):
		writeError(w, http.StatusConflict, "github_not_connected", err.Error())
	case errors.Is(err, errGitHubReconnect):
		writeError(w, http.StatusConflict, "github_reconnect_required", err.Error())
	case errors.Is(err, errGitHubRateLimited):
		writeError(w, http.StatusTooManyRequests, "github_rate_limited", err.Error())
	case errors.Is(err, errGitHubSSORequired):
		writeError(w, http.StatusConflict, "github_sso_required", err.Error())
	case errors.Is(err, errRepoNotAllowed):
		writeError(w, http.StatusForbidden, "repo_not_allowed", err.Error())
	case errors.Is(err, errRepoBlocked):
		writeError(w, http.StatusForbidden, "repo_blocked", err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "repository not found or not starred")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "github_already_linked", "this GitHub account is already linked to another IAM user")
	default:
		s.fail(w, r, err)
	}
}

// originOf normalises an origin for comparison: lower-case scheme and host,
// default ports dropped, so https://IAM.TEST:443 matches https://iam.test.
func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host
}

// allowedReturnTo accepts a redirect only when its origin is IAM's own, one
// listed in GITHUB_RETURN_ORIGINS (break-glass), or an origin the caller's
// platform already registered for OIDC sign-in. The last case lets platform
// administrators self-serve GitHub Connect without editing server env.
func (s *Server) allowedReturnTo(ctx context.Context, raw string) (string, bool) {
	def := s.publicBaseURL + "/#/account"
	if strings.TrimSpace(raw) == "" {
		return def, true
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", false
	}
	origin := originOf(raw)
	if origin == "" {
		return "", false
	}
	// IAM's own portal is trusted as configured, whatever scheme it uses
	// internally; every other origin must be HTTPS outside localhost.
	if origin == originOf(s.publicBaseURL) {
		return raw, true
	}
	if !returnOriginSchemeOK(origin) {
		return "", false
	}
	for _, o := range s.githubReturnOrigins {
		if originOf(o) == origin {
			return raw, true
		}
	}
	for _, platformID := range s.callerPlatforms(ctx) {
		for _, o := range s.platformOIDCOrigins(ctx, platformID) {
			if o == origin {
				return raw, true
			}
		}
	}
	return "", false
}
func randomState() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// githubConnect asks IAM to start the GitHub OAuth round-trip. The browser is
// signed in, so the caller is known; the returned URL is opened top-level.
func (s *Server) githubConnect(w http.ResponseWriter, r *http.Request) {
	if !s.githubReady(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	var in struct {
		ReturnTo string `json:"return_to"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	returnTo, ok := s.allowedReturnTo(r.Context(), in.ReturnTo)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "invalid_return_to", "return_to origin is not allowed")
		return
	}
	state, err := randomState()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.CreateGitHubOAuthState(r.Context(), state, user.ID, returnTo); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"authorize_url": s.github.AuthorizeURL(state, s.githubCallbackURLValue()),
	})
}

// githubCallback is public: the signed single-use state names the IAM user.
func (s *Server) githubCallback(w http.ResponseWriter, r *http.Request) {
	if !s.githubReady(w) {
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if state == "" {
		s.githubRedirect(w, s.publicBaseURL+"/#/account", "error")
		return
	}
	// The state is burned even when the user refused on GitHub (?error=...) or
	// the code is missing, so it cannot be replayed and the embedding platform
	// still receives the redirect it asked for.
	userID, returnTo, err := s.store.ConsumeGitHubOAuthState(r.Context(), state)
	if err != nil {
		s.githubRedirect(w, s.publicBaseURL+"/#/account", "error")
		return
	}
	if code == "" {
		s.githubRedirect(w, returnTo, "error")
		return
	}
	tok, err := s.github.Exchange(r.Context(), code, s.githubCallbackURLValue())
	if err != nil {
		s.githubRedirect(w, returnTo, "error")
		return
	}
	ghUser, err := s.github.User(r.Context(), tok.AccessToken)
	if err != nil {
		s.githubRedirect(w, returnTo, "error")
		return
	}
	access, err := s.githubTokenKey.Seal([]byte(tok.AccessToken))
	if err != nil {
		s.githubRedirect(w, returnTo, "error")
		return
	}
	var refresh []byte
	if tok.RefreshToken != "" {
		refresh, _ = s.githubTokenKey.Seal([]byte(tok.RefreshToken))
	}
	now := time.Now()
	var accessExp, refreshExp *time.Time
	if tok.ExpiresIn > 0 {
		t := now.Add(time.Duration(tok.ExpiresIn) * time.Second)
		accessExp = &t
	}
	if tok.RefreshExpiresIn > 0 {
		t := now.Add(time.Duration(tok.RefreshExpiresIn) * time.Second)
		refreshExp = &t
	}
	if err := s.store.UpsertGitHubIdentity(r.Context(), store.GitHubIdentityInput{
		UserID: userID, GitHubID: ghUser.ID, Login: ghUser.Login,
		AccessToken: access, RefreshToken: refresh, AccessExpiresAt: accessExp, RefreshExpiresAt: refreshExp, Scopes: tok.Scope,
	}); err != nil {
		s.githubRedirect(w, returnTo, "error")
		return
	}
	// Keep the Keycloak federated identity in sync so the console/admin views
	// still show "GitHub @login" for this account.
	if s.keycloak != nil {
		issuer, subject, ierr := s.store.PrimaryIdentity(r.Context(), userID)
		if ierr == nil && (s.oidcIssuer == "" || strings.TrimRight(issuer, "/") == s.oidcIssuer) {
			_ = s.keycloak.DeleteFederatedIdentity(r.Context(), subject, "github")
			_ = s.keycloak.LinkFederatedIdentity(r.Context(), subject, "github", itoa(ghUser.ID), ghUser.Login)
		}
	}
	s.store.RecordGitHubAudit(r.Context(), "github", "GITHUB_LINKED", userID, map[string]any{"login": ghUser.Login})
	s.mirrorGitHubLogin(r, userID, ghUser.Login)
	s.githubRedirect(w, returnTo, "connected")
}
func (s *Server) githubRedirect(w http.ResponseWriter, returnTo, result string) {
	http.Redirect(w, &http.Request{}, withResult(returnTo, result), http.StatusFound)
}

// withResult appends github=<result> to a hash-route URL (#/account) or to the
// query string for plain URLs, so single-page routers keep their route.
func withResult(raw, result string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.Fragment != "" {
		sep := "?"
		if strings.Contains(u.Fragment, "?") {
			sep = "&"
		}
		u.Fragment = u.Fragment + sep + "github=" + url.QueryEscape(result)
		return u.String()
	}
	q := u.Query()
	q.Set("github", result)
	u.RawQuery = q.Encode()
	return u.String()
}
