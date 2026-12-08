package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

// Regression tests for the API/authorization audit (W1).

// TestPlatformGroupCreateRejectsInvisibleInclusion: creating a platform group
// with an inclusion must apply the same source-visibility rule as adding one
// later. The store only checks group types, so a private GLOBAL group would
// otherwise be pulled in by id.
func TestPlatformGroupCreateRejectsInvisibleInclusion(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(gssAliceID)
	alpha := ggvCreatePlatform(t, e, "w1-incl-alpha", alice)
	privateGlobal := gssCreateGlobalGroup(t, e, "w1-incl-private", false)
	publicGlobal := gssCreateGlobalGroup(t, e, "w1-incl-public", true)

	base := "/api/v1/platform-admin/" + alpha.String() + "/groups"
	body := func(code string, source uuid.UUID) map[string]any {
		return map[string]any{
			"code": code, "name": code,
			"inclusions": []map[string]any{{"source_group_id": source.String(), "mode": "LIVE"}},
		}
	}
	if rec := e.do(http.MethodPost, base, "alice", body("w1-incl-bad", privateGlobal)); rec.Code != http.StatusForbidden {
		t.Fatalf("private global inclusion at create: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, base, "alice", body("w1-incl-ok", publicGlobal)); rec.Code != http.StatusCreated {
		t.Fatalf("public global inclusion at create: want 201, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestPlatformJoinCodeDisableIsPlatformScoped: a platform administrator must
// not be able to disable a join code that belongs to another platform.
func TestPlatformJoinCodeDisableIsPlatformScoped(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(gssAliceID)
	carol := uuid.MustParse(gssCarolID)
	alpha := ggvCreatePlatform(t, e, "w1-jc-alpha", alice)
	bravo := ggvCreatePlatform(t, e, "w1-jc-bravo", carol)

	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+bravo.String()+"/join-codes", "carol",
		map[string]any{"name": "bravo onboarding"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create bravo join code: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		JoinCode struct {
			ID uuid.UUID `json:"id"`
		} `json:"join_code"`
	}](t, rec)
	if created.JoinCode.ID == uuid.Nil {
		t.Fatalf("join code id missing: %s", rec.Body.String())
	}

	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/join-codes/"+created.JoinCode.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-platform join-code disable: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	jc, err := e.st.GetJoinCode(context.Background(), created.JoinCode.ID)
	if err != nil {
		t.Fatalf("reload join code: %v", err)
	}
	if !jc.Enabled {
		t.Fatalf("foreign join code was disabled")
	}
}

// TestMyAuthorizationSourcesHonoursTokenScope: the personal explain endpoint
// must obey a fine-grained token's platform scope, like /me/roles does.
func TestMyAuthorizationSourcesHonoursTokenScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(adminBoundaryAliceID)
	carol := uuid.MustParse(adminBoundaryCarolID)
	alpha := adminBoundaryPlatform(t, e, "w1-src-alpha", alice)
	_ = adminBoundaryPlatform(t, e, "w1-src-bravo", carol)

	srv := &Server{store: e.st, registration: devPolicy()}
	var ident authn.Identity
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(authn.WithIdentity(req.Context(), ident)))
		})
	})
	r.Get("/api/v1/me/authorization-sources", srv.myAuthorizationSources)

	ident = authn.Identity{
		Username: "alice", Email: "alice@dev.local", EmailVerified: true,
		Issuer: "dev", Subject: "dev:alice", TokenPlatforms: []string{alpha.String()},
	}
	call := func(platform string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/me/authorization-sources?platform="+platform+"&permission=doc.view", &bytes.Buffer{})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	if rec := call("w1-src-bravo"); rec.Code != http.StatusForbidden {
		t.Fatalf("scoped token on foreign platform: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("w1-src-alpha"); rec.Code != http.StatusOK {
		t.Fatalf("scoped token on its platform: want 200, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestPlatformCSVExportsNeutraliseFormulas: a display name is user-controlled
// and must not become a live spreadsheet formula in an administrator export.
func TestPlatformCSVExportsNeutraliseFormulas(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(gssAliceID)
	alpha := ggvCreatePlatform(t, e, "w1-csv-alpha", alice)

	rec := e.do(http.MethodPost, "/api/v1/users", "", map[string]any{
		"username":     "w1csv",
		"display_name": `=HYPERLINK("http://example.invalid")`,
		"email":        "w1csv@example.org",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user: %d %s", rec.Code, rec.Body.String())
	}
	user := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	group := mfGroup(t, e, alpha, "w1-csv-group", nil)
	if rec := e.do(http.MethodPost, mfURL(alpha, group, "/members"), "alice", map[string]any{"user_id": user.ID.String()}); rec.Code != http.StatusOK {
		t.Fatalf("add member: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodGet, mfURL(alpha, group, "/members/export"), "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, ",=HYPERLINK") || strings.Contains(body, "\n=HYPERLINK") {
		t.Fatalf("member export contains a raw formula cell:\n%s", body)
	}
	if !strings.Contains(body, `'=HYPERLINK`) {
		t.Fatalf("member export should quote the formula cell:\n%s", body)
	}
}
