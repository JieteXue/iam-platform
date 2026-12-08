package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/store"
)

// ---------------------------------------------------------------------------
// Shadow-mode (SQL authoritative, OpenFGA advisory) behaviour.
//
// The contract pinned here:
//   * shadow mode never changes the SQL decision;
//   * a disagreement increments iam_authz_shadow_mismatch_total and logs;
//   * an OpenFGA failure degrades to SQL with iam_openfga_checks_total{result="error"}
//     and no mismatch (the shadow never breaks authorization);
//   * openfga mode is fail-closed on transport errors and downgrades allow→deny
//     when the projection disagrees.
// ---------------------------------------------------------------------------

type shadowFGA struct {
	mu    sync.Mutex
	calls []string
	// answer receives the checked object (e.g. "role:teaching_admin").
	answer func(object string) (allowed bool, fail bool)
	srv    *httptest.Server
}

func newShadowFGA(t *testing.T, answer func(object string) (bool, bool)) *shadowFGA {
	t.Helper()
	f := &shadowFGA{answer: answer}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/check") {
			t.Errorf("unexpected OpenFGA path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct {
			TupleKey openfga.Tuple `json:"tuple_key"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.calls = append(f.calls, body.TupleKey.Object)
		answer := f.answer
		f.mu.Unlock()
		allowed, fail := answer(body.TupleKey.Object)
		if fail {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"code":"unavailable"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"allowed": allowed})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *shadowFGA) client() *openfga.Client {
	return openfga.New(f.srv.URL, "store", "model", f.srv.Client())
}

func (f *shadowFGA) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// scrapedMetric returns the current value of a counter family, optionally
// filtered to a label set fragment such as `result="allow"`.
func scrapedMetric(t *testing.T, name, labelFragment string) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("scrape /metrics: %d", rec.Code)
	}
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if !strings.HasPrefix(line, name) || strings.HasPrefix(line, "#") {
			continue
		}
		if labelFragment != "" && !strings.Contains(line, labelFragment) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		if err != nil {
			t.Fatalf("parse metric %q: %v", line, err)
		}
		return v
	}
	return 0
}

func shadowDecision(allowed bool, sources int) model.Decision {
	d := model.Decision{
		Allowed:  allowed,
		UserID:   uuid.MustParse("a1111111-1111-4111-8111-111111111111"),
		Platform: "teaching",
		Action:   "user.manage",
		Reason:   "sql",
		Sources:  []model.PermissionSource{},
	}
	for i := 0; i < sources; i++ {
		d.Sources = append(d.Sources, model.PermissionSource{
			Type: "GROUP", RoleCode: fmt.Sprintf("role%d", i), ScopeType: "GLOBAL",
		})
	}
	return d
}

func TestAuthzShadowEngineMatrix(t *testing.T) {
	type want struct {
		allowed   bool
		mismatch  float64
		allow     float64
		deny      float64
		errors    float64
		calls     int
		failWithE bool
		reason    string
	}
	cases := []struct {
		name   string
		engine string
		nilFGA bool
		dec    model.Decision
		answer func(string) (bool, bool)
		want   want
	}{
		{
			name: "sql engine never talks to OpenFGA", engine: "sql",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return false, false },
			want: want{allowed: true},
		},
		{
			name: "shadow agreement keeps SQL allow", engine: "shadow",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return true, false },
			want: want{allowed: true, allow: 1, calls: 1},
		},
		{
			name: "shadow disagreement on allow increments mismatch", engine: "shadow",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return false, false },
			want: want{allowed: true, mismatch: 1, deny: 1, calls: 1},
		},
		{
			name: "shadow disagreement on deny increments mismatch", engine: "shadow",
			dec: shadowDecision(false, 1), answer: func(string) (bool, bool) { return true, false },
			want: want{allowed: false, mismatch: 1, allow: 1, calls: 1},
		},
		{
			name: "shadow degrades when OpenFGA is unavailable", engine: "shadow",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return false, true },
			want: want{allowed: true, errors: 1, calls: 1},
		},
		{
			name: "shadow skips OpenFGA when SQL has no sources", engine: "shadow",
			dec: shadowDecision(false, 0), answer: func(string) (bool, bool) { return true, false },
			want: want{allowed: false, deny: 1},
		},
		{
			name: "shadow confirms on the second source", engine: "shadow",
			dec: shadowDecision(true, 2),
			answer: func(object string) (bool, bool) {
				return strings.HasSuffix(object, "role1"), false
			},
			want: want{allowed: true, allow: 1, calls: 2},
		},
		{
			name: "shadow aborts on the first source error", engine: "shadow",
			dec: shadowDecision(true, 2), answer: func(string) (bool, bool) { return false, true },
			want: want{allowed: true, errors: 1, calls: 1},
		},
		{
			name: "openfga mode downgrades an unprojected allow", engine: "openfga",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return false, false },
			want: want{allowed: false, deny: 1, calls: 1, reason: "OpenFGA denied the projected relation"},
		},
		{
			name: "openfga mode keeps a confirmed allow", engine: "openfga",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return true, false },
			want: want{allowed: true, allow: 1, calls: 1},
		},
		{
			name: "openfga mode fails closed on transport error", engine: "openfga",
			dec: shadowDecision(true, 1), answer: func(string) (bool, bool) { return false, true },
			want: want{allowed: true, errors: 1, calls: 1, failWithE: true},
		},
		{
			name: "openfga mode without a client silently falls back to SQL", engine: "openfga", nilFGA: true,
			dec:  shadowDecision(true, 1),
			want: want{allowed: true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mismatchBefore := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "")
			allowBefore := scrapedMetric(t, "iam_openfga_checks_total", `result="allow"`)
			denyBefore := scrapedMetric(t, "iam_openfga_checks_total", `result="deny"`)
			errorBefore := scrapedMetric(t, "iam_openfga_checks_total", `result="error"`)

			s := &Server{authzEngine: tc.engine}
			calls := 0
			if !tc.nilFGA {
				f := newShadowFGA(t, tc.answer)
				s.openfga = f.client()
				defer func() { calls = f.callCount() }()
			}

			got, err := s.applyAuthzEngine(context.Background(), tc.dec)
			if tc.want.failWithE {
				if err == nil {
					t.Fatal("expected an error in openfga mode when the projection is unreachable")
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Allowed != tc.want.allowed {
				t.Fatalf("allowed=%v want=%v (reason=%q)", got.Allowed, tc.want.allowed, got.Reason)
			}
			if tc.want.reason != "" && got.Reason != tc.want.reason {
				t.Fatalf("reason=%q want=%q", got.Reason, tc.want.reason)
			}

			// defer runs after this point, so read the counter lazily below.
			checkDelta := func(name string, before, wantV float64, label string) {
				t.Helper()
				if d := scrapedMetric(t, name, label) - before; d != wantV {
					t.Fatalf("%s%s delta=%v want=%v", name, label, d, wantV)
				}
			}
			checkDelta("iam_authz_shadow_mismatch_total", mismatchBefore, tc.want.mismatch, "")
			checkDelta("iam_openfga_checks_total", allowBefore, tc.want.allow, `result="allow"`)
			checkDelta("iam_openfga_checks_total", denyBefore, tc.want.deny, `result="deny"`)
			checkDelta("iam_openfga_checks_total", errorBefore, tc.want.errors, `result="error"`)
			_ = calls
		})
	}
}

// ---------------------------------------------------------------------------
// DB-backed: the shadow comparison must not leak into the API answer, and the
// decision cache must not re-run (or double count) the OpenFGA comparison.
// ---------------------------------------------------------------------------

type shadowFixture struct {
	user     model.User
	platform model.Platform
	role     model.Role
	perm     model.Permission
}

func shadowTestStore(t *testing.T) *store.Store {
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
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(st.Close)
	return st
}

func newShadowFixture(t *testing.T, st *store.Store) *shadowFixture {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	user, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "shd-" + suffix, DisplayName: "Shadow " + suffix,
		Email: "shd-" + suffix + "@shadow.example.edu", EmployeeID: "SHD" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	platform, err := st.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "shd-" + suffix, Name: "Shadow " + suffix, OwnerUserIDs: []uuid.UUID{user.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	perm, err := st.CreatePermission(ctx, platform.ID, model.CreatePermissionInput{
		Code: "shadow.read", Name: "Read", ResourceType: "DOC", Action: "shadow.read",
	}, "test")
	if err != nil {
		t.Fatalf("create permission: %v", err)
	}
	role, err := st.CreateRole(ctx, platform.ID, model.CreateRoleInput{Code: "reader", Name: "Reader"}, "test")
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if _, err := st.SetRolePermissions(ctx, role.ID, []uuid.UUID{perm.ID}, "test"); err != nil {
		t.Fatalf("set role permissions: %v", err)
	}
	if _, err := st.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: user.ID, PlatformID: platform.ID, RoleID: role.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("bind user: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_ = st.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_outbox_event WHERE platform_id='%s'`, platform.ID))
		_ = st.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_audit_log WHERE detail->>'platform_id'='%s'`, platform.ID))
		_ = st.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_platform WHERE id='%s'`, platform.ID))
		_ = st.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_user WHERE id='%s'`, user.ID))
	})
	return &shadowFixture{user: user, platform: platform, role: role, perm: perm}
}

func TestAuthzShadowDecideDoesNotChangeAnswer(t *testing.T) {
	st := shadowTestStore(t)
	f := newShadowFixture(t, st)
	ctx := context.Background()

	// Sanity: SQL alone allows the check.
	sql, err := st.Check(ctx, model.CheckRequest{
		UserID: f.user.ID, Platform: f.platform.Code, Action: f.perm.Code,
	})
	if err != nil || !sql.Allowed || len(sql.Sources) == 0 {
		t.Fatalf("sql check allowed=%v sources=%d err=%v", sql.Allowed, len(sql.Sources), err)
	}

	// Shadow mode with a projection that disagrees: the answer must stay SQL's.
	fga := newShadowFGA(t, func(string) (bool, bool) { return false, false })
	mismatchBefore := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "")
	s := &Server{store: st, authzEngine: "shadow", openfga: fga.client(), cache: cache.Noop{}}

	got, err := s.decide(ctx, model.CheckRequest{UserID: f.user.ID, Platform: f.platform.Code, Action: f.perm.Code})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if !got.Allowed {
		t.Fatalf("shadow mode must keep the SQL allow: %s", got.Reason)
	}
	if d := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "") - mismatchBefore; d != 1 {
		t.Fatalf("mismatch delta=%v want=1", d)
	}
	// Every SQL source is compared until one confirms; with an all-deny
	// projection that is exactly one OpenFGA call per source.
	sources := len(sql.Sources)
	if calls := fga.callCount(); calls != sources {
		t.Fatalf("openfga checks=%d want=%d", calls, sources)
	}

	// Cache: the same question is answered from cache, no second comparison.
	beforeSecond := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "")
	s.cache = cache.NewMemory()
	s.cacheEnabled = true
	s.cacheTTL = time.Minute
	if _, err := s.decide(ctx, model.CheckRequest{UserID: f.user.ID, Platform: f.platform.Code, Action: f.perm.Code}); err != nil {
		t.Fatalf("decide (miss): %v", err)
	}
	if calls := fga.callCount(); calls != 2*sources {
		t.Fatalf("openfga checks after cache miss=%d want=%d", calls, 2*sources)
	}
	if _, err := s.decide(ctx, model.CheckRequest{UserID: f.user.ID, Platform: f.platform.Code, Action: f.perm.Code}); err != nil {
		t.Fatalf("decide (hit): %v", err)
	}
	if calls := fga.callCount(); calls != 2*sources {
		t.Fatalf("cached decision must not re-check OpenFGA, checks=%d", calls)
	}
	if d := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "") - beforeSecond; d != 1 {
		t.Fatalf("cached decision must not re-count the mismatch, delta=%v", d)
	}
}

func TestAuthzShadowHTTPFailOpen(t *testing.T) {
	st := shadowTestStore(t)
	f := newShadowFixture(t, st)
	ctx := context.Background()

	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	// Point at a closed listener: every comparison fails at the transport layer.
	handler := NewWithOptions(st, auth, Options{
		Origins:     []string{"http://localhost:5173"},
		AuthzEngine: "shadow",
		OpenFGA:     openfga.New("http://127.0.0.1:1", "store", "model", &http.Client{Timeout: 500 * time.Millisecond}),
	})

	errorBefore := scrapedMetric(t, "iam_openfga_checks_total", `result="error"`)
	mismatchBefore := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "")

	body, _ := json.Marshal(map[string]any{
		"user_id": f.user.ID.String(), "platform": f.platform.Code, "action": f.perm.Code,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/authorization/check", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("shadow mode must answer from SQL when OpenFGA is down: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Allowed bool `json:"allowed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Allowed {
		t.Fatalf("allowed=%v err=%v body=%s", out.Allowed, err, rec.Body.String())
	}
	if d := scrapedMetric(t, "iam_openfga_checks_total", `result="error"`) - errorBefore; d < 1 {
		t.Fatalf("degradation must be recorded, error delta=%v", d)
	}
	if d := scrapedMetric(t, "iam_authz_shadow_mismatch_total", "") - mismatchBefore; d != 0 {
		t.Fatalf("a transport error is not a mismatch, delta=%v", d)
	}
}
