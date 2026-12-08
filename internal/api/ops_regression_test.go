package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/config"
)

// Ops regression coverage: does a state change (user disabled, binding
// revoked, ...) actually reach authorization, audit and the outbox — and does
// it leave the rest of the system alone? These tests read like an operator
// checklist rather than unit tests on purpose.

type opsCheckDecision struct {
	Allowed       bool   `json:"allowed"`
	Reason        string `json:"reason"`
	PolicyVersion int    `json:"policy_version"`
}

func (e *platformAdminEnv) opsCheck(t *testing.T, userID uuid.UUID, platform, action string) opsCheckDecision {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id":  userID.String(),
		"platform": platform,
		"resource": map[string]any{"type": "", "id": ""},
		"action":   action,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[opsCheckDecision](t, rec)
}

// TestOpsRegressionDisableUserImmediate: disabling a person must take effect on
// the very next check (no cache round-trip), block the self-service surface and
// still be reversible.
func TestOpsRegressionDisableUserImmediate(t *testing.T) {
	e := newPlatformAdminEnv(t)
	ctx := context.Background()
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	policyBefore, err := e.st.PolicyVersion(ctx)
	if err != nil {
		t.Fatalf("policy version: %v", err)
	}
	authzBefore, err := e.st.AuthzVersion(ctx)
	if err != nil {
		t.Fatalf("authz version: %v", err)
	}

	if d := e.opsCheck(t, alice, "teaching", "user.manage"); !d.Allowed {
		t.Fatalf("baseline check must allow: %+v", d)
	}

	if rec := e.do(http.MethodPost, "/api/v1/users/"+alice.String()+"/disable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}

	d := e.opsCheck(t, alice, "teaching", "user.manage")
	if d.Allowed || !strings.Contains(d.Reason, "disabled") {
		t.Fatalf("disabled user still allowed: %+v", d)
	}

	// A status change is an authorization change: both the internal cache
	// generation and the public policy_version must advance, otherwise clients
	// caching decisions on policy_version keep a disabled user allowed.
	if got, _ := e.st.PolicyVersion(ctx); got <= policyBefore {
		t.Fatalf("policy_version must advance on a status change: %d -> %d", policyBefore, got)
	}
	if got, _ := e.st.AuthzVersion(ctx); got <= authzBefore {
		t.Fatalf("authz_version must advance so cached decisions are dropped: %d -> %d", authzBefore, got)
	}

	// Self-service endpoints that gate on requireActiveCaller must refuse.
	rec := e.do(http.MethodGet, "/api/v1/me/api-tokens", "alice", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "user_disabled") {
		t.Fatalf("/me/api-tokens for a disabled user: %d %s", rec.Code, rec.Body.String())
	}
	// A disabled account must not read its profile either: every /me route has
	// to bite, not just the ones that already call requireActiveCaller.
	if rec := e.do(http.MethodGet, "/api/v1/me/profile", "alice", nil); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "user_disabled") {
		t.Fatalf("/me/profile for a disabled user: %d %s", rec.Code, rec.Body.String())
	}

	if rec := e.do(http.MethodPost, "/api/v1/users/"+alice.String()+"/enable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable: %d %s", rec.Code, rec.Body.String())
	}
	if d := e.opsCheck(t, alice, "teaching", "user.manage"); !d.Allowed {
		t.Fatalf("re-enabled user must be allowed again: %+v", d)
	}
	if rec := e.do(http.MethodGet, "/api/v1/me/profile", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("/me/profile after re-enable: %d %s", rec.Code, rec.Body.String())
	}
}

// TestOpsRegressionCacheDropsDisabledUser: with the decision cache enabled the
// ALLOW recorded before the disable must not survive it.
func TestOpsRegressionCacheDropsDisabledUser(t *testing.T) {
	e := newPlatformAdminEnv(t)
	ctx := context.Background()
	cached := NewWithOptions(e.st, devAuth(t), Options{
		Registration: devPolicy(),
		Cache:        cache.NewMemory(),
		CacheTTL:     5 * time.Minute,
	})
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	check := func() opsCheckDecision {
		t.Helper()
		body := map[string]any{
			"user_id":  alice.String(),
			"platform": "teaching",
			"resource": map[string]any{"type": "", "id": ""},
			"action":   "user.manage",
		}
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/authorization/check", &buf)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		cached.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
		}
		return decodeInto[opsCheckDecision](t, rec)
	}

	if d := check(); !d.Allowed {
		t.Fatalf("baseline must allow: %+v", d)
	}
	if _, err := e.st.DisableUser(ctx, alice, "test"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	t.Cleanup(func() { _, _ = e.st.EnableUser(context.Background(), alice, "test") })
	if d := check(); d.Allowed {
		t.Fatal("cached ALLOW survived the user being disabled")
	}
}

// TestOpsRegressionAuditNoPII: operator-facing audit rows must name the object
// and action without leaking personal data or credentials.
func TestOpsRegressionAuditNoPII(t *testing.T) {
	e := newPlatformAdminEnv(t)
	ctx := context.Background()
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")

	if rec := e.do(http.MethodPost, "/api/v1/users/"+alice.String()+"/disable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}
	// A binding and a platform administrator appointment round out the audit set.
	teacherRole := uuid.MustParse("c1010101-0000-4000-8000-000000000002")
	teaching := uuid.MustParse("22222222-2222-4222-8222-000000000001")
	if rec := e.do(http.MethodPost, "/api/v1/user-role-bindings", "", map[string]any{
		"user_id": bob.String(), "platform_id": teaching, "role_id": teacherRole,
		"scope": map[string]any{"type": "GLOBAL"},
	}); rec.Code != http.StatusCreated {
		t.Fatalf("bind role: %d %s", rec.Code, rec.Body.String())
	}
	_ = ctx

	rec := e.do(http.MethodGet, "/api/v1/audit-logs?limit=100", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit: %d %s", rec.Code, rec.Body.String())
	}
	page := decodeInto[struct {
		Items []struct {
			Action      string         `json:"action"`
			SubjectType string         `json:"subject_type"`
			SubjectID   *uuid.UUID     `json:"subject_id"`
			Detail      map[string]any `json:"detail"`
		} `json:"items"`
	}](t, rec)

	seen := map[string]bool{}
	for _, item := range page.Items {
		seen[item.Action] = true
	}
	for _, want := range []string{"USER_DISABLED", "USER_ROLE_BOUND"} {
		if !seen[want] {
			t.Fatalf("audit is missing %s (saw %v)", want, seen)
		}
	}

	raw := rec.Body.String()
	for _, leak := range []string{"alice@example.edu", "bob@example.edu", "dev.local"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("audit payload leaks %q: %s", leak, raw)
		}
	}
	for _, item := range page.Items {
		if item.Action == "USER_DISABLED" && item.SubjectID != nil && *item.SubjectID != alice {
			t.Fatalf("USER_DISABLED points at %s, want alice", item.SubjectID)
		}
		for k := range item.Detail {
			lower := strings.ToLower(k)
			switch {
			case strings.Contains(lower, "token"), strings.Contains(lower, "secret"),
				strings.Contains(lower, "password"), strings.Contains(lower, "email"):
				t.Fatalf("audit %s detail carries a sensitive field %q", item.Action, k)
			}
		}
	}
}

// TestOpsRegressionSessionSurfaceWithoutKeycloak documents the dev limitation:
// real sign-out happens in Keycloak, so the API answers 501 when the admin
// client is absent. Store-level device bookkeeping is covered in the store
// package (ops_regression_db_test.go).
func TestOpsRegressionSessionSurfaceWithoutKeycloak(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	for _, tc := range []struct{ method, path, actor string }{
		{http.MethodGet, "/api/v1/me/sessions", "alice"},
		{http.MethodPost, "/api/v1/me/logout-all", "alice"},
		{http.MethodPost, "/api/v1/users/" + alice.String() + "/logout", ""},
		{http.MethodGet, "/api/v1/users/" + alice.String() + "/sessions", ""},
	} {
		rec := e.do(tc.method, tc.path, tc.actor, nil)
		if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "not_configured") {
			t.Fatalf("%s %s: want 501 not_configured, got %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

// devAuth builds a dev-mode authenticator for tests that need their own handler
// (e.g. with the authorization cache enabled).
func devAuth(t *testing.T) *authn.Authenticator {
	t.Helper()
	a, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	return a
}
