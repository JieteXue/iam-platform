package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/store"
)

const (
	teachingPlatform = "22222222-2222-4222-8222-000000000001"
	researchPlatform = "22222222-2222-4222-8222-000000000002"
	projectPlatform  = "22222222-2222-4222-8222-000000000003"
	projectResource  = "e1111111-1111-4111-8111-111111111111"
	exampleOrg       = "11111111-1111-4111-8111-111111111111"
	userAlice        = "a1111111-1111-4111-8111-111111111111"
	userBob          = "a2222222-2222-4222-8222-222222222222"
	userCarol        = "a3333333-3333-4333-8333-333333333333"
	roleStudent      = "c1010101-0000-4000-8000-000000000001"
	roleTeacher      = "c1010101-0000-4000-8000-000000000002"
	roleTeachingAdm  = "c1010101-0000-4000-8000-000000000003"
)

// newAccessReviewEnv resets the database to the demo seed and pins ownership so
// the expected row counts are deterministic: migration 0005 hands every
// platform to the earliest active user, which is replaced here by a single
// explicit owner (alice) of the teaching platform only.
func newAccessReviewEnv(t *testing.T) (*store.Store, *Server) {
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
	// Truncating wipes the platform super administrator roles that migration
	// 0005 creates for the seeded platforms; recreate them so ownership can be
	// pinned deterministically below.
	if err := st.Exec(ctx, `INSERT INTO iam.iam_role (platform_id, code, name, description, is_super_admin)
		SELECT id, 'super_admin', 'Platform super administrator', '', true FROM iam.iam_platform
		ON CONFLICT (platform_id, code) DO UPDATE SET is_super_admin = true`); err != nil {
		t.Fatalf("recreate super admin roles: %v", err)
	}
	if _, err := st.AddPlatformOwner(ctx, uuid.MustParse(teachingPlatform), uuid.MustParse(userAlice), "test"); err != nil {
		t.Fatalf("add teaching owner: %v", err)
	}
	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	srv := &Server{
		store: st, auth: auth, authzEngine: "sql",
		cache: cache.Noop{}, cacheTTL: 30 * time.Second,
		registration: devPolicy(), notifier: notify.Noop{},
	}
	return st, srv
}

// accessReviewRouter mounts the report routes exactly the way api.go and
// routes_platform_admin.go will mount them.
func accessReviewRouter(s *Server) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAdmin)
			s.reportRoutes(r)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAuthenticated)
			r.Route("/platform-admin/{platformId}", func(r chi.Router) {
				r.Use(s.requirePlatformAdmin)
				s.platformReportRoutes(r)
			})
		})
	})
	return r
}

func (s *Server) doReport(t *testing.T, method, path, devUser string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if devUser != "" {
		req.Header.Set("X-IAM-Dev-User", devUser)
	}
	rec := httptest.NewRecorder()
	accessReviewRouter(s).ServeHTTP(rec, req)
	return rec
}

type accessReviewResponse struct {
	Items []store.AccessReviewRow `json:"items"`
	Total int                     `json:"total"`
	// GeneratedAt is only used to assert the field is populated.
	GeneratedAt string `json:"generated_at"`
}

func parseReportCSV(t *testing.T, body []byte) [][]string {
	t.Helper()
	if !bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("csv response is missing the UTF-8 BOM")
	}
	raw, err := csv.NewReader(bytes.NewReader(body[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	return raw
}

func execf(t *testing.T, st *store.Store, query string, args ...any) {
	t.Helper()
	if err := st.Exec(context.Background(), fmt.Sprintf(query, args...)); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func TestAccessReviewStore(t *testing.T) {
	st, _ := newAccessReviewEnv(t)
	ctx := context.Background()

	rows, err := st.AccessReview(ctx, nil, false)
	if err != nil {
		t.Fatalf("access review: %v", err)
	}
	// Seed after pinning owners: 2 direct grants, 1 owner grant and 5 group
	// grants (2 teaching, 2 research, 1 project-scoped).
	if len(rows) != 8 {
		t.Fatalf("expected 8 grants, got %d: %+v", len(rows), rows)
	}

	// Ordering contract: platform_code, role_code, username.
	for i := 1; i < len(rows); i++ {
		prev, cur := rows[i-1], rows[i]
		if prev.PlatformCode > cur.PlatformCode {
			t.Fatalf("rows not sorted by platform_code at %d", i)
		}
		if prev.PlatformCode == cur.PlatformCode && prev.RoleCode > cur.RoleCode {
			t.Fatalf("rows not sorted by role_code at %d", i)
		}
		if prev.PlatformCode == cur.PlatformCode && prev.RoleCode == cur.RoleCode && prev.Username > cur.Username {
			t.Fatalf("rows not sorted by username at %d", i)
		}
	}

	find := func(platform, role, username string, source string) *store.AccessReviewRow {
		for i := range rows {
			row := &rows[i]
			if row.PlatformCode == platform && row.RoleCode == role && row.Username == username && row.SourceType == source {
				return row
			}
		}
		return nil
	}

	groupRow := find("teaching", "admin", "alice", "GROUP")
	if groupRow == nil {
		t.Fatalf("missing group-sourced teaching/admin row for alice: %+v", rows)
	}
	if groupRow.GroupCode != "developers" || groupRow.GroupName != "研发人员" {
		t.Fatalf("group row lost its group identity: %+v", groupRow)
	}
	if groupRow.ScopeType != "GLOBAL" || groupRow.ScopeID != nil {
		t.Fatalf("unexpected global scope: %+v", groupRow)
	}
	if groupRow.PlatformName != "教学平台" || groupRow.RoleName != "管理员" || groupRow.UserID != uuid.MustParse(userAlice) {
		t.Fatalf("row did not join platform/role/user names: %+v", groupRow)
	}

	directRow := find("teaching", "teacher", "carol", "USER")
	if directRow == nil {
		t.Fatalf("missing direct teaching/teacher row for carol: %+v", rows)
	}
	if directRow.GroupCode != "" || directRow.GroupName != "" {
		t.Fatalf("direct grant must not carry a group: %+v", directRow)
	}
	if directRow.BindingID != uuid.MustParse("f2222222-2222-4222-8222-222222222221") {
		t.Fatalf("unexpected binding id: %s", directRow.BindingID)
	}

	scoped := find("project", "project_admin", "alice", "GROUP")
	if scoped == nil {
		t.Fatalf("missing project-scoped row: %+v", rows)
	}
	if scoped.ScopeType != "PROJECT" || scoped.ScopeID == nil || *scoped.ScopeID != uuid.MustParse(projectResource) {
		t.Fatalf("project scope must be reported as type+id: %+v", scoped)
	}

	// Platform filter.
	platformID := uuid.MustParse(projectPlatform)
	filtered, err := st.AccessReview(ctx, &platformID, false)
	if err != nil {
		t.Fatalf("filtered access review: %v", err)
	}
	if len(filtered) != 1 {
		t.Fatalf("expected 1 project grant, got %d: %+v", len(filtered), filtered)
	}
	for _, row := range filtered {
		if row.PlatformCode != "project" {
			t.Fatalf("platform filter leaked %q", row.PlatformCode)
		}
	}

	// A review subject with one live grant, one already expired and one not yet
	// effective. Only the live one may be reported.
	dave := uuid.MustParse("a4444444-4444-4444-8444-444444444444")
	execf(t, st, `INSERT INTO iam.iam_user (id, username, display_name, email, status, last_login_at)
		VALUES ('%s', 'review_dave', 'Dave', 'dave@example.edu', 'active', '2026-09-01T00:00:00Z')`, dave)
	t.Cleanup(func() {
		_ = st.Exec(context.Background(), fmt.Sprintf(`DELETE FROM iam.iam_user WHERE id='%s'`, dave))
	})
	execf(t, st, `INSERT INTO iam.iam_user_role_binding
		(user_id, platform_id, role_id, scope_type, scope_id, valid_from, valid_until)
		VALUES ('%s', '%s', '%s', 'GLOBAL', NULL, now() - interval '1 day', now() + interval '30 days')`,
		dave, teachingPlatform, roleStudent)
	execf(t, st, `INSERT INTO iam.iam_user_role_binding
		(user_id, platform_id, role_id, scope_type, valid_from, valid_until)
		VALUES ('%s', '%s', '%s', 'GLOBAL', now() - interval '30 days', now() - interval '1 day')`,
		dave, teachingPlatform, roleTeachingAdm)
	execf(t, st, `INSERT INTO iam.iam_user_role_binding
		(user_id, platform_id, role_id, scope_type, valid_from)
		VALUES ('%s', '%s', '%s', 'GLOBAL', now() + interval '1 day')`,
		dave, teachingPlatform, roleTeacher)

	rows, err = st.AccessReview(ctx, nil, false)
	if err != nil {
		t.Fatalf("access review after insert: %v", err)
	}
	daveRows := 0
	var daveRow *store.AccessReviewRow
	for i := range rows {
		if rows[i].Username == "review_dave" {
			daveRows++
			daveRow = &rows[i]
		}
	}
	if daveRows != 1 || daveRow == nil {
		t.Fatalf("expected exactly one live dave grant, got %d: %+v", daveRows, rows)
	}
	if daveRow.ScopeType != "GLOBAL" || daveRow.ScopeID != nil {
		t.Fatalf("organization scope must be reported as type+id: %+v", daveRow)
	}
	if daveRow.LastLoginAt == nil || !daveRow.LastLoginAt.Equal(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("last_login_at not reported: %+v", daveRow.LastLoginAt)
	}

	// Disabled users disappear from the default report but stay visible for
	// auditors who ask for them.
	execf(t, st, `UPDATE iam.iam_user SET status='disabled' WHERE id='%s'`, dave)
	rows, err = st.AccessReview(ctx, nil, false)
	if err != nil {
		t.Fatalf("access review after disable: %v", err)
	}
	for _, row := range rows {
		if row.Username == "review_dave" {
			t.Fatalf("disabled user leaked into the default report: %+v", row)
		}
	}
	withDisabled, err := st.AccessReview(ctx, nil, true)
	if err != nil {
		t.Fatalf("access review with disabled: %v", err)
	}
	found := false
	for _, row := range withDisabled {
		if row.Username == "review_dave" {
			found = true
			if row.UserStatus != "disabled" {
				t.Fatalf("expected disabled status, got %+v", row)
			}
		}
	}
	if !found {
		t.Fatalf("include_disabled did not return the disabled user: %+v", withDisabled)
	}
}

func TestAccessReviewAPI(t *testing.T) {
	_, srv := newAccessReviewEnv(t)

	rec := srv.doReport(t, http.MethodGet, "/api/v1/reports/access-review", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("global review: %d %s", rec.Code, rec.Body.String())
	}
	var body accessReviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Total != 8 || len(body.Items) != 8 {
		t.Fatalf("expected 8 rows, got total=%d items=%d", body.Total, len(body.Items))
	}
	if body.GeneratedAt == "" {
		t.Fatalf("generated_at missing: %s", rec.Body.String())
	}
	seen := map[string]bool{}
	for _, row := range body.Items {
		seen[row.PlatformCode] = true
		if row.Email == "" && row.Username != "" && row.Username != "dev-admin" {
			t.Fatalf("email not projected for %s", row.Username)
		}
	}
	if !seen["teaching"] || !seen["project"] {
		t.Fatalf("report must cover teaching and project: %+v", seen)
	}

	// Platform filter and boolean flag.
	rec = srv.doReport(t, http.MethodGet, "/api/v1/reports/access-review?platform_id="+projectPlatform, "")
	body = accessReviewResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("filtered review: %d %s", rec.Code, rec.Body.String())
	}
	if body.Total != 1 || body.Items[0].PlatformCode != "project" {
		t.Fatalf("unexpected filtered report: %s", rec.Body.String())
	}

	if rec := srv.doReport(t, http.MethodGet, "/api/v1/reports/access-review?include_disabled=maybe", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for invalid include_disabled, got %d", rec.Code)
	}
	if rec := srv.doReport(t, http.MethodGet, "/api/v1/reports/access-review?platform_id=nope", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for invalid platform_id, got %d", rec.Code)
	}
	if rec := srv.doReport(t, http.MethodGet, "/api/v1/reports/access-review?format=xml", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for invalid format, got %d", rec.Code)
	}

	// CSV export: BOM, header order, one line per grant.
	rec = srv.doReport(t, http.MethodGet, "/api/v1/reports/access-review?format=csv", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("csv review: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("unexpected content type %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "access-review-") || !strings.Contains(cd, ".csv") {
		t.Fatalf("unexpected content disposition %q", cd)
	}
	raw := parseReportCSV(t, rec.Body.Bytes())
	if len(raw) != 9 {
		t.Fatalf("expected header + 8 rows, got %d lines", len(raw))
	}
	if strings.Join(raw[0], ",") != strings.Join(accessReviewColumns, ",") {
		t.Fatalf("unexpected csv header: %v", raw[0])
	}
	for i, name := range raw[0] {
		if name != accessReviewColumns[i] {
			t.Fatalf("header %d = %q, want %q", i, name, accessReviewColumns[i])
		}
	}
	if raw[1][1] == "" || raw[1][6] == "" {
		t.Fatalf("csv row missing platform/display name: %v", raw[1])
	}
}

func TestAccessReviewPlatformAPI(t *testing.T) {
	_, srv := newAccessReviewEnv(t)
	base := "/api/v1/platform-admin/" + teachingPlatform + "/reports/access-review"

	// The owner of the platform sees only that platform's grants.
	rec := srv.doReport(t, http.MethodGet, base, "alice")
	if rec.Code != http.StatusOK {
		t.Fatalf("platform review as owner: %d %s", rec.Code, rec.Body.String())
	}
	var body accessReviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Total != 4 {
		t.Fatalf("expected 4 teaching rows, got %d: %s", body.Total, rec.Body.String())
	}
	for _, row := range body.Items {
		if row.PlatformCode != "teaching" {
			t.Fatalf("platform route leaked %q", row.PlatformCode)
		}
	}

	// A platform_id query parameter cannot widen or narrow the path scope.
	rec = srv.doReport(t, http.MethodGet, base+"?platform_id="+projectPlatform, "alice")
	body = accessReviewResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Total != 4 {
		t.Fatalf("platform route must ignore platform_id, got %d rows", body.Total)
	}

	rec = srv.doReport(t, http.MethodGet, base+"?format=csv", "alice")
	if rec.Code != http.StatusOK {
		t.Fatalf("platform csv: %d %s", rec.Code, rec.Body.String())
	}
	raw := parseReportCSV(t, rec.Body.Bytes())
	if len(raw) != 5 || strings.Join(raw[0], ",") != strings.Join(accessReviewColumns, ",") {
		t.Fatalf("unexpected platform csv: %d lines, header %v", len(raw), raw[0])
	}

	// A regular member of the platform (bob) is not a super administrator.
	if rec := srv.doReport(t, http.MethodGet, base, "bob"); rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for non-owner, got %d %s", rec.Code, rec.Body.String())
	}
	// Global administrators may read any platform.
	if rec := srv.doReport(t, http.MethodGet, base, ""); rec.Code != http.StatusOK {
		t.Fatalf("global admin platform review: %d %s", rec.Code, rec.Body.String())
	}
}
