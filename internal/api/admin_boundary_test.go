package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

// This file pins the administrator identity boundaries:
//
//	global administrator    realm role iam-admin          -> /api/v1/**
//	platform administrator  platform super-admin role     -> /api/v1/platform-admin/{platformId}/**
//	plain user              none of the above             -> neither
//
// Platform administrators come in two flavours: the 平台主管理员 (primary
// owner) and the administrators it appoints. Only the primary owner may
// appoint/drop administrators and hand the role over.

const (
	adminBoundaryAliceID = "a1111111-1111-4111-8111-111111111111" // platform owner in most cases
	adminBoundaryBobID   = "a2222222-2222-4222-8222-222222222222" // plain user / appointed admin
	adminBoundaryCarolID = "a3333333-3333-4333-8333-333333333333" // owner of the second platform
)

func adminBoundaryID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	return uuid.MustParse(raw)
}

// adminBoundaryPlatform creates a platform through the global API with the
// given owners (the first owner becomes the primary administrator).
func adminBoundaryPlatform(t *testing.T, e *platformAdminEnv, code string, owners ...uuid.UUID) uuid.UUID {
	t.Helper()
	ids := make([]string, 0, len(owners))
	for _, o := range owners {
		ids = append(ids, o.String())
	}
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": code, "owner_user_ids": ids,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

func adminBoundaryWant(t *testing.T, e *platformAdminEnv, method, path, actor string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	rec := e.do(method, path, actor, body)
	if rec.Code != want {
		t.Fatalf("%s %s as %q: want %d, got %d %s", method, path, actor, want, rec.Code, rec.Body.String())
	}
	return rec
}

// TestAdminBoundaryGlobalSurface: everything under /api/v1/** that is not a
// self-service route belongs to the global administrator only. A platform
// administrator is still "just a user" for the global surface.
func TestAdminBoundaryGlobalSurface(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := adminBoundaryID(t, adminBoundaryAliceID)
	bob := adminBoundaryID(t, adminBoundaryBobID)
	alpha := adminBoundaryPlatform(t, e, "alpha", alice)

	adminReads := []string{
		"/api/v1/users",
		"/api/v1/users?q=bob",
		"/api/v1/platforms",
		"/api/v1/platforms/" + alpha.String(),
		"/api/v1/groups",
		"/api/v1/audit-logs",
		"/api/v1/github/repos",
		"/api/v1/user-role-bindings",
		"/api/v1/group-role-bindings",
		"/api/v1/outbox-events",
		"/api/v1/webhooks",
		"/api/v1/invitations",
		"/api/v1/platform-requests",
	}
	for _, path := range adminReads {
		adminBoundaryWant(t, e, http.MethodGet, path, "", nil, http.StatusOK)
		for _, actor := range []string{"alice", "bob"} {
			adminBoundaryWant(t, e, http.MethodGet, path, actor, nil, http.StatusForbidden)
		}
	}

	// Writes on the global surface are admin-only as well, even when the
	// platform is one the caller administers.
	adminBoundaryWant(t, e, http.MethodPatch, "/api/v1/users/"+bob.String(), "alice",
		map[string]any{"display_name": "pwned"}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, "/api/v1/users/"+bob.String()+"/disable", "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, "/api/v1/platforms", "alice",
		map[string]any{"code": "intrude", "name": "Intrude", "owner_user_ids": []string{bob.String()}},
		http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, "/api/v1/platforms/"+alpha.String()+"/disable", "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, "/api/v1/platforms/"+alpha.String()+"/owners", "alice",
		map[string]any{"user_id": bob.String()}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, "/api/v1/github/repos", "alice",
		map[string]any{"owner": "x", "name": "y"}, http.StatusForbidden)

	// /api/v1/attributes is *not* an administrator route: it is the public
	// attribute catalog (GET /attributes lives in the self-service routes).
	// Any signed-in person may read it; that is by design, not a leak.
	adminBoundaryWant(t, e, http.MethodGet, "/api/v1/attributes", "bob", nil, http.StatusOK)
}

// TestAdminBoundaryPlatformScope: a platform administrator is confined to the
// platform whose super-admin role they hold — for reads, writes and for
// objects addressed by id that belong to another platform.
func TestAdminBoundaryPlatformScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := adminBoundaryID(t, adminBoundaryAliceID)
	carol := adminBoundaryID(t, adminBoundaryCarolID)
	alpha := adminBoundaryPlatform(t, e, "alpha", alice)
	bravo := adminBoundaryPlatform(t, e, "bravo", carol)

	alphaBase := "/api/v1/platform-admin/" + alpha.String()
	bravoBase := "/api/v1/platform-admin/" + bravo.String()

	reads := []string{
		"/summary", "/roles", "/permissions", "/resources", "/groups", "/users",
		"/bindings", "/user-bindings", "/invitations", "/webhooks", "/requests",
		"/filter-templates", "/group-sources", "/owners",
	}
	for _, suffix := range reads {
		alphaPath, bravoPath := alphaBase+suffix, bravoBase+suffix
		if suffix == "/users" {
			// The member picker requires a real query (and returns a trimmed view).
			alphaPath, bravoPath = alphaPath+"?q=ali", bravoPath+"?q=ali"
		}
		adminBoundaryWant(t, e, http.MethodGet, alphaPath, "alice", nil, http.StatusOK)
		adminBoundaryWant(t, e, http.MethodGet, alphaPath, "", nil, http.StatusOK)             // global admin
		adminBoundaryWant(t, e, http.MethodGet, alphaPath, "bob", nil, http.StatusForbidden)   // plain user
		adminBoundaryWant(t, e, http.MethodGet, alphaPath, "carol", nil, http.StatusForbidden) // other platform's admin
		adminBoundaryWant(t, e, http.MethodGet, bravoPath, "alice", nil, http.StatusForbidden) // cross-platform
		adminBoundaryWant(t, e, http.MethodGet, bravoPath, "carol", nil, http.StatusOK)
	}
	// A bare member-picker query is rejected instead of dumping the directory.
	adminBoundaryWant(t, e, http.MethodGet, alphaBase+"/users", "alice", nil, http.StatusUnprocessableEntity)

	// Sign-in settings: Keycloak is not configured in tests, so an authorized
	// caller reaches the handler and gets 503 ("keycloak_unavailable"). The
	// boundary answer is what matters: an outsider never reaches it.
	adminBoundaryWant(t, e, http.MethodGet, alphaBase+"/oidc", "alice", nil, http.StatusServiceUnavailable)
	adminBoundaryWant(t, e, http.MethodGet, alphaBase+"/oidc", "carol", nil, http.StatusForbidden)

	// Writes are scoped the same way.
	group := map[string]any{"code": "a-team", "name": "A team"}
	adminBoundaryWant(t, e, http.MethodPost, alphaBase+"/groups", "alice", group, http.StatusCreated)
	adminBoundaryWant(t, e, http.MethodPost, alphaBase+"/groups", "carol", group, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, alphaBase+"/groups", "bob", group, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, bravoBase+"/groups", "alice", group, http.StatusForbidden)

	// Objects addressed by id are re-checked against the platform in the path.
	rec := adminBoundaryWant(t, e, http.MethodPost, bravoBase+"/roles", "carol",
		map[string]any{"code": "b-role", "name": "B role"}, http.StatusCreated)
	bravoRole := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
	adminBoundaryWant(t, e, http.MethodGet, alphaBase+"/roles/"+bravoRole.String()+"/permissions", "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPut, alphaBase+"/roles/"+bravoRole.String()+"/permissions", "alice",
		map[string]any{"permission_ids": []string{}}, http.StatusForbidden)

	rec = adminBoundaryWant(t, e, http.MethodPost, bravoBase+"/groups", "carol",
		map[string]any{"code": "b-team", "name": "B team"}, http.StatusCreated)
	bravoGroup := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
	adminBoundaryWant(t, e, http.MethodGet, alphaBase+"/groups/"+bravoGroup.String()+"/members", "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPost, alphaBase+"/groups/"+bravoGroup.String()+"/members", "alice",
		map[string]any{"user_id": alice.String()}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPatch, alphaBase+"/groups/"+bravoGroup.String(), "alice",
		map[string]any{"name": "renamed"}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodDelete, alphaBase+"/groups/"+bravoGroup.String(), "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodDelete, alphaBase+"/bindings/"+uuid.NewString(), "alice", nil, http.StatusForbidden)
}

// TestAdminBoundaryPrimaryOwnerOps: appointing, dropping and handing over
// administrators is reserved for the 平台主管理员.
func TestAdminBoundaryPrimaryOwnerOps(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := adminBoundaryID(t, adminBoundaryAliceID)
	bob := adminBoundaryID(t, adminBoundaryBobID)
	carol := adminBoundaryID(t, adminBoundaryCarolID)
	alpha := adminBoundaryPlatform(t, e, "alpha", alice)
	base := "/api/v1/platform-admin/" + alpha.String()

	// The primary owner appoints bob.
	adminBoundaryWant(t, e, http.MethodPost, base+"/admins", "alice", map[string]any{"user_id": bob.String()}, http.StatusOK)
	// bob administers the platform...
	adminBoundaryWant(t, e, http.MethodGet, base+"/summary", "bob", nil, http.StatusOK)
	// ...but cannot mint, drop or succeed anyone.
	adminBoundaryWant(t, e, http.MethodPost, base+"/admins", "bob", map[string]any{"user_id": carol.String()}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodDelete, base+"/admins/"+alice.String(), "bob", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPut, base+"/primary-owner", "bob", map[string]any{"user_id": bob.String()}, http.StatusForbidden)
	// Only the primary owner's own appointment/approval inbox is decidable by
	// them (reads are covered by the platform-scope test above).
	adminBoundaryWant(t, e, http.MethodPost, base+"/requests/"+uuid.NewString()+"/approve", "bob", nil, http.StatusForbidden)

	// The primary owner cannot drop themselves, and the successor must already
	// administer the platform.
	adminBoundaryWant(t, e, http.MethodDelete, base+"/admins/"+alice.String(), "alice", nil, http.StatusUnprocessableEntity)
	adminBoundaryWant(t, e, http.MethodPut, base+"/primary-owner", "alice", map[string]any{"user_id": carol.String()}, http.StatusUnprocessableEntity)

	// Hand over to bob.
	adminBoundaryWant(t, e, http.MethodPut, base+"/primary-owner", "alice", map[string]any{"user_id": bob.String()}, http.StatusOK)

	// alice keeps administering the platform but lost the primary-only powers.
	adminBoundaryWant(t, e, http.MethodGet, base+"/summary", "alice", nil, http.StatusOK)
	adminBoundaryWant(t, e, http.MethodPost, base+"/admins", "alice", map[string]any{"user_id": carol.String()}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPut, base+"/primary-owner", "alice", map[string]any{"user_id": alice.String()}, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodDelete, base+"/admins/"+bob.String(), "alice", nil, http.StatusForbidden)

	// The new primary owner can appoint.
	adminBoundaryWant(t, e, http.MethodPost, base+"/admins", "bob", map[string]any{"user_id": carol.String()}, http.StatusOK)

	// The owner list shows exactly one primary owner, and it is bob.
	rec := adminBoundaryWant(t, e, http.MethodGet, base+"/owners", "alice", nil, http.StatusOK)
	owners := decodeInto[struct {
		Items []struct {
			UserID  uuid.UUID `json:"user_id"`
			Primary bool      `json:"primary"`
		} `json:"items"`
		Total int `json:"total"`
	}](t, rec)
	if owners.Total != 3 {
		t.Fatalf("owners after hand-over: want 3, got %+v", owners)
	}
	primaries := 0
	for _, o := range owners.Items {
		if o.Primary {
			primaries++
			if o.UserID != bob {
				t.Fatalf("primary owner should be bob, got %s", o.UserID)
			}
		}
	}
	if primaries != 1 {
		t.Fatalf("exactly one primary owner expected, got %d (%+v)", primaries, owners.Items)
	}

	// Sign-in settings are a primary-owner action: alice (demoted above) and
	// carol (appointed above) are refused; bob, the primary owner, reaches the
	// handler (503 here because Keycloak is not configured in tests).
	oidc := map[string]any{"redirect_uris": []string{"https://alpha.example/cb"}}
	adminBoundaryWant(t, e, http.MethodPut, base+"/oidc", "alice", oidc, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPut, base+"/oidc", "carol", oidc, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodPut, base+"/oidc", "bob", oidc, http.StatusServiceUnavailable)
}

// TestAdminBoundaryTokenPlatformScope: a personal access token minted for one
// platform must not reach the administration surface of another platform, even
// when its owner administers both.
func TestAdminBoundaryTokenPlatformScope(t *testing.T) {
	// The pure predicate first.
	mustParse := func(s string) uuid.UUID { return uuid.MustParse(s) }
	alphaID := mustParse("11111111-1111-4111-8111-111111111111")
	bravoID := mustParse("22222222-2222-4222-8222-222222222222")
	for _, tc := range []struct {
		name   string
		scopes []string
		want   bool
	}{
		{"browser session (no scope)", nil, true},
		{"scoped to the platform", []string{alphaID.String()}, true},
		{"scoped to another platform", []string{bravoID.String()}, false},
		{"scoped to several platforms", []string{bravoID.String(), alphaID.String()}, true},
	} {
		if got := tokenAllowsPlatform(authn.Identity{TokenPlatforms: tc.scopes}, alphaID); got != tc.want {
			t.Fatalf("tokenAllowsPlatform(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	// Then the middleware, with an injected token identity (dev mode cannot
	// mint personal access tokens).
	e := newPlatformAdminEnv(t)
	alice := adminBoundaryID(t, adminBoundaryAliceID)
	carol := adminBoundaryID(t, adminBoundaryCarolID)
	alpha := adminBoundaryPlatform(t, e, "alpha", alice)
	bravo := adminBoundaryPlatform(t, e, "bravo", carol)
	// alice administers bravo as well (as an appointed owner).
	adminBoundaryWant(t, e, http.MethodPost, "/api/v1/platforms/"+bravo.String()+"/owners", "",
		map[string]any{"user_id": alice.String()}, http.StatusOK)

	srv := &Server{store: e.st, registration: devPolicy()}
	var ident authn.Identity
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(authn.WithIdentity(req.Context(), ident)))
		})
	})
	r.Route("/platform-admin/{platformId}", func(r chi.Router) {
		r.Use(srv.requirePlatformAdmin)
		r.Get("/summary", srv.platformAdminSummary)
	})
	r.Get("/api/v1/me/platforms", srv.listMyPlatforms)

	call := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, &bytes.Buffer{})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	base := authn.Identity{
		Username: "alice", Email: "alice@dev.local", EmailVerified: true,
		Issuer: "dev", Subject: "dev:alice",
	}

	// Scoped to alpha only.
	ident = base
	ident.TokenPlatforms = []string{alpha.String()}
	if rec := call(http.MethodGet, "/platform-admin/"+alpha.String()+"/summary"); rec.Code != http.StatusOK {
		t.Fatalf("scoped token on its own platform: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	rec := call(http.MethodGet, "/platform-admin/"+bravo.String()+"/summary")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "limited to other platforms") {
		t.Fatalf("scoped token on a foreign platform: want 403 limited, got %d %s", rec.Code, rec.Body.String())
	}

	// The platform list is narrowed by the token scope.
	rec = call(http.MethodGet, "/api/v1/me/platforms")
	mine := decodeInto[struct {
		Items []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || len(mine.Items) != 1 || mine.Items[0].ID != alpha {
		t.Fatalf("scoped /me/platforms: want only alpha, got %d %+v", rec.Code, mine)
	}

	// Unscoped (browser) sessions keep seeing both.
	ident = base
	rec = call(http.MethodGet, "/platform-admin/"+bravo.String()+"/summary")
	if rec.Code != http.StatusOK {
		t.Fatalf("unscoped identity on prod: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	rec = call(http.MethodGet, "/api/v1/me/platforms")
	mine = decodeInto[struct {
		Items []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || len(mine.Items) != 2 {
		t.Fatalf("unscoped /me/platforms: want both platforms, got %d %+v", rec.Code, mine)
	}
}

// TestAdminBoundaryNoGlobalUserSearch: the global directory is administrator
// only. A platform administrator's member picker is a separate, platform-scoped
// route — but note what it returns (see the FINDING log below).
func TestAdminBoundaryNoGlobalUserSearch(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := adminBoundaryID(t, adminBoundaryAliceID)
	bob := adminBoundaryID(t, adminBoundaryBobID)
	alpha := adminBoundaryPlatform(t, e, "alpha", alice)

	// Global search and object reads stay closed to a platform administrator.
	adminBoundaryWant(t, e, http.MethodGet, "/api/v1/users?q=bob", "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodGet, "/api/v1/users/"+bob.String(), "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodGet, "/api/v1/users/"+bob.String()+"/memberships", "alice", nil, http.StatusForbidden)
	adminBoundaryWant(t, e, http.MethodGet, "/api/v1/users/"+bob.String()+"/sessions", "alice", nil, http.StatusForbidden)

	// The platform member picker is scoped to the platform's administration
	// surface (i.e. only its administrators may call it)...
	base := "/api/v1/platform-admin/" + alpha.String()
	rec := adminBoundaryWant(t, e, http.MethodGet, base+"/users?q=bob", "alice", nil, http.StatusOK)
	// ...and it returns an identity handle only: searching is global (the
	// caller needs to find people to add) but the mailbox and staff id stay
	// hidden, matching the documented platform privacy boundary.
	page := decodeInto[struct {
		Items []struct {
			Username   string `json:"username"`
			Email      string `json:"email"`
			EmployeeID string `json:"employee_id"`
		} `json:"items"`
		Total int `json:"total"`
	}](t, rec)
	found := false
	for _, it := range page.Items {
		if it.Username == "bob" {
			found = true
			if it.Email != "" || it.EmployeeID != "" {
				t.Fatalf("platform member picker leaks contact fields: user=%s email=%q employee_id=%q",
					it.Username, it.Email, it.EmployeeID)
			}
		}
	}
	if !found {
		t.Fatalf("platform user picker should still find bob: %+v", page)
	}
	adminBoundaryWant(t, e, http.MethodGet, base+"/users", "bob", nil, http.StatusForbidden)
}
