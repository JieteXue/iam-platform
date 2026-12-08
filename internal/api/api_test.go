package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/store"
)

func TestDevAPI(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()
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
	handler := New(st, auth, []string{"http://localhost:5173"})

	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodGet, "/api/v1/users", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list users: %d %s", rec.Code, rec.Body.String())
	}

	checkBody := map[string]any{
		"user_id":  "a1111111-1111-4111-8111-111111111111",
		"platform": "teaching",
		"resource": map[string]any{"type": "", "id": ""},
		"action":   "user.manage",
	}
	rec = do(http.MethodPost, "/api/v1/authorization/check", checkBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
	}
	var decision struct {
		Allowed bool `json:"allowed"`
		Sources []struct {
			GroupName string `json:"group_name"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decision); err != nil {
		t.Fatalf("decode decision: %v", err)
	}
	if !decision.Allowed || len(decision.Sources) == 0 || decision.Sources[0].GroupName != "研发人员" {
		t.Fatalf("unexpected decision: %s", rec.Body.String())
	}

	// A platform group cannot be bound to another platform.
	rec = do(http.MethodPost, "/api/v1/group-role-bindings", map[string]any{
		"group_id":    "b3333333-3333-4333-8333-333333333333",
		"platform_id": "22222222-2222-4222-8222-000000000002",
		"role_id":     "c2020202-0000-4000-8000-000000000001",
		"scope":       map[string]any{"type": "GLOBAL"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for cross-platform group binding, got %d %s", rec.Code, rec.Body.String())
	}

	rec = do(http.MethodGet, "/api/v1/users/a1111111-1111-4111-8111-111111111111/effective-permissions?platform=teaching", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("effective permissions: %d %s", rec.Code, rec.Body.String())
	}
	var perms struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &perms); err != nil {
		t.Fatalf("decode perms: %v", err)
	}
	found := false
	for _, p := range perms.Items {
		if p.Code == "user.manage" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected user.manage in effective permissions: %s", rec.Body.String())
	}

	// Prometheus metrics
	rec = do(http.MethodGet, "/metrics", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: %d %s", rec.Code, rec.Body.String())
	}
	metricsBody := rec.Body.String()
	for _, needle := range []string{
		`iam_authorization_checks_total{result="allow"}`,
		`iam_outbox_events{status="pending"}`,
		`iam_policy_version`,
	} {
		if !strings.Contains(metricsBody, needle) {
			t.Fatalf("metrics missing %q", needle)
		}
	}

	// Authorization cache hit
	cached := NewWithOptions(st, auth, Options{
		Origins:     []string{"http://localhost:5173"},
		AuthzEngine: "sql",
		Cache:       cache.NewMemory(),
		CacheTTL:    time.Minute,
	})
	for i := 0; i < 2; i++ {
		var bodyBuf bytes.Buffer
		_ = json.NewEncoder(&bodyBuf).Encode(checkBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/authorization/check", &bodyBuf)
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		cached.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("cached check %d: %d %s", i, rr.Code, rr.Body.String())
		}
	}
	reqMetrics := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	cached.ServeHTTP(rr, reqMetrics)
	if !strings.Contains(rr.Body.String(), `iam_authz_cache_total{result="hit"}`) {
		t.Fatal("expected a cache hit metric")
	}

	// Cache invalidation: removing the group membership must invalidate the
	// cached ALLOW for teaching user.manage.
	groupID := uuid.MustParse("b1111111-1111-4111-8111-111111111111")
	aliceID := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	if err := st.RemoveGroupMember(ctx, groupID, aliceID, "test"); err != nil {
		t.Fatalf("remove group member: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.AddGroupMember(context.Background(), groupID, aliceID, nil, "test")
	})
	var invalidatedBuf bytes.Buffer
	_ = json.NewEncoder(&invalidatedBuf).Encode(checkBody)
	invReq := httptest.NewRequest(http.MethodPost, "/api/v1/authorization/check", &invalidatedBuf)
	invReq.Header.Set("Content-Type", "application/json")
	invRec := httptest.NewRecorder()
	cached.ServeHTTP(invRec, invReq)
	if invRec.Code != http.StatusOK {
		t.Fatalf("invalidated check: %d %s", invRec.Code, invRec.Body.String())
	}
	var invalidated struct {
		Allowed bool `json:"allowed"`
	}
	if err := json.Unmarshal(invRec.Body.Bytes(), &invalidated); err != nil {
		t.Fatal(err)
	}
	if invalidated.Allowed {
		t.Fatal("cached ALLOW survived group membership removal")
	}

	// Bulk import: groups + roster
	groupCode := "imp-api-" + uuid.NewString()[:8]
	rec = do(http.MethodPost, "/api/v1/groups/import", map[string]any{
		"groups": []map[string]any{{"code": groupCode, "name": "导入群组", "group_type": "GLOBAL"}},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"created"`) {
		t.Fatalf("import groups: %d %s", rec.Code, rec.Body.String())
	}
	var imported struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &imported); err != nil || len(imported.Items) != 1 {
		t.Fatalf("decode import groups: %v %s", err, rec.Body.String())
	}
	newGroupID := imported.Items[0].ID
	rec = do(http.MethodPost, "/api/v1/groups/"+newGroupID+"/members/import", map[string]any{
		"entries": []map[string]any{{"username": "alice"}, {"email": "bob@example.edu"}},
	})
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"status":"added"`) != 2 {
		t.Fatalf("import roster: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/groups?q="+groupCode+"&limit=1", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("group pagination: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/groups/"+newGroupID+"/members?q=alice&limit=10", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("member pagination: %d %s", rec.Code, rec.Body.String())
	}

	// CSV exports
	rec = do(http.MethodGet, "/api/v1/groups/export?q=developers", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "code,name,group_type") {
		t.Fatalf("group export: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/groups/b1111111-1111-4111-8111-111111111111/members/export", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "username,display_name,email") {
		t.Fatalf("member export: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/users/export", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "username,display_name,email") {
		t.Fatalf("user export: %d %s", rec.Code, rec.Body.String())
	}

	// CORS preflight
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/users", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("cors preflight failed: %d %v", rec.Code, rec.Header())
	}

	fmt.Println("api smoke ok")
}
