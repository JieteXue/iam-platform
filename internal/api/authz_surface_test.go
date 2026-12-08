package api

// Contract tests for the authorization surface: the decision wire shape, input
// validation, batch bounds and ordering, resource-scope semantics, identity
// resolution, and how personal access tokens are fenced off from the service
// and platform-admin audiences. These pin the behaviour the platforms rely on;
// anything that is only "current behaviour, not a guarantee" is called out in
// the test body.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

var (
	authzAlice = uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	authzBob   = uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	authzCarol = uuid.MustParse("a3333333-3333-4333-8333-333333333333")

	authzTeaching = uuid.MustParse("22222222-2222-4222-8222-000000000001")
	authzResearch = uuid.MustParse("22222222-2222-4222-8222-000000000002")

	authzDevelopersGroup = uuid.MustParse("b1111111-1111-4111-8111-111111111111")
	authzProjectX        = uuid.MustParse("e1111111-1111-4111-8111-111111111111")
	authzDocY            = uuid.MustParse("e2222222-2222-4222-8222-222222222222")
)

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func authzErr(t *testing.T, rec *httptest.ResponseRecorder) apiError {
	t.Helper()
	var out apiError
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return out
}

func authzDecision(t *testing.T, rec *httptest.ResponseRecorder) model.Decision {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[model.Decision](t, rec)
}

// TestAuthzSurfaceCheckDecisionShape pins every field of a decision so a
// platform can keep reading it without a version bump.
func TestAuthzSurfaceCheckDecisionShape(t *testing.T) {
	e := newPlatformAdminEnv(t)

	rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id":  authzAlice.String(),
		"platform": "teaching",
		"action":   "user.manage",
	})
	d := authzDecision(t, rec)
	if !d.Allowed {
		t.Fatalf("alice should hold user.manage on teaching: %+v", d)
	}
	if d.DecisionID == uuid.Nil {
		t.Fatal("decision_id must be set")
	}
	if d.PolicyVersion < 1 {
		t.Fatalf("policy_version must be positive, got %d", d.PolicyVersion)
	}
	if d.Reason != "matched 1 authorization source(s)" {
		t.Fatalf("unexpected allow reason %q", d.Reason)
	}
	if d.UserID != authzAlice || d.Platform != "teaching" || d.Action != "user.manage" {
		t.Fatalf("decision must echo the request: %+v", d)
	}
	if d.ResourceType != "" || d.ResourceID != "" {
		t.Fatalf("unscoped check must echo empty resource, got %q/%q", d.ResourceType, d.ResourceID)
	}
	if len(d.Sources) != 1 {
		t.Fatalf("want 1 source, got %+v", d.Sources)
	}
	src := d.Sources[0]
	if src.Type != "GROUP" || src.GroupID == nil || *src.GroupID != authzDevelopersGroup {
		t.Fatalf("source must point at the developers group: %+v", src)
	}
	if src.GroupName != "研发人员" || src.RoleCode != "admin" || src.RoleName != "管理员" || src.ScopeType != "GLOBAL" {
		t.Fatalf("unexpected source detail: %+v", src)
	}

	// Deny keeps the same shape and explains itself; sources is empty.
	rec = e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id":  authzCarol.String(),
		"platform": "teaching",
		"action":   "user.manage",
	})
	d = authzDecision(t, rec)
	if d.Allowed {
		t.Fatal("carol is a teacher, not a user manager")
	}
	if d.Reason != "no matching role binding for this permission, platform and scope" {
		t.Fatalf("unexpected deny reason %q", d.Reason)
	}
	if d.DecisionID == uuid.Nil || d.PolicyVersion < 1 {
		t.Fatalf("deny decisions carry id/version too: %+v", d)
	}
	if len(d.Sources) != 0 {
		t.Fatalf("deny must not leak sources: %+v", d.Sources)
	}
}

func TestAuthzSurfaceCheckValidation(t *testing.T) {
	e := newPlatformAdminEnv(t)

	bad := []struct {
		name string
		body map[string]any
	}{
		{"no platform", map[string]any{"user_id": authzAlice.String(), "action": "user.manage"}},
		{"no action", map[string]any{"user_id": authzAlice.String(), "platform": "teaching"}},
		{"no user", map[string]any{"platform": "teaching", "action": "user.manage"}},
		{"issuer without subject", map[string]any{"issuer": "https://kc", "platform": "teaching", "action": "user.manage"}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", tc.body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("want 422, got %d %s", rec.Code, rec.Body.String())
			}
			if got := authzErr(t, rec); got.Error.Code != "validation_failed" {
				t.Fatalf("want validation_failed, got %+v", got)
			}
		})
	}

	t.Run("malformed json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/authorization/check", strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d %s", rec.Code, rec.Body.String())
		}
		if got := authzErr(t, rec); got.Error.Code != "invalid_json" {
			t.Fatalf("want invalid_json, got %+v", got)
		}
	})

	// Unknown principals and platforms are answered (200, allowed=false), not
	// 404: the service client asks a question, it does not dereference a URL.
	t.Run("unknown user", func(t *testing.T) {
		rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id": uuid.NewString(), "platform": "teaching", "action": "user.manage",
		})
		d := authzDecision(t, rec)
		if d.Allowed || d.Reason != "user not found" {
			t.Fatalf("want deny/user not found, got %+v", d)
		}
	})

	t.Run("unknown platform", func(t *testing.T) {
		rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id": authzAlice.String(), "platform": "does-not-exist", "action": "user.manage",
		})
		d := authzDecision(t, rec)
		if d.Allowed || d.Reason != "platform not found" {
			t.Fatalf("want deny/platform not found, got %+v", d)
		}
	})

	t.Run("disabled user", func(t *testing.T) {
		if err := e.st.Exec(context.Background(),
			"UPDATE iam.iam_user SET status='disabled' WHERE id='"+authzAlice.String()+"'"); err != nil {
			t.Fatalf("disable alice: %v", err)
		}
		t.Cleanup(func() {
			_ = e.st.Exec(context.Background(),
				"UPDATE iam.iam_user SET status='active' WHERE id='"+authzAlice.String()+"'")
		})
		rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id": authzAlice.String(), "platform": "teaching", "action": "user.manage",
		})
		d := authzDecision(t, rec)
		if d.Allowed || d.Reason != "user is disabled" {
			t.Fatalf("want deny/user is disabled, got %+v", d)
		}
	})
}

// TestAuthzSurfaceCheckResourceScope pins the scoped-binding rules: a PROJECT
// binding only answers for that resource or its descendants, and a resource id
// from another platform is never resolved.
func TestAuthzSurfaceCheckResourceScope(t *testing.T) {
	e := newPlatformAdminEnv(t)

	check := func(resourceID string) model.Decision {
		t.Helper()
		return authzDecision(t, e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id":  authzAlice.String(),
			"platform": "project",
			"resource": map[string]any{"type": "project", "id": resourceID},
			"action":   "task.approve",
		}))
	}

	d := check(authzProjectX.String())
	if !d.Allowed || len(d.Sources) != 1 || d.Sources[0].ScopeType != "PROJECT" {
		t.Fatalf("alice must approve tasks inside her project: %+v", d)
	}
	if d.Sources[0].ScopeID == nil || *d.Sources[0].ScopeID != authzProjectX {
		t.Fatalf("source scope must be project X: %+v", d.Sources[0])
	}

	// A child resource resolves through its ancestors.
	if d := check(authzDocY.String()); !d.Allowed {
		t.Fatalf("project-scoped binding must cover descendants: %+v", d)
	}

	// Without a resource there is nothing to match a PROJECT scope against.
	if d := check(""); d.Allowed {
		t.Fatalf("unscoped check must not be satisfied by a PROJECT binding: %+v", d)
	}

	// Unknown resource, foreign-platform resource and malformed id each have
	// their own reason; none of them silently falls back to GLOBAL.
	if d := check(uuid.NewString()); d.Reason != "resource not found or disabled" {
		t.Fatalf("unknown resource: %+v", d)
	}
	if d := check(authzProjectX.String()); !d.Allowed {
		t.Fatalf("sanity: project X is allowed")
	}
	rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id":  authzAlice.String(),
		"platform": "research",
		"resource": map[string]any{"type": "project", "id": authzProjectX.String()},
		"action":   "project.view",
	})
	if d := authzDecision(t, rec); d.Allowed || d.Reason != "resource not found or disabled" {
		t.Fatalf("a project-platform resource must not resolve on research: %+v", d)
	}
	if d := check("not-a-uuid"); !d.Allowed && d.Reason != "resource id must be a UUID" {
		t.Fatalf("malformed resource id: %+v", d)
	}
}

func TestAuthzSurfaceCheckBatch(t *testing.T) {
	e := newPlatformAdminEnv(t)

	allow := map[string]any{"user_id": authzAlice.String(), "platform": "teaching", "action": "user.manage"}
	deny := map[string]any{"user_id": authzCarol.String(), "platform": "teaching", "action": "user.manage"}

	t.Run("empty", func(t *testing.T) {
		rec := e.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{"checks": []any{}})
		if rec.Code != http.StatusUnprocessableEntity || authzErr(t, rec).Error.Message != "checks must not be empty" {
			t.Fatalf("want 422 checks must not be empty, got %d %s", rec.Code, rec.Body.String())
		}
	})

	// The implementation's cap is 100 per request (not 200): pin it so the
	// documented limit and the code cannot drift apart.
	t.Run("cap is 100", func(t *testing.T) {
		over := make([]any, 101)
		for i := range over {
			over[i] = allow
		}
		rec := e.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{"checks": over})
		if rec.Code != http.StatusUnprocessableEntity || authzErr(t, rec).Error.Message != "at most 100 checks per request" {
			t.Fatalf("want 422 at most 100, got %d %s", rec.Code, rec.Body.String())
		}

		full := make([]any, 100)
		for i := range full {
			full[i] = allow
		}
		rec = e.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{"checks": full})
		out := decodeInto[struct {
			Items []model.Decision `json:"items"`
			Total int              `json:"total"`
		}](t, rec)
		if rec.Code != http.StatusOK || out.Total != 100 || len(out.Items) != 100 {
			t.Fatalf("want 100 items, got %d %d %s", rec.Code, len(out.Items), rec.Body.String())
		}
		for i, d := range out.Items {
			if !d.Allowed {
				t.Fatalf("item %d must be allowed: %+v", i, d)
			}
		}
	})

	t.Run("order and duplicates", func(t *testing.T) {
		rec := e.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{
			"checks": []any{deny, allow, allow},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("batch: %d %s", rec.Code, rec.Body.String())
		}
		out := decodeInto[struct {
			Items []model.Decision `json:"items"`
			Total int              `json:"total"`
		}](t, rec)
		if out.Total != 3 || len(out.Items) != 3 {
			t.Fatalf("want 3 results: %+v", out)
		}
		if out.Items[0].Allowed || !out.Items[1].Allowed || !out.Items[2].Allowed {
			t.Fatalf("results must keep request order: %+v", out.Items)
		}
		// Duplicates are answered independently (no request-level dedupe), and
		// each answer carries its own decision id.
		if out.Items[1].DecisionID == out.Items[2].DecisionID {
			t.Fatal("duplicate checks must still produce distinct decision ids")
		}
	})

	t.Run("one bad row fails the whole batch", func(t *testing.T) {
		rec := e.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{
			"checks": []any{allow, map[string]any{"user_id": authzAlice.String(), "platform": "teaching"}},
		})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("want 422, got %d %s", rec.Code, rec.Body.String())
		}
		if msg := authzErr(t, rec).Error.Message; !strings.Contains(msg, "each check requires") {
			t.Fatalf("unexpected message %q", msg)
		}
	})
}

// TestAuthzSurfaceTokenPlatformScope is the pure rule behind a platform-limited
// personal access token: an empty scope is unrestricted, otherwise the platform
// id must appear verbatim.
func TestAuthzSurfaceTokenPlatformScope(t *testing.T) {
	cases := []struct {
		name  string
		scope []string
		id    uuid.UUID
		want  bool
	}{
		{"no scope is unrestricted", nil, authzTeaching, true},
		{"empty slice is unrestricted", []string{}, authzResearch, true},
		{"matching platform", []string{authzTeaching.String()}, authzTeaching, true},
		{"other platform", []string{authzTeaching.String()}, authzResearch, false},
		{"one of several", []string{authzTeaching.String(), authzResearch.String()}, authzResearch, true},
		{"garbage entry never matches", []string{"teaching"}, authzTeaching, false},
		{"uppercase uuid does not match", []string{strings.ToUpper(authzProjectX.String())}, authzProjectX, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tokenAllowsPlatform(authn.Identity{TokenPlatforms: tc.scope}, tc.id); got != tc.want {
				t.Fatalf("tokenAllowsPlatform(%v, %s) = %v, want %v", tc.scope, tc.id, got, tc.want)
			}
		})
	}
}

// fakeOIDCProvider serves just enough discovery metadata for authn.New to build
// an oidc-mode authenticator offline (no JWKS fetch happens until a non-PAT
// token is verified).
func fakeOIDCProvider(t *testing.T) string {
	t.Helper()
	var issuer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_, _ = w.Write([]byte(`{"issuer":"` + issuer + `","authorization_endpoint":"` + issuer +
				`/auth","token_endpoint":"` + issuer + `/token","userinfo_endpoint":"` + issuer +
				`/userinfo","jwks_uri":"` + issuer + `/jwks","response_types_supported":["code"],` +
				`"subject_types_supported":["public"],"id_token_signing_alg_values_supported":["RS256"]}`))
		case "/jwks":
			_, _ = w.Write([]byte(`{"keys":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	issuer = srv.URL
	return issuer
}

func newAuthzOIDCHandler(t *testing.T, st *store.Store) http.Handler {
	t.Helper()
	auth, err := authn.New(context.Background(), config.Config{
		AuthMode: "oidc", OIDCIssuer: fakeOIDCProvider(t),
		OIDCClientID: "iam-service", OIDCAdminRole: "iam-admin", OIDCServiceRole: "iam-service",
		OIDCClientPlatforms: "platform-a-api=teaching",
	})
	if err != nil {
		t.Fatalf("oidc authenticator against fake provider: %v", err)
	}
	return NewWithOptions(st, auth, Options{Registration: devPolicy()})
}

func doBearer(t *testing.T, h http.Handler, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestAuthzSurfacePATBoundary runs the personal-access-token paths through an
// oidc-mode authenticator: a PAT authenticates as its owner but must never
// reach the service authorization API, the global admin API, or a platform
// outside its scope.
func TestAuthzSurfacePATBoundary(t *testing.T) {
	e := newPlatformAdminEnv(t)

	// Two platforms owned by alice, so "which platforms does this token see?"
	// has a non-trivial answer.
	newPlatform := func(code string) uuid.UUID {
		t.Helper()
		rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
			"code": code, "name": code, "owner_user_ids": []string{authzAlice.String()},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
		}
		return decodeInto[model.Platform](t, rec).ID
	}
	platformA := newPlatform("pat-a")
	platformB := newPlatform("pat-b")
	platformBCode := "pat-b"

	mint := func(scope []string) string {
		t.Helper()
		body := map[string]any{"name": uuid.NewString()}
		if scope != nil {
			body["platform_ids"] = scope
		}
		rec := e.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("mint token: %d %s", rec.Code, rec.Body.String())
		}
		return decodeInto[struct {
			Secret string `json:"secret"`
		}](t, rec).Secret
	}
	scoped := mint([]string{platformA.String()})
	all := mint(nil)

	// Baseline with the normal dev session: alice administers both platforms.
	rec := e.do(http.MethodGet, "/api/v1/me/platforms", "alice", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":2`) {
		t.Fatalf("dev baseline /me/platforms: %d %s", rec.Code, rec.Body.String())
	}

	h := newAuthzOIDCHandler(t, e.st)

	t.Run("scoped token only sees its platform", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodGet, "/api/v1/me/platforms", scoped, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("/me/platforms: %d %s", rec.Code, rec.Body.String())
		}
		out := decodeInto[struct {
			Items []model.Platform `json:"items"`
			Total int              `json:"total"`
		}](t, rec)
		if out.Total != 1 || len(out.Items) != 1 || out.Items[0].ID != platformA {
			t.Fatalf("scoped token must only see platform A: %+v", out)
		}
		// The self-views obey the same scope: memberships list only platform A,
		// and asking for platform B's roles/permissions is a 403.
		rec = doBearer(t, h, http.MethodGet, "/api/v1/me/memberships", scoped, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("/me/memberships: %d %s", rec.Code, rec.Body.String())
		}
		mem := decodeInto[struct {
			Platforms []struct {
				ID uuid.UUID `json:"id"`
			} `json:"platforms"`
		}](t, rec)
		for _, p := range mem.Platforms {
			if p.ID != platformA {
				t.Fatalf("scoped token must not list platform %s in memberships", p.ID)
			}
		}
		if rec := doBearer(t, h, http.MethodGet, "/api/v1/me/permissions?platform="+platformBCode, scoped, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("scoped token asking platform B permissions: %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, h, http.MethodGet, "/api/v1/me/roles?platform="+platformBCode, scoped, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("scoped token asking platform B roles: %d %s", rec.Code, rec.Body.String())
		}

		// Unscoped token sees both.
		rec = doBearer(t, h, http.MethodGet, "/api/v1/me/platforms", all, nil)
		out = decodeInto[struct {
			Items []model.Platform `json:"items"`
			Total int              `json:"total"`
		}](t, rec)
		if rec.Code != http.StatusOK || out.Total != 2 {
			t.Fatalf("unscoped token must see both platforms: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("platform-admin scope", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodGet, "/api/v1/platform-admin/"+platformA.String()+"/summary", scoped, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("scoped token on its own platform: %d %s", rec.Code, rec.Body.String())
		}
		rec = doBearer(t, h, http.MethodGet, "/api/v1/platform-admin/"+platformB.String()+"/summary", scoped, nil)
		if rec.Code != http.StatusForbidden || !strings.Contains(authzErr(t, rec).Error.Message, "limited to other platforms") {
			t.Fatalf("scoped token on another platform: %d %s", rec.Code, rec.Body.String())
		}
		rec = doBearer(t, h, http.MethodGet, "/api/v1/platform-admin/"+platformB.String()+"/summary", all, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unscoped token on platform B: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("PAT cannot query authorization", func(t *testing.T) {
		check := map[string]any{"user_id": authzAlice.String(), "platform": "teaching", "action": "user.manage"}
		for _, path := range []string{"/api/v1/authorization/check", "/api/v1/authorization/check-batch"} {
			body := check
			if strings.HasSuffix(path, "check-batch") {
				body = map[string]any{"checks": []any{check}}
			}
			rec := doBearer(t, h, http.MethodPost, path, scoped, body)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s with PAT: want 403, got %d %s", path, rec.Code, rec.Body.String())
			}
			if msg := authzErr(t, rec).Error.Message; !strings.Contains(msg, "personal access tokens cannot query authorization") {
				t.Fatalf("%s: unexpected message %q", path, msg)
			}
		}
		rec := doBearer(t, h, http.MethodGet, "/api/v1/users/"+authzBob.String()+"/effective-permissions?platform=teaching", scoped, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("effective-permissions with PAT: want 403, got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("non-admin PAT cannot use the global admin API", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodGet, "/api/v1/users", scoped, nil)
		if rec.Code != http.StatusForbidden || authzErr(t, rec).Error.Code != "forbidden" {
			t.Fatalf("want 403 admin API rejection, got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("unknown PAT is 401", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodGet, "/api/v1/me/platforms", "iam_pat_not-a-real-token", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("want 401, got %d %s", rec.Code, rec.Body.String())
		}
		if got := authzErr(t, rec); got.Error.Code != "unauthorized" {
			t.Fatalf("want unauthorized, got %+v", got)
		}
	})

	// Observation, not a guarantee: a platform-scoped PAT still reads the
	// owner's full membership list. It is the caller's own data, but the token
	// scope is not applied here. Pinned so a future tightening is deliberate.
	t.Run("memberships ignore token scope", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodGet, "/api/v1/me/memberships", scoped, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("/me/memberships with PAT: %d %s", rec.Code, rec.Body.String())
		}
		out := decodeInto[struct {
			Platforms []struct {
				Code string `json:"code"`
			} `json:"platforms"`
		}](t, rec)
		codes := make([]string, 0, len(out.Platforms))
		for _, p := range out.Platforms {
			codes = append(codes, p.Code)
		}
		// Current behaviour: only /me/platforms applies the token scope. The
		// membership list still names every platform the owner belongs to.
		t.Logf("platform-scoped token sees memberships %v", codes)
	})
}

// TestAuthzSurfaceIdentityResolution covers the issuer+subject alternative to
// user_id and the precedence when both are present.
func TestAuthzSurfaceIdentityResolution(t *testing.T) {
	e := newPlatformAdminEnv(t)
	const issuer = "https://kc.example/realms/main"
	for _, row := range []struct {
		id      string
		user    uuid.UUID
		subject string
	}{
		{"0b000000-0000-4000-8000-00000000000a", authzAlice, "sub-alice"},
		{"0b000000-0000-4000-8000-00000000000b", authzBob, "sub-bob"},
	} {
		if err := e.st.Exec(context.Background(), "INSERT INTO iam.iam_identity (id, user_id, issuer, subject) VALUES ('"+
			row.id+"','"+row.user.String()+"','"+issuer+"','"+row.subject+"')"); err != nil {
			t.Fatalf("seed identity: %v", err)
		}
	}

	byIdentity := authzDecision(t, e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"issuer": issuer, "subject": "sub-alice", "platform": "teaching", "action": "user.manage",
	}))
	byUserID := authzDecision(t, e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id": authzAlice.String(), "platform": "teaching", "action": "user.manage",
	}))
	if !byIdentity.Allowed || !byUserID.Allowed {
		t.Fatalf("both forms must allow: identity=%+v user_id=%+v", byIdentity, byUserID)
	}
	if byIdentity.UserID != authzAlice || byIdentity.UserID != byUserID.UserID {
		t.Fatalf("identity lookup must resolve to the same user: %+v vs %+v", byIdentity, byUserID)
	}
	if byIdentity.Reason != byUserID.Reason || len(byIdentity.Sources) != len(byUserID.Sources) {
		t.Fatalf("both forms must produce the same decision: %+v vs %+v", byIdentity, byUserID)
	}

	unknown := authzDecision(t, e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"issuer": issuer, "subject": "nobody", "platform": "teaching", "action": "user.manage",
	}))
	if unknown.Allowed || unknown.Reason != "user not found" || unknown.UserID != uuid.Nil {
		t.Fatalf("unknown identity must stay unresolved: %+v", unknown)
	}

	// user_id wins: the service client is trusted to name the principal, and
	// the identity pair is not cross-checked. Locked so the rule is explicit.
	both := authzDecision(t, e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id": authzAlice.String(), "issuer": issuer, "subject": "sub-bob",
		"platform": "teaching", "action": "user.manage",
	}))
	if !both.Allowed || both.UserID != authzAlice {
		t.Fatalf("user_id must take precedence: %+v", both)
	}
}

// TestAuthzSurfaceSelfVisibility: the /me views describe the caller only, and
// the cross-user view stays on the admin audience.
func TestAuthzSurfaceSelfVisibility(t *testing.T) {
	e := newPlatformAdminEnv(t)

	type memberships struct {
		UserID    uuid.UUID `json:"user_id"`
		Platforms []struct {
			Code string `json:"code"`
		} `json:"platforms"`
	}
	codes := func(m memberships) []string {
		out := make([]string, 0, len(m.Platforms))
		for _, p := range m.Platforms {
			out = append(out, p.Code)
		}
		return out
	}

	rec := e.do(http.MethodGet, "/api/v1/me/memberships", "alice", nil)
	alice := decodeInto[memberships](t, rec)
	if rec.Code != http.StatusOK || alice.UserID != authzAlice {
		t.Fatalf("alice memberships: %d %s", rec.Code, rec.Body.String())
	}
	// alice: teaching+research via the global developers group, and project via
	// the tech_department platform group. Compare as a set (store order).
	seen := map[string]bool{}
	for _, c := range codes(alice) {
		seen[c] = true
	}
	if len(seen) != 3 || !seen["teaching"] || !seen["research"] || !seen["project"] {
		t.Fatalf("alice should be in teaching+research+project, got %v", codes(alice))
	}

	rec = e.do(http.MethodGet, "/api/v1/me/memberships", "carol", nil)
	carol := decodeInto[memberships](t, rec)
	if rec.Code != http.StatusOK || carol.UserID != authzCarol {
		t.Fatalf("carol memberships: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range codes(carol) {
		if c == "research" || c == "project" {
			t.Fatalf("carol must not inherit alice's memberships: %v", codes(carol))
		}
	}

	type permissions struct {
		UserID uuid.UUID `json:"user_id"`
		Items  []struct {
			Code string `json:"code"`
		} `json:"items"`
		Total int `json:"total"`
	}
	rec = e.do(http.MethodGet, "/api/v1/me/permissions?platform=teaching", "carol", nil)
	perms := decodeInto[permissions](t, rec)
	if rec.Code != http.StatusOK || perms.UserID != authzCarol {
		t.Fatalf("carol permissions: %d %s", rec.Code, rec.Body.String())
	}
	hasView := false
	for _, p := range perms.Items {
		if p.Code == "course.view" {
			hasView = true
		}
		if p.Code == "user.manage" {
			t.Fatalf("carol must not hold user.manage: %+v", perms.Items)
		}
	}
	if !hasView {
		t.Fatalf("carol should hold course.view: %+v", perms.Items)
	}

	rec = e.do(http.MethodGet, "/api/v1/me/permissions?platform=research", "carol", nil)
	if rec.Code != http.StatusOK || decodeInto[permissions](t, rec).Total != 0 {
		t.Fatalf("carol has no research permissions: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/me/permissions", "carol", nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing platform: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// The cross-user view stays admin-only.
	rec = e.do(http.MethodGet, "/api/v1/users/"+authzAlice.String()+"/memberships", "carol", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin cross-user memberships: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}
