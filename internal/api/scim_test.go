package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/scim"
	"github.com/JieteXue/iam-platform/internal/store"
)

const scimBase = "/api/v1/scim/v2"

type scimEnv struct {
	t       *testing.T
	handler http.Handler
	st      *store.Store
	auth    *authn.Authenticator
}

// newSCIMEnv mirrors the production mount: /api/v1/scim/v2 behind RequireAdmin.
func newSCIMEnv(t *testing.T) *scimEnv {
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
		iam.iam_audit_log, iam.iam_outbox_event CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	seed, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if err := st.Exec(ctx, string(seed)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	srv := &Server{store: st, auth: auth}
	root := chi.NewRouter()
	root.Route("/api/v1", func(r chi.Router) {
		r.Route("/scim/v2", func(r chi.Router) {
			r.Use(auth.RequireAdmin)
			srv.scimRoutes(r)
		})
	})
	return &scimEnv{t: t, handler: root, st: st, auth: auth}
}

func (e *scimEnv) do(method, path, actor string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatalf("encode: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", scim.MediaType)
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

type scimListEnvelope struct {
	Schemas      []string          `json:"schemas"`
	TotalResults int               `json:"totalResults"`
	StartIndex   int               `json:"startIndex"`
	ItemsPerPage int               `json:"itemsPerPage"`
	Resources    []json.RawMessage `json:"Resources"`
}

func decodeSCIMBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return out
}

func scimRequireStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, want, rec.Body.String())
	}
}

func TestSCIMServiceProviderConfig(t *testing.T) {
	env := newSCIMEnv(t)

	rec := env.do(http.MethodGet, scimBase+"/ServiceProviderConfig", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/scim+json") {
		t.Fatalf("content type = %q", ct)
	}
	var cfg scim.ServiceProviderConfig
	cfg = decodeSCIMBody[scim.ServiceProviderConfig](t, rec)
	if len(cfg.Schemas) != 1 || cfg.Schemas[0] != scim.SchemaServiceProviderConfig {
		t.Fatalf("schemas = %v", cfg.Schemas)
	}
	if !cfg.Patch.Supported || cfg.Bulk.Supported || !cfg.Filter.Supported {
		t.Fatalf("unexpected capabilities: patch=%v bulk=%v filter=%v", cfg.Patch.Supported, cfg.Bulk.Supported, cfg.Filter.Supported)
	}
	if cfg.Filter.MaxResults != 200 {
		t.Fatalf("maxResults = %d", cfg.Filter.MaxResults)
	}

	rec = env.do(http.MethodGet, scimBase+"/ResourceTypes", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 2 || len(list.Resources) != 2 {
		t.Fatalf("resource types = %+v", list)
	}
	var rt scim.ResourceType
	if err := json.Unmarshal(list.Resources[0], &rt); err != nil {
		t.Fatalf("decode resource type: %v", err)
	}
	if rt.Endpoint != "/Users" && rt.Endpoint != "/Groups" {
		t.Fatalf("unexpected resource type %+v", rt)
	}
}

func TestSCIMUsersLifecycle(t *testing.T) {
	env := newSCIMEnv(t)

	body := map[string]any{
		"schemas":     []string{scim.SchemaUser},
		"userName":    "ZhangSan",
		"displayName": "张三",
		"emails":      []map[string]any{{"value": "zhangsan@example.edu", "primary": true}},
	}
	rec := env.do(http.MethodPost, scimBase+"/Users", "", body)
	scimRequireStatus(t, rec, http.StatusCreated)
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, scimBase+"/Users/") {
		t.Fatalf("location = %q", loc)
	}
	user := decodeSCIMBody[scim.User](t, rec)
	if user.ID == "" || user.UserName != "ZhangSan" || user.DisplayName != "张三" || !user.Active {
		t.Fatalf("created user = %+v", user)
	}
	if len(user.Emails) != 1 || user.Emails[0].Value != "zhangsan@example.edu" {
		t.Fatalf("emails = %+v", user.Emails)
	}
	if user.Meta.ResourceType != "User" || user.Meta.Location != scimBase+"/Users/"+user.ID {
		t.Fatalf("meta = %+v", user.Meta)
	}

	// Duplicate userName -> 409 with the SCIM uniqueness keyword.
	rec = env.do(http.MethodPost, scimBase+"/Users", "", body)
	scimRequireStatus(t, rec, http.StatusConflict)
	conflict := decodeSCIMBody[scim.Error](t, rec)
	if conflict.Schemas[0] != scim.SchemaError || conflict.Type != "uniqueness" {
		t.Fatalf("conflict error = %+v", conflict)
	}

	// Case-insensitive filter on userName and emails.value.
	for _, filter := range []string{
		`userName eq "zhangsan"`,
		`emails.value eq "ZHANGSAN@EXAMPLE.EDU"`,
	} {
		rec = env.do(http.MethodGet, scimBase+"/Users?filter="+scimQueryEscape(filter), "", nil)
		scimRequireStatus(t, rec, http.StatusOK)
		list := decodeSCIMBody[scimListEnvelope](t, rec)
		if list.TotalResults != 1 || list.ItemsPerPage != 1 || list.StartIndex != 1 {
			t.Fatalf("filter %q: %+v", filter, list)
		}
	}

	// Unsupported attributes and operators are rejected, not ignored.
	for _, filter := range []string{
		`displayName eq "张三"`,
		`userName co "zhang"`,
	} {
		rec = env.do(http.MethodGet, scimBase+"/Users?filter="+scimQueryEscape(filter), "", nil)
		scimRequireStatus(t, rec, http.StatusBadRequest)
		bad := decodeSCIMBody[scim.Error](t, rec)
		if bad.Schemas[0] != scim.SchemaError || bad.Type != "invalidFilter" {
			t.Fatalf("filter %q error = %+v", filter, bad)
		}
	}

	// PATCH displayName.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+user.ID, "", map[string]any{
		"schemas": []string{scim.SchemaPatchOp},
		"Operations": []map[string]any{
			{"op": "replace", "path": "displayName", "value": "张三丰"},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	patched := decodeSCIMBody[scim.User](t, rec)
	if patched.DisplayName != "张三丰" {
		t.Fatalf("displayName = %q", patched.DisplayName)
	}

	// PATCH /name.givenName is accepted and ignored.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+user.ID, "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "/name.givenName", "value": "San"}},
	})
	scimRequireStatus(t, rec, http.StatusOK)

	// PATCH /active false deactivates.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+user.ID, "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "/active", "value": false}},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	if got := decodeSCIMBody[scim.User](t, rec); got.Active {
		t.Fatalf("user still active after PATCH /active=false")
	}

	// Unsupported operations carry a SCIM error document.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+user.ID, "", map[string]any{
		"Operations": []map[string]any{{"op": "add", "path": "emails", "value": []map[string]any{{"value": "x@y.z"}}}},
	})
	scimRequireStatus(t, rec, http.StatusBadRequest)
	if got := decodeSCIMBody[scim.Error](t, rec); got.Schemas[0] != scim.SchemaError || got.Detail == "" {
		t.Fatalf("error doc = %+v", got)
	}

	// DELETE disables instead of deleting; the resource stays readable.
	rec = env.do(http.MethodDelete, scimBase+"/Users/"+user.ID, "", nil)
	scimRequireStatus(t, rec, http.StatusNoContent)
	rec = env.do(http.MethodGet, scimBase+"/Users/"+user.ID, "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	if got := decodeSCIMBody[scim.User](t, rec); got.Active {
		t.Fatalf("user still active after DELETE")
	}

	rec = env.do(http.MethodGet, scimBase+"/Users/00000000-0000-4000-8000-000000000000", "", nil)
	scimRequireStatus(t, rec, http.StatusNotFound)
}

func TestSCIMUserPagination(t *testing.T) {
	env := newSCIMEnv(t)

	for _, name := range []string{"page1", "page2", "page3", "page4"} {
		rec := env.do(http.MethodPost, scimBase+"/Users", "", map[string]any{"userName": name, "displayName": name})
		scimRequireStatus(t, rec, http.StatusCreated)
	}

	rec := env.do(http.MethodGet, scimBase+"/Users?count=2&startIndex=2", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 7 || list.ItemsPerPage != 2 || list.StartIndex != 2 || len(list.Resources) != 2 {
		t.Fatalf("page = %+v", list)
	}

	// count=0 returns the total only, with an empty Resources array.
	rec = env.do(http.MethodGet, scimBase+"/Users?count=0", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list = decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 7 || list.ItemsPerPage != 0 || len(list.Resources) != 0 {
		t.Fatalf("count=0 = %+v", list)
	}
	if !strings.Contains(rec.Body.String(), `"Resources":[]`) {
		t.Fatalf("Resources must be an empty array, got %s", rec.Body.String())
	}

	// Window past the end is empty but keeps the total.
	rec = env.do(http.MethodGet, scimBase+"/Users?startIndex=99", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list = decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 7 || len(list.Resources) != 0 {
		t.Fatalf("out of range = %+v", list)
	}

	// count above the maximum is clamped to 200 rather than rejected.
	rec = env.do(http.MethodGet, scimBase+"/Users?count=500", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list = decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 7 || list.ItemsPerPage != 7 {
		t.Fatalf("clamped count = %+v", list)
	}
}

func TestSCIMGroupsLifecycle(t *testing.T) {
	env := newSCIMEnv(t)
	const alice = "a1111111-1111-4111-8111-111111111111"
	const bob = "a2222222-2222-4222-8222-222222222222"
	const carol = "a3333333-3333-4333-8333-333333333333"

	rec := env.do(http.MethodPost, scimBase+"/Groups", "", map[string]any{
		"schemas":     []string{scim.SchemaGroup},
		"displayName": "HR 全员",
		"members":     []map[string]any{{"value": alice}},
	})
	scimRequireStatus(t, rec, http.StatusCreated)
	group := decodeSCIMBody[scim.Group](t, rec)
	if group.ID == "" || group.DisplayName != "HR 全员" {
		t.Fatalf("created group = %+v", group)
	}
	if len(group.Members) != 1 || group.Members[0].Value != alice {
		t.Fatalf("members = %+v", group.Members)
	}

	// add members
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": bob}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	group = decodeSCIMBody[scim.Group](t, rec)
	if len(group.Members) != 2 {
		t.Fatalf("after add members = %+v", group.Members)
	}

	// remove by value filter path
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "remove", "path": `members[value eq "` + alice + `"]`},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	group = decodeSCIMBody[scim.Group](t, rec)
	if len(group.Members) != 1 || group.Members[0].Value != bob {
		t.Fatalf("after remove members = %+v", group.Members)
	}

	// replace the whole member list
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "replace", "path": "members", "value": []map[string]any{{"value": carol}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	group = decodeSCIMBody[scim.Group](t, rec)
	if len(group.Members) != 1 || group.Members[0].Value != carol {
		t.Fatalf("after replace members = %+v", group.Members)
	}

	// filter by displayName is case-insensitive
	rec = env.do(http.MethodGet, scimBase+"/Groups?filter="+scimQueryEscape(`displayName eq "hr 全员"`), "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 1 || len(list.Resources) != 1 {
		t.Fatalf("group filter = %+v", list)
	}

	// unsupported filter on groups
	rec = env.do(http.MethodGet, scimBase+"/Groups?filter="+scimQueryEscape(`userName eq "alice"`), "", nil)
	scimRequireStatus(t, rec, http.StatusBadRequest)

	// adding an unknown member fails with a SCIM error
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": "00000000-0000-4000-8000-000000000000"}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusNotFound)

	// DELETE disables the group and it disappears from GET/List.
	rec = env.do(http.MethodDelete, scimBase+"/Groups/"+group.ID, "", nil)
	scimRequireStatus(t, rec, http.StatusNoContent)
	rec = env.do(http.MethodGet, scimBase+"/Groups/"+group.ID, "", nil)
	scimRequireStatus(t, rec, http.StatusNotFound)
	rec = env.do(http.MethodGet, scimBase+"/Groups", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list = decodeSCIMBody[scimListEnvelope](t, rec)
	for _, raw := range list.Resources {
		var g scim.Group
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("decode group: %v", err)
		}
		if g.ID == group.ID {
			t.Fatalf("disabled group still listed")
		}
	}
}

// TestSCIMMountedOnAdminAudience proves the production router exposes the
// surface at /api/v1/scim/v2 behind the global administrator middleware.
func TestSCIMMountedOnAdminAudience(t *testing.T) {
	env := newSCIMEnv(t)
	handler := New(env.st, env.auth, nil)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, scimBase+"/ServiceProviderConfig", nil))
	scimRequireStatus(t, rec, http.StatusOK)

	req := httptest.NewRequest(http.MethodGet, scimBase+"/Users?count=1", nil)
	req.Header.Set("X-IAM-Dev-User", "alice")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	scimRequireStatus(t, rec, http.StatusForbidden)
}

func TestSCIMRequiresGlobalAdmin(t *testing.T) {
	env := newSCIMEnv(t)
	rec := env.do(http.MethodGet, scimBase+"/Users", "alice", nil)
	scimRequireStatus(t, rec, http.StatusForbidden)
}

func TestSCIMInvalidBodies(t *testing.T) {
	env := newSCIMEnv(t)

	rec := env.do(http.MethodPost, scimBase+"/Users", "", map[string]any{"displayName": "no username"})
	scimRequireStatus(t, rec, http.StatusBadRequest)
	if got := decodeSCIMBody[scim.Error](t, rec); got.Schemas[0] != scim.SchemaError {
		t.Fatalf("error = %+v", got)
	}

	rec = env.do(http.MethodGet, scimBase+"/Users/not-a-uuid", "", nil)
	scimRequireStatus(t, rec, http.StatusBadRequest)

	rec = env.do(http.MethodPatch, scimBase+"/Users/"+mustSCIMUserID(t, env, "alice"), "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "unknownAttribute", "value": "x"}},
	})
	scimRequireStatus(t, rec, http.StatusBadRequest)
}

func mustSCIMUserID(t *testing.T, env *scimEnv, username string) string {
	t.Helper()
	rec := env.do(http.MethodGet, scimBase+"/Users?filter="+scimQueryEscape(`userName eq "`+username+`"`), "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	if len(list.Resources) != 1 {
		t.Fatalf("user %q not found: %+v", username, list)
	}
	var u scim.User
	if err := json.Unmarshal(list.Resources[0], &u); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	return u.ID
}

func scimQueryEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.', r == '~':
			b.WriteRune(r)
		default:
			for _, by := range []byte(string(r)) {
				b.WriteString("%")
				b.WriteString(strings.ToUpper(scimHexByte(by)))
			}
		}
	}
	return b.String()
}

func scimHexByte(b byte) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[b>>4], digits[b&0x0f]})
}
