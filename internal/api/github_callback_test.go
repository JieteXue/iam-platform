package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	gh "github.com/JieteXue/iam-platform/internal/github"
	"github.com/JieteXue/iam-platform/internal/secretbox"
	"github.com/JieteXue/iam-platform/internal/store"
)

// TestGitHubCallback* covers the OAuth round-trip security surface:
// return_to allow-list, connect validation, state single-use/expiry and the
// "failed callback writes nothing" contract.

const ghCbBase = "https://iam.test"
const ghCbPlatformOrigin = "https://rcams.example.com:18775"

var ghCbAliceID = uuid.MustParse("a1111111-1111-4111-8111-111111111111")

// --- return_to allow-list (pure unit) --------------------------------------

func TestGitHubCallbackReturnToAllowlist(t *testing.T) {
	s := &Server{publicBaseURL: ghCbBase, githubReturnOrigins: []string{ghCbPlatformOrigin}}
	cases := []struct {
		name   string
		in     string
		wantOK bool
		want   string // only when wantOK
	}{
		{"empty uses portal default", "", true, ghCbBase + "/#/account"},
		{"blank uses portal default", "   ", true, ghCbBase + "/#/account"},
		{"portal account", ghCbBase + "/#/account", true, ghCbBase + "/#/account"},
		{"portal deep link", ghCbBase + "/admin/security?tab=1", true, ghCbBase + "/admin/security?tab=1"},
		{"platform origin root", ghCbPlatformOrigin + "/", true, ghCbPlatformOrigin + "/"},
		{"platform origin callback", ghCbPlatformOrigin + "/oidc/callback", true, ghCbPlatformOrigin + "/oidc/callback"},
		{"platform origin host case-insensitive", "https://RCAMS.example.com:18775/oidc/callback", true, "https://RCAMS.example.com:18775/oidc/callback"},
		{"http on portal host", "http://iam.test/#/account", false, ""},
		{"http third party", "http://evil.example/cb", false, ""},
		{"https third party", "https://evil.example/cb", false, ""},
		{"suffix lookalike", "https://iam.test.evil.example/cb", false, ""},
		{"port lookalike", "https://rcams.example.com:18775.evil.example/cb", false, ""},
		{"other port on platform host", "https://rcams.example.com:8080/cb", false, ""},
		{"userinfo pointing elsewhere", "https://iam.test@evil.example/cb", false, ""},
		{"userinfo with password", "https://iam.test:pw@evil.example/cb", false, ""},
		{"userinfo on allowed host", "https://user@iam.test/cb", false, ""},
		{"backslash userinfo bypass", "https://evil.example\\@iam.test/cb", false, ""},
		{"protocol relative", "//evil.example/cb", false, ""},
		{"empty host", "https:///evil.example", false, ""},
		{"javascript scheme", "javascript:alert(1)", false, ""},
		{"data scheme", "data:text/html,<script>alert(1)</script>", false, ""},
		{"ftp scheme", "ftp://iam.test/cb", false, ""},
		{"fragment smuggled host", "https://evil.example#@iam.test", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := s.allowedReturnTo(context.Background(), tc.in)
			if ok != tc.wantOK {
				t.Fatalf("allowedReturnTo(%q) ok=%v want %v", tc.in, ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got != tc.want {
				t.Fatalf("allowedReturnTo(%q) = %q want %q", tc.in, got, tc.want)
			}
			// A redirect target that survives the allow-list must still be
			// pointed at an allow-listed origin by any browser.
			u, err := url.Parse(got)
			if err != nil || u.Host == "" {
				t.Fatalf("allowed return_to is not an absolute URL: %q", got)
			}
		})
	}
}

// --- harness ---------------------------------------------------------------

type ghCbTransport struct {
	base *url.URL
	rt   http.RoundTripper
}

func (t ghCbTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c := r.Clone(r.Context())
	c.URL.Scheme = t.base.Scheme
	c.URL.Host = t.base.Host
	c.Host = t.base.Host
	return t.rt.RoundTrip(c)
}

type ghCbEnv struct {
	t            *testing.T
	st           *store.Store
	handler      http.Handler
	failExchange *atomic.Bool
	userStatus   *atomic.Int32
}

func newGitHubCallbackEnv(t *testing.T) *ghCbEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity, iam.iam_platform,
		iam.iam_group, iam.iam_group_member, iam.iam_role, iam.iam_permission, iam.iam_role_permission,
		iam.iam_resource, iam.iam_group_role_binding, iam.iam_user_role_binding,
		iam.iam_audit_log, iam.iam_outbox_event, iam.iam_github_identity, iam.iam_github_oauth_state,
		iam.iam_github_repo CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	seed, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if err := st.Exec(ctx, string(seed)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	env := &ghCbEnv{t: t, st: st, failExchange: &atomic.Bool{}, userStatus: &atomic.Int32{}}
	env.userStatus.Store(http.StatusOK)

	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		if env.failExchange.Load() {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"temporarily_unavailable"}`))
			return
		}
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "gho_tok_" + r.PostFormValue("code"),
			"refresh_token": "gho_ref",
			"scope":         "read:user public_repo",
			"expires_in":    3600, "token_type": "bearer",
		})
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		if code := env.userStatus.Load(); code != http.StatusOK {
			w.WriteHeader(int(code))
			_, _ = w.Write([]byte(`{"message":"boom"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 777, "login": "alice-gh",
			"avatar_url": "https://x/a.png", "html_url": "https://github.com/alice-gh",
		})
	})
	ghSrv := httptest.NewServer(mux)
	t.Cleanup(ghSrv.Close)
	base, _ := url.Parse(ghSrv.URL)
	client := gh.New("gh-id", "gh-secret")
	client.HTTP = &http.Client{Transport: ghCbTransport{base: base, rt: http.DefaultTransport}}
	key, err := secretbox.New(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}

	a, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	env.handler = NewWithOptions(st, a, Options{
		Origins: []string{"http://localhost:5173"}, AuthzEngine: "sql",
		GitHub: client, GitHubTokenKey: key,
		GitHubCallbackURL:   ghCbBase + "/api/v1/github/callback",
		GitHubReturnOrigins: []string{ghCbPlatformOrigin},
		PublicBaseURL:       ghCbBase,
		Registration:        store.ProvisionPolicy{Mode: "open"},
	})
	return env
}

func (e *ghCbEnv) do(method, path, user string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.Header.Set("X-IAM-Dev-User", user)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *ghCbEnv) callback(query string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodGet, "/api/v1/github/callback"+query, "", nil)
}

func (e *ghCbEnv) identityExists(userID uuid.UUID) bool {
	e.t.Helper()
	_, err := e.st.GetGitHubIdentity(context.Background(), userID)
	if err == nil {
		return true
	}
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	e.t.Fatalf("get github identity: %v", err)
	return false
}

func ghCbLocation(t *testing.T, rec *httptest.ResponseRecorder) *url.URL {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d %s", rec.Code, rec.Body.String())
	}
	raw := rec.Header().Get("Location")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		t.Fatalf("bad Location %q: %v", raw, err)
	}
	return u
}

// ghCbResult reads github=<result> from a hash-route or query-string redirect.
func ghCbResult(t *testing.T, loc *url.URL) string {
	t.Helper()
	if q := loc.Query().Get("github"); q != "" {
		return q
	}
	_, frag, _ := strings.Cut(loc.String(), "#")
	fu, err := url.Parse(frag)
	if err != nil {
		return ""
	}
	return fu.Query().Get("github")
}

// --- connect ---------------------------------------------------------------

func TestGitHubCallbackConnectValidation(t *testing.T) {
	env := newGitHubCallbackEnv(t)

	// Callers without a resolvable identity never get an authorize_url.
	// (The dev harness answers 403 email_not_verified; OIDC answers 401.)
	rec := env.do(http.MethodPost, "/api/v1/github/connect", "", map[string]any{"return_to": ghCbBase + "/#/account"})
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatalf("unauth connect: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "authorize_url") {
		t.Fatal("unauthenticated connect produced an authorize_url")
	}

	// Malformed JSON.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/github/connect", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-IAM-Dev-User", "alice")
	bad := httptest.NewRecorder()
	env.handler.ServeHTTP(bad, req)
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "invalid_json") {
		t.Fatalf("bad json connect: %d %s", bad.Code, bad.Body.String())
	}

	for _, in := range []string{
		"https://evil.example/cb",
		"http://iam.test/#/account",
		"javascript:alert(1)",
		"https://rcams.example.com:18775.evil.example/cb",
		"//evil.example/cb",
	} {
		rec := env.do(http.MethodPost, "/api/v1/github/connect", "alice", map[string]any{"return_to": in})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "invalid_return_to") {
			t.Fatalf("connect(%q): %d %s", in, rec.Code, rec.Body.String())
		}
	}
	// Rejected return_to must not have burned any state.
	if strings.Contains(env.do(http.MethodPost, "/api/v1/github/connect", "alice", map[string]any{"return_to": "x"}).Body.String(), "authorize_url") {
		t.Fatal("invalid return_to produced an authorize_url")
	}

	for _, in := range []string{ghCbBase + "/#/account", ghCbPlatformOrigin + "/oidc/callback"} {
		rec := env.do(http.MethodPost, "/api/v1/github/connect", "alice", map[string]any{"return_to": in})
		if rec.Code != http.StatusOK {
			t.Fatalf("connect(%q): %d %s", in, rec.Code, rec.Body.String())
		}
		var out struct {
			AuthorizeURL string `json:"authorize_url"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode connect: %v", err)
		}
		u, err := url.Parse(out.AuthorizeURL)
		if err != nil || u.Host != "github.com" || u.Path != "/login/oauth/authorize" {
			t.Fatalf("authorize_url %q: %v", out.AuthorizeURL, err)
		}
		q := u.Query()
		if q.Get("client_id") != "gh-id" {
			t.Fatalf("authorize client_id = %q", q.Get("client_id"))
		}
		if q.Get("redirect_uri") != ghCbBase+"/api/v1/github/callback" {
			t.Fatalf("authorize redirect_uri = %q", q.Get("redirect_uri"))
		}
		if q.Get("scope") != "read:user public_repo" {
			t.Fatalf("authorize scope = %q", q.Get("scope"))
		}
		if q.Get("allow_signup") != "false" {
			t.Fatalf("authorize allow_signup = %q", q.Get("allow_signup"))
		}
		st := q.Get("state")
		if len(st) < 32 {
			t.Fatalf("authorize state too short: %q", st)
		}
		if strings.Contains(out.AuthorizeURL, "gh-secret") {
			t.Fatal("authorize_url leaked the client secret")
		}
	}
}

// --- state lifecycle -------------------------------------------------------

func TestGitHubCallbackStateSingleUse(t *testing.T) {
	env := newGitHubCallbackEnv(t)
	ctx := context.Background()
	const state = "cbstate-single-use-0001"
	if err := env.st.CreateGitHubOAuthState(ctx, state, ghCbAliceID, ghCbPlatformOrigin+"/oidc/callback"); err != nil {
		t.Fatalf("create state: %v", err)
	}

	rec := env.callback("?code=good&state=" + state)
	loc := ghCbLocation(t, rec)
	if got := ghCbResult(t, loc); got != "connected" {
		t.Fatalf("first callback result = %q (loc %s)", got, loc)
	}
	if loc.Scheme+"://"+loc.Host != ghCbPlatformOrigin {
		t.Fatalf("callback did not return to the requested origin: %s", loc)
	}
	if !env.identityExists(ghCbAliceID) {
		t.Fatal("successful callback did not store a GitHub identity")
	}

	// Replaying the same state must fail and must not touch the stored identity.
	before, _ := env.st.GetGitHubIdentity(ctx, ghCbAliceID)
	rec = env.callback("?code=other&state=" + state)
	loc = ghCbLocation(t, rec)
	if got := ghCbResult(t, loc); got != "error" {
		t.Fatalf("replayed state result = %q want error (loc %s)", got, loc)
	}
	if loc.Host != "iam.test" {
		t.Fatalf("error redirect left the portal origin: %s", loc)
	}
	after, _ := env.st.GetGitHubIdentity(ctx, ghCbAliceID)
	if after.Login != before.Login || after.GitHubID != before.GitHubID {
		t.Fatalf("replay mutated the identity: before=%v after=%v", before, after)
	}
}

func TestGitHubCallbackRejectsExpiredState(t *testing.T) {
	env := newGitHubCallbackEnv(t)
	ctx := context.Background()
	const state = "cbstate-expired-0001"
	if err := env.st.CreateGitHubOAuthState(ctx, state, ghCbAliceID, ghCbBase+"/#/account"); err != nil {
		t.Fatalf("create state: %v", err)
	}
	// 11 minutes old: outside the documented 10 minute window.
	if err := env.st.Exec(ctx, `UPDATE iam.iam_github_oauth_state
		SET created_at = now() - interval '11 minutes' WHERE state = '`+state+`'`); err != nil {
		t.Fatalf("backdate state: %v", err)
	}

	loc := ghCbLocation(t, env.callback("?code=good&state="+state))
	if got := ghCbResult(t, loc); got != "error" {
		t.Fatalf("expired state result = %q want error", got)
	}
	if env.identityExists(ghCbAliceID) {
		t.Fatal("expired state still wrote a GitHub identity")
	}
}

// --- failure paths ---------------------------------------------------------

func TestGitHubCallbackFailuresAreSafe(t *testing.T) {
	env := newGitHubCallbackEnv(t)
	ctx := context.Background()

	// Missing code / state, unknown state, and attacker-controlled state.
	tests := []struct {
		name  string
		query string
	}{
		{"missing everything", ""},
		{"missing code", "?state=whatever"},
		{"missing state", "?code=good"},
		{"unknown state", "?code=good&state=" + "forged-state-value"},
		{"github error param", "?error=access_denied&error_description=x&state=forged"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.callback(tc.query)
			loc := ghCbLocation(t, rec)
			if got := ghCbResult(t, loc); got != "error" {
				t.Fatalf("result = %q want error", got)
			}
			if loc.Scheme != "https" || loc.Host != "iam.test" {
				t.Fatalf("error redirect not pinned to the portal: %s", loc)
			}
			if strings.Contains(loc.String(), "forged") || strings.Contains(loc.String(), "access_denied") {
				t.Fatalf("error redirect echoed attacker input: %s", loc)
			}
		})
	}
	if env.identityExists(ghCbAliceID) {
		t.Fatal("rejected callback wrote an identity")
	}

	// Exchange failure: a valid state must be burned but nothing stored.
	const st1 = "cbstate-exchange-fail"
	if err := env.st.CreateGitHubOAuthState(ctx, st1, ghCbAliceID, ghCbPlatformOrigin+"/oidc/callback"); err != nil {
		t.Fatalf("create state: %v", err)
	}
	env.failExchange.Store(true)
	loc := ghCbLocation(t, env.callback("?code=good&state="+st1))
	if got := ghCbResult(t, loc); got != "error" {
		t.Fatalf("exchange failure result = %q want error", got)
	}
	if loc.Scheme+"://"+loc.Host != ghCbPlatformOrigin {
		t.Fatalf("exchange failure did not return to the platform origin: %s", loc)
	}
	if env.identityExists(ghCbAliceID) {
		t.Fatal("exchange failure wrote an identity")
	}
	env.failExchange.Store(false)
	// The burned state cannot be retried, even once GitHub recovers.
	if got := ghCbResult(t, ghCbLocation(t, env.callback("?code=good&state="+st1))); got != "error" {
		t.Fatalf("state survived a failed exchange: %q", got)
	}

	// /user failure after a successful token exchange: still nothing stored.
	const st2 = "cbstate-user-fail"
	if err := env.st.CreateGitHubOAuthState(ctx, st2, ghCbAliceID, ghCbBase+"/#/account"); err != nil {
		t.Fatalf("create state: %v", err)
	}
	env.userStatus.Store(http.StatusInternalServerError)
	loc = ghCbLocation(t, env.callback("?code=good&state="+st2))
	if got := ghCbResult(t, loc); got != "error" {
		t.Fatalf("/user failure result = %q want error", got)
	}
	if env.identityExists(ghCbAliceID) {
		t.Fatal("/user failure wrote an identity")
	}
	env.userStatus.Store(http.StatusOK)
}

// TestGitHubCallbackUnavailableWithoutVault pins the "no key => no flow" gate.
func TestGitHubCallbackUnavailableWithoutVault(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()
	a, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	handler := NewWithOptions(st, a, Options{Origins: []string{"http://localhost:5173"}})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/github/callback?code=c&state=s", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "github_unavailable") {
		t.Fatalf("callback without vault: %d %s", rec.Code, rec.Body.String())
	}
}
