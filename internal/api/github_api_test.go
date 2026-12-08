package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	gh "github.com/JieteXue/iam-platform/internal/github"
	"github.com/JieteXue/iam-platform/internal/secretbox"
	"github.com/JieteXue/iam-platform/internal/store"
)

type rewriteTransport struct {
	base *url.URL
	rt   http.RoundTripper
}

func (t rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c := r.Clone(r.Context())
	c.URL.Scheme = t.base.Scheme
	c.URL.Host = t.base.Host
	c.Host = t.base.Host
	return t.rt.RoundTrip(c)
}

func TestGitHubStarFlow(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity, iam.iam_platform,
		iam.iam_group, iam.iam_group_member, iam.iam_role, iam.iam_permission, iam.iam_role_permission,
		iam.iam_resource, iam.iam_group_role_binding, iam.iam_user_role_binding,
		iam.iam_audit_log, iam.iam_outbox_event, iam.iam_github_identity, iam.iam_github_oauth_state,
		iam.iam_github_repo CASCADE`); err != nil {
		t.Fatal(err)
	}
	seed, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Exec(ctx, string(seed)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddGitHubRepo(ctx, "acme", "demo", "allow", "test"); err != nil {
		t.Fatal(err)
	}

	starred := false
	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "gho_tok", "refresh_token": "gho_ref", "scope": "read:user public_repo",
			"expires_in": 3600, "token_type": "bearer",
		})
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 777, "login": "alice-gh", "avatar_url": "https://x/a.png", "html_url": "https://github.com/alice-gh"})
	})
	mux.HandleFunc("/user/starred/acme/demo", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			starred = true
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			starred = false
			w.WriteHeader(http.StatusNoContent)
		default:
			if starred {
				w.WriteHeader(http.StatusNoContent)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
		}
	})
	ghSrv := httptest.NewServer(mux)
	defer ghSrv.Close()
	base, _ := url.Parse(ghSrv.URL)
	client := gh.New("id", "secret")
	client.HTTP = &http.Client{Transport: rewriteTransport{base: base, rt: http.DefaultTransport}}
	key, _ := secretbox.New(bytes.Repeat([]byte{7}, 32))

	a, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithOptions(st, a, Options{
		Origins: []string{"http://localhost:5173"}, AuthzEngine: "sql",
		GitHub: client, GitHubTokenKey: key,
		GitHubCallbackURL:   "https://iam.test/api/v1/github/callback",
		GitHubReturnOrigins: []string{"https://iam.test"},
		PublicBaseURL:       "https://iam.test",
		Registration:        store.ProvisionPolicy{Mode: "open"},
	})

	do := func(method, path, user string, body any) *httptest.ResponseRecorder {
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
		handler.ServeHTTP(rec, req)
		return rec
	}

	// connect
	rec := do(http.MethodPost, "/api/v1/github/connect", "alice", map[string]any{"return_to": "https://iam.test/#/account"})
	if rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body.String())
	}
	var conn struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&conn)
	u, _ := url.Parse(conn.AuthorizeURL)
	if !strings.Contains(conn.AuthorizeURL, "scope=read%3Auser+public_repo") && !strings.Contains(conn.AuthorizeURL, "scope=read%3Auser%20public_repo") {
		t.Fatalf("authorize url scope wrong: %s", conn.AuthorizeURL)
	}
	state := u.Query().Get("state")
	if state == "" {
		t.Fatal("missing state")
	}

	// callback (public)
	rec = do(http.MethodGet, "/api/v1/github/callback?code=abc&state="+url.QueryEscape(state), "", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("callback: %d %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); !strings.Contains(loc, "github=connected") {
		t.Fatalf("callback location: %s", loc)
	}

	// connection
	rec = do(http.MethodGet, "/api/v1/github/connection", "alice", nil)
	var status map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&status)
	if rec.Code != http.StatusOK || status["connected"] != true || status["can_star"] != true || status["login"] != "alice-gh" {
		t.Fatalf("connection: %d %v", rec.Code, status)
	}

	// status + star + unstar
	rec = do(http.MethodGet, "/api/v1/github/starred?repo=acme/demo", "alice", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"starred":false`) {
		t.Fatalf("starred before: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPut, "/api/v1/github/starred/acme/demo", "alice", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"starred":true`) {
		t.Fatalf("star: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodDelete, "/api/v1/github/starred/acme/demo", "alice", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"starred":false`) {
		t.Fatalf("unstar: %d %s", rec.Code, rec.Body.String())
	}

	// allow-list rejection
	rec = do(http.MethodPut, "/api/v1/github/starred/other/repo", "alice", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "repo_not_allowed") {
		t.Fatalf("allow-list: %d %s", rec.Code, rec.Body.String())
	}

	// disconnect
	rec = do(http.MethodPost, "/api/v1/github/disconnect", "alice", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/github/connection", "alice", nil)
	_ = json.NewDecoder(rec.Body).Decode(&status)
	if status["connected"] != false {
		t.Fatalf("after disconnect: %v", status)
	}

	rec = do(http.MethodGet, "/api/v1/public/status", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"database"`) {
		t.Fatalf("status endpoint: %d %s", rec.Code, rec.Body.String())
	}
}
