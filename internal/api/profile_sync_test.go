package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

// profileSyncEnv wires the API against a seeded database plus the fake Keycloak
// admin from profile_completion_test.go, so the projection path is exercised
// end to end (real store, real HTTP client, real audit row).
type profileSyncEnv struct {
	t       *testing.T
	handler http.Handler
	st      *store.Store
	fake    *fakeKeycloakAdmin
}

const psIssuer = "https://iam.test/auth/realms/main"

func newProfileSyncEnv(t *testing.T, profile map[string]any) *profileSyncEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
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
		iam.iam_audit_log, iam.iam_outbox_event, iam.iam_github_identity CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	admin, fake := newFakeKeycloak(t, profile)
	handler := NewWithOptions(st, auth, Options{
		Registration: devPolicy(), Keycloak: admin, OIDCIssuer: psIssuer,
	})
	return &profileSyncEnv{t: t, handler: handler, st: st, fake: fake}
}

func (e *profileSyncEnv) post(id uuid.UUID, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+id.String()+"/profile/sync", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// psUser creates an IAM user with a bound Keycloak identity and returns its id.
func psUser(t *testing.T, st *store.Store, display, employeeID string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	u, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "ps-" + suffix, DisplayName: display,
		Email: "ps-" + suffix + "@example.edu", EmployeeID: employeeID, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := st.CreateIdentity(ctx, u.ID, psIssuer, uuid.NewString(), "keycloak", "test"); err != nil {
		t.Fatalf("create identity: %v", err)
	}
	t.Cleanup(func() { _ = st.Exec(ctx, "DELETE FROM iam.iam_user WHERE id='"+u.ID.String()+"'") })
	return u.ID
}

func psProfileOf(t *testing.T, fake *fakeKeycloakAdmin) map[string]any {
	t.Helper()
	fake.mu.Lock()
	defer fake.mu.Unlock()
	out := map[string]any{}
	raw, _ := json.Marshal(fake.profile)
	_ = json.Unmarshal(raw, &out)
	return out
}

func psAttr(profile map[string]any, key string) string {
	attrs, _ := profile["attributes"].(map[string]any)
	switch v := attrs[key].(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				return s
			}
		}
	case string:
		return v
	}
	return ""
}

// psAuditCount reads the audit trail through the admin API (the store does not
// expose ad-hoc queries) and counts PROFILE_PROJECTED rows.
func psAuditCount(t *testing.T, env *profileSyncEnv) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs?action=PROFILE_PROJECTED&limit=50", nil)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit list: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode audit: %v", err)
	}
	return len(out.Items)
}

// TestProfileSyncDryRun: a dry run reports the drift and writes nothing.
func TestProfileSyncDryRun(t *testing.T) {
	env := newProfileSyncEnv(t, map[string]any{
		"id": "s", "username": "kc", "email": "kc@example.edu", "emailVerified": true,
		"enabled": true, "firstName": "", "lastName": "",
	})
	id := psUser(t, env.st, "测试用户", "PS001")

	rec := env.post(id, `{"dry_run":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out profileSyncResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !containsString(out.Changed, "employee_id") || !containsString(out.Changed, "chinese_name") {
		t.Fatalf("changed = %v, want employee_id and chinese_name", out.Changed)
	}
	if !out.DryRun {
		t.Fatalf("dry_run flag lost")
	}
	env.fake.mu.Lock()
	puts := len(env.fake.puts)
	env.fake.mu.Unlock()
	if puts != 0 {
		t.Fatalf("dry run wrote %d profile updates", puts)
	}
	if n := psAuditCount(t, env); n != 0 {
		t.Fatalf("dry run audited %d times", n)
	}
}

// TestProfileSyncApplies: an apply writes only the drifted fields and audits.
func TestProfileSyncApplies(t *testing.T) {
	env := newProfileSyncEnv(t, map[string]any{
		"id": "s", "username": "kc", "email": "kc@example.edu", "emailVerified": true,
		"enabled": true, "firstName": "Old", "lastName": "Name",
	})
	id := psUser(t, env.st, "测试用户", "PS002")

	rec := env.post(id, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	profile := psProfileOf(t, env.fake)
	if got := psAttr(profile, "chineseName"); got != "测试用户" {
		t.Fatalf("chineseName = %q", got)
	}
	if got := psAttr(profile, "employeeId"); got != "PS002" {
		t.Fatalf("employeeId = %q", got)
	}
	if n := psAuditCount(t, env); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
}

// TestProfileSyncForeignIssuer: an identity bound to another realm is refused.
func TestProfileSyncForeignIssuer(t *testing.T) {
	env := newProfileSyncEnv(t, map[string]any{
		"id": "s", "username": "kc", "enabled": true,
	})
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	u, err := env.st.CreateUser(ctx, model.CreateUserInput{
		Username: "ps-foreign-" + suffix, DisplayName: "Foreign", Email: "f-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { _ = env.st.Exec(ctx, "DELETE FROM iam.iam_user WHERE id='"+u.ID.String()+"'") })
	if _, err := env.st.CreateIdentity(ctx, u.ID, "https://elsewhere.example/realms/main", uuid.NewString(), "keycloak", "test"); err != nil {
		t.Fatalf("create identity: %v", err)
	}

	rec := env.post(u.ID, `{}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	env.fake.mu.Lock()
	puts := len(env.fake.puts)
	env.fake.mu.Unlock()
	if puts != 0 {
		t.Fatalf("foreign issuer wrote %d updates", puts)
	}
}

// TestProfileSyncIncludesGitHub: the GitHub login is mirrored when asked for.
func TestProfileSyncIncludesGitHub(t *testing.T) {
	env := newProfileSyncEnv(t, map[string]any{
		"id": "s", "username": "kc", "enabled": true,
	})
	id := psUser(t, env.st, "测试用户", "PS003")
	if err := env.st.UpsertGitHubIdentity(context.Background(), store.GitHubIdentityInput{
		UserID: id, GitHubID: 42, Login: "octocat", Scopes: "read:user public_repo", AccessToken: []byte("tok"),
	}); err != nil {
		t.Fatalf("github identity: %v", err)
	}

	rec := env.post(id, `{"include_github":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out profileSyncResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !containsString(out.Changed, "github_login") {
		t.Fatalf("changed = %v, want github_login", out.Changed)
	}
	if got := psAttr(psProfileOf(t, env.fake), "githubLogin"); got != "octocat" {
		t.Fatalf("githubLogin = %q", got)
	}

	// Without the flag the GitHub login is not touched.
	env2 := newProfileSyncEnv(t, map[string]any{"id": "s", "username": "kc", "enabled": true})
	id2 := psUser(t, env2.st, "测试用户", "PS004")
	_ = env2.st.UpsertGitHubIdentity(context.Background(), store.GitHubIdentityInput{
		UserID: id2, GitHubID: 43, Login: "monalisa", Scopes: "read:user", AccessToken: []byte("tok"),
	})
	if rec := env2.post(id2, `{}`); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if got := psAttr(psProfileOf(t, env2.fake), "githubLogin"); got != "" {
		t.Fatalf("githubLogin written without the flag: %q", got)
	}
}

// TestProfileSyncKeycloakFailure: an unreachable admin API is a 502.
func TestProfileSyncKeycloakFailure(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/master/protocol/openid-connect/token" {
			_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":300}`))
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: broken.URL, Realm: "main", AdminRealm: "master",
		ClientID: "svc", ClientSecret: "s", HTTP: broken.Client(),
	})
	if err != nil {
		t.Fatalf("keycloak client: %v", err)
	}
	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	env := &profileSyncEnv{t: t, st: st, fake: &fakeKeycloakAdmin{},
		handler: NewWithOptions(st, auth, Options{Registration: devPolicy(), Keycloak: admin, OIDCIssuer: psIssuer})}
	id := psUser(t, st, "测试用户", "PS005")

	if rec := env.post(id, `{}`); rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}
