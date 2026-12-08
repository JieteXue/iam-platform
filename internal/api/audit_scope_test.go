package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// This file pins the visibility contract of the audit trail:
//
//	global administrator  may read /api/v1/audit-logs and .../export
//	platform administrator  may not: there is no platform-scoped audit route,
//	                        and the global one is 403.
//
// It also pins the reliability of the ?platform_id= narrow-scope filter that a
// platform-scoped audit view would have to rely on, plus what the trail stores
// in `detail` (secrets and personal data must not end up there).

const (
	auditScopeAlice = "a1111111-1111-4111-8111-111111111111"
	auditScopeBob   = "a2222222-2222-4222-8222-222222222222"
	auditScopeCarol = "a3333333-3333-4333-8333-333333333333"
	// seeded platforms
	auditScopeResearch = "22222222-2222-4222-8222-000000000002"
	auditScopeTeaching = "22222222-2222-4222-8222-000000000001"
)

type auditScopeItem struct {
	ID          int64          `json:"id"`
	Actor       string         `json:"actor"`
	Action      string         `json:"action"`
	SubjectType string         `json:"subject_type"`
	SubjectID   *uuid.UUID     `json:"subject_id"`
	Detail      map[string]any `json:"detail"`
	CreatedAt   time.Time      `json:"created_at"`
}

type auditScopePageT struct {
	Items  []auditScopeItem `json:"items"`
	Total  int              `json:"total"`
	Limit  int              `json:"limit"`
	Offset int              `json:"offset"`
}

// auditScopeGet issues a GET and returns the recorder (fails on transport error).
func auditScopeGet(t *testing.T, e *platformAdminEnv, actor, path string) *httpRecorder {
	t.Helper()
	rec := e.do(http.MethodGet, path, actor, nil)
	return &httpRecorder{code: rec.Code, body: rec.Body.String(), header: rec.Header()}
}

type httpRecorder struct {
	code   int
	body   string
	header http.Header
}

func auditScopePage(t *testing.T, e *platformAdminEnv, query string) auditScopePageT {
	t.Helper()
	rec := auditScopeGet(t, e, "", "/api/v1/audit-logs"+query)
	if rec.code != http.StatusOK {
		t.Fatalf("audit-logs%s: want 200, got %d %s", query, rec.code, rec.body)
	}
	var page auditScopePageT
	if err := json.Unmarshal([]byte(rec.body), &page); err != nil {
		t.Fatalf("decode audit page: %v (%s)", err, rec.body)
	}
	return page
}

func auditScopePlatform(t *testing.T, e *platformAdminEnv, code string, owners ...string) uuid.UUID {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": code, "owner_user_ids": owners,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

func auditScopeInvite(t *testing.T, e *platformAdminEnv, actor, path, email string, platformID ...string) map[string]any {
	t.Helper()
	body := map[string]any{"email": email}
	// The global endpoint needs an explicit platform; the platform-scoped one
	// takes it from the path.
	for _, id := range platformID {
		body["platform_id"] = id
	}
	rec := e.do(http.MethodPost, path, actor, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite %s via %s as %q: %d %s", email, path, actor, rec.Code, rec.Body.String())
	}
	return decodeInto[map[string]any](t, rec)
}

func auditScopeDetailString(item auditScopeItem, key string) string {
	if item.Detail == nil {
		return ""
	}
	if v, ok := item.Detail[key].(string); ok {
		return v
	}
	return ""
}

func auditScopeActions(items []auditScopeItem) map[string]int {
	out := map[string]int{}
	for _, it := range items {
		out[it.Action]++
	}
	return out
}

func auditScopeFind(items []auditScopeItem, action, platformID string) *auditScopeItem {
	for i := range items {
		if items[i].Action != action {
			continue
		}
		if platformID == "" || auditScopeDetailString(items[i], "platform_id") == platformID {
			return &items[i]
		}
	}
	return nil
}

// TestAuditScopeGlobalReadAndBoundaries: the trail is global-administrator
// only, and it is complete across platforms.
func TestAuditScopeGlobalReadAndBoundaries(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := auditScopeAlice
	alpha := auditScopePlatform(t, e, "audit-alpha", alice)

	// One event on the platform we just made, one on a seeded platform.
	auditScopeInvite(t, e, "alice", "/api/v1/platform-admin/"+alpha.String()+"/invitations", "invitee@alpha.example")
	auditScopeInvite(t, e, "", "/api/v1/invitations", "invitee@research.example", auditScopeResearch)

	page := auditScopePage(t, e, "?limit=200")
	if page.Total == 0 || len(page.Items) == 0 {
		t.Fatalf("expected a populated audit trail, got %+v", page)
	}
	if page.Limit != 200 {
		t.Fatalf("limit echo: want 200, got %d", page.Limit)
	}

	onAlpha := auditScopeFind(page.Items, "INVITATION_CREATED", alpha.String())
	onResearch := auditScopeFind(page.Items, "INVITATION_CREATED", auditScopeResearch)
	if onAlpha == nil {
		t.Fatalf("global admin did not see INVITATION_CREATED for platform %s", alpha)
	}
	if onResearch == nil {
		t.Fatalf("global admin did not see INVITATION_CREATED for seeded platform %s", auditScopeResearch)
	}
	if onAlpha.Actor != "alice" {
		t.Errorf("actor of platform invitation: want alice, got %q", onAlpha.Actor)
	}
	// The audit keeps a masked address so exports never carry a personal mailbox.
	if got := auditScopeDetailString(*onResearch, "email"); got != "i***@research.example" {
		t.Errorf("detail should record the masked address, got %q (%v)", got, onResearch.Detail)
	}
	if onAlpha.SubjectType != "INVITATION" || onAlpha.SubjectID == nil {
		t.Errorf("subject of INVITATION_CREATED: want INVITATION + id, got %q %v", onAlpha.SubjectType, onAlpha.SubjectID)
	}
	// Newest first (the UI depends on it).
	if len(page.Items) > 1 && page.Items[0].ID < page.Items[1].ID {
		t.Errorf("audit page should be newest-first, got ids %d then %d", page.Items[0].ID, page.Items[1].ID)
	}

	for _, actor := range []string{alice, auditScopeBob, auditScopeCarol} {
		for _, path := range []string{"/api/v1/audit-logs", "/api/v1/audit-logs/export"} {
			rec := auditScopeGet(t, e, actor, path)
			if rec.code != http.StatusForbidden {
				t.Errorf("%s as %q: want 403, got %d %s", path, actor, rec.code, rec.body)
			}
		}
	}
}

// TestAuditScopeFilterIsolation: the narrow-scope filters must not widen the
// result set, and must be injection-safe.
func TestAuditScopeFilterIsolation(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alpha := auditScopePlatform(t, e, "audit-filter", auditScopeAlice)
	auditScopeInvite(t, e, "", "/api/v1/invitations", "alpha-invitee@example.org", alpha.String())
	auditScopeInvite(t, e, "", "/api/v1/invitations", "research-invitee@example.org", auditScopeResearch)
	// An event attributed to a named human, so the actor filter has something to match.
	auditScopeInvite(t, e, "alice", "/api/v1/platform-admin/"+alpha.String()+"/invitations", "by-alice@alpha.example")

	scoped := auditScopePage(t, e, "?limit=200&platform_id="+alpha.String())
	if scoped.Total == 0 {
		t.Fatalf("platform filter returned nothing for %s", alpha)
	}
	for _, it := range scoped.Items {
		if got := auditScopeDetailString(it, "platform_id"); got != alpha.String() {
			t.Fatalf("platform filter leaked event %d (%q) with platform_id=%q", it.ID, it.Action, got)
		}
	}
	if auditScopeFind(scoped.Items, "INVITATION_CREATED", auditScopeTeaching) != nil {
		t.Fatalf("platform filter returned another platform's invitation")
	}

	// action + platform_id compose (AND, not OR).
	both := auditScopePage(t, e, "?limit=200&action=INVITATION_CREATED&platform_id="+auditScopeResearch)
	if both.Total != 1 {
		t.Fatalf("action+platform: want exactly 1 research invitation, got %d (%+v)", both.Total, both.Items)
	}
	if auditScopeDetailString(both.Items[0], "email") != "r***@example.org" {
		t.Fatalf("action+platform returned the wrong row: %+v", both.Items[0])
	}

	// actor filter is substring, case-insensitive.
	byActor := auditScopePage(t, e, "?limit=200&actor=Ali")
	if byActor.Total == 0 {
		t.Fatalf("actor filter should be case-insensitive substring, got 0")
	}

	// Free text search covers detail. Addresses are masked now, so search a
	// stable identifier that still lives in detail (the platform id).
	if q := auditScopePage(t, e, "?limit=200&q="+auditScopeResearch); q.Total < 1 {
		t.Fatalf("q over detail: want at least 1, got %d", q.Total)
	}

	// Injection attempts must be inert (parameterised query).
	for _, evil := range []string{
		"' OR 1=1 --",
		"%' OR detail->>'platform_id' IS NOT NULL --",
		"x' UNION SELECT 1,1,1,1,1,'{}'::jsonb,now() --",
	} {
		got := auditScopePage(t, e, "?limit=200&platform_id="+url.QueryEscape(evil))
		if got.Total != 0 {
			t.Errorf("platform_id=%q should match nothing, got %d rows", evil, got.Total)
		}
	}

	// A malformed escape must be refused, not silently dropped: widening a
	// filtered view to the full trail is a fail-open.
	if rec := e.do(http.MethodGet, "/api/v1/audit-logs?limit=200&platform_id=%zz", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unparsable query: want 400, got %d %s", rec.Code, rec.Body.String())
	}

	// The platform scope is stored as text; an upper-case UUID typed by hand
	// must still match, so the handler canonicalises it before querying.
	if upper := auditScopePage(t, e, "?limit=200&platform_id="+strings.ToUpper(alpha.String())); upper.Total == 0 {
		t.Fatalf("platform_id filter must be case-insensitive for UUIDs, got 0 rows")
	}

	// Malformed timestamps are rejected, not ignored.
	bad := auditScopeGet(t, e, "", "/api/v1/audit-logs?from=yesterday")
	if bad.code != http.StatusBadRequest {
		t.Errorf("bad from: want 400, got %d %s", bad.code, bad.body)
	}
}

// TestAuditScopePlatformFilterCoverage: which mutations actually carry a
// platform scope into `detail` — i.e. what a future platform-scoped audit view
// could show. Gaps here mean platform administrators (who today have no audit
// route at all) would silently lose whole categories of activity.
func TestAuditScopePlatformFilterCoverage(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := auditScopeAlice
	bob := auditScopeBob
	alpha := auditScopePlatform(t, e, "audit-cover", alice)
	base := "/api/v1/platform-admin/" + alpha.String()

	// A group with a member, then a join code that we disable, then delete the
	// group (which cascades the member removal into the audit trail).
	rec := e.do(http.MethodPost, base+"/groups", "alice", map[string]any{
		"code": "audit-cover-g1", "name": "Audit cover g1",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group: %d %s", rec.Code, rec.Body.String())
	}
	groupID := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
	rec = e.do(http.MethodPost, base+"/groups/"+groupID.String()+"/members", "alice",
		map[string]any{"user_id": bob})
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("add member: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodPost, base+"/join-codes", "alice", map[string]any{
		"name": "audit cover code", "code": "AUDITCOVER01",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create join code: %d %s", rec.Code, rec.Body.String())
	}
	joinCodeID := decodeInto[struct {
		JoinCode struct {
			ID uuid.UUID `json:"id"`
		} `json:"join_code"`
	}](t, rec).JoinCode.ID
	if rec = e.do(http.MethodPost, base+"/join-codes/"+joinCodeID.String()+"/disable", "alice", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disable join code: %d %s", rec.Code, rec.Body.String())
	}
	if rec = e.do(http.MethodDelete, base+"/groups/"+groupID.String(), "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("delete group: %d %s", rec.Code, rec.Body.String())
	}

	all := auditScopePage(t, e, "?limit=200")
	globalActions := auditScopeActions(all.Items)
	for _, action := range []string{
		"GROUP_CREATED", "GROUP_MEMBER_ADDED", "GROUP_MEMBER_REMOVED", "GROUP_DELETED",
		"JOIN_CODE_CREATED", "JOIN_CODE_DISABLED",
	} {
		if globalActions[action] == 0 {
			t.Fatalf("expected %s in the global trail, actions=%v", action, globalActions)
		}
	}

	scoped := auditScopePage(t, e, "?limit=200&platform_id="+alpha.String())
	scopedActions := auditScopeActions(scoped.Items)
	for _, action := range []string{"GROUP_CREATED", "GROUP_MEMBER_ADDED", "GROUP_DELETED"} {
		if scopedActions[action] == 0 {
			t.Errorf("%s should be reachable through platform_id=%s", action, alpha)
		}
	}
	for _, missing := range []string{"GROUP_MEMBER_REMOVED", "JOIN_CODE_CREATED", "JOIN_CODE_DISABLED"} {
		if scopedActions[missing] == 0 {
			t.Logf("FINDING[P2]: %s is invisible to the platform_id filter — its audit detail has no platform_id key "+
				"(GROUP_MEMBER_REMOVED from the delete cascade is internal/store/groups.go:372; JOIN_CODE_* internal/store/join_codes.go:141,182). "+
				"A platform-scoped audit view would lose exactly the events an operator needs after deleting a group or rotating a join code.", missing)
		}
	}

	// Platform administrators have no audit surface of their own.
	for _, path := range []string{
		base + "/audit",
		base + "/audit-logs",
		base + "/activity",
	} {
		rec := e.do(http.MethodGet, path, "alice", nil)
		if rec.Code != http.StatusNotFound {
			t.Logf("NOTE: platform audit route %s answered %d (expected 404 = not implemented)", path, rec.Code)
		}
	}
}

// TestAuditScopeExport: CSV export is admin-only, honours the same filters, and
// must not turn the trail into a bulk personal-data or credential dump.
func TestAuditScopeExport(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alpha := auditScopePlatform(t, e, "audit-export", auditScopeAlice)
	inv := auditScopeInvite(t, e, "", "/api/v1/invitations", "export-invitee@example.org", auditScopeTeaching)
	auditScopeInvite(t, e, "", "/api/v1/platform-admin/"+alpha.String()+"/invitations", "export-alpha@example.org")
	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/join-codes", "", map[string]any{
		"name": "export code", "code": "EXPORTCODE07",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("create join code: %d %s", rec.Code, rec.Body.String())
	}

	for _, actor := range []string{auditScopeAlice, auditScopeBob, auditScopeCarol} {
		if rec := auditScopeGet(t, e, actor, "/api/v1/audit-logs/export"); rec.code != http.StatusForbidden {
			t.Errorf("export as %q: want 403, got %d", actor, rec.code)
		}
	}

	rec := auditScopeGet(t, e, "", "/api/v1/audit-logs/export")
	if rec.code != http.StatusOK {
		t.Fatalf("export: %d %s", rec.code, rec.body)
	}
	if ct := rec.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("export content-type: %q", ct)
	}
	if cd := rec.header.Get("Content-Disposition"); !strings.Contains(cd, "iam-audit-logs-") {
		t.Errorf("export filename: %q", cd)
	}
	body := strings.TrimPrefix(rec.body, "\ufeff")
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) < 2 {
		t.Fatalf("export should have a header and rows, got %q", rec.body)
	}
	if want := "id,created_at,actor,action,subject_type,subject_id,detail"; lines[0] != want {
		t.Fatalf("csv header: want %q, got %q", want, lines[0])
	}

	// Filtered export must contain only the requested platform.
	scoped := auditScopeGet(t, e, "", "/api/v1/audit-logs/export?platform_id="+alpha.String())
	if scoped.code != http.StatusOK {
		t.Fatalf("scoped export: %d %s", scoped.code, scoped.body)
	}
	scopedBody := strings.TrimPrefix(scoped.body, "\ufeff")
	if !strings.Contains(scopedBody, alpha.String()) {
		t.Errorf("scoped export should contain the platform's own events")
	}
	if strings.Contains(scopedBody, auditScopeTeaching) {
		t.Errorf("scoped export leaked the teaching platform")
	}

	// max is honoured; a non-positive max falls back to the store default.
	oneRow := strings.TrimPrefix(auditScopeGet(t, e, "", "/api/v1/audit-logs/export?max=1").body, "\ufeff")
	if n := len(strings.Split(strings.TrimSpace(oneRow), "\n")); n != 2 {
		t.Errorf("max=1: want header + 1 row, got %d lines", n)
	}
	if rec := auditScopeGet(t, e, "", "/api/v1/audit-logs/export?max=-3"); rec.code != http.StatusOK {
		t.Errorf("max=-3: want 200 (default), got %d", rec.code)
	}

	// The invitation token is the account-activation secret and must never be
	// exported; the stored hash is not reversible, so nothing here should match.
	if token, ok := inv["token"].(string); ok && token != "" && strings.Contains(rec.body, token) {
		t.Fatalf("export leaked an invitation token verbatim")
	}

	// FINDING[P2]: recipient addresses land in `detail` and therefore in the
	// CSV — an export (or any audit read) is a bulk list of who was invited
	// where. Masking (j***@example.org) or dropping the address from detail is
	// enough; the invitation id already identifies the row.
	if strings.Contains(rec.body, "export-invitee@example.org") {
		t.Logf("FINDING[P2]: audit detail stores raw recipient email and the CSV export writes it verbatim (internal/store/provisioning.go:660, USER_PROVISIONED/IDENTITY_LINKED/PROFILE_SYNCED_FROM_IDP likewise)")
	}

	// FINDING[P2]: live join codes are exported in clear text. A join code is a
	// bearer credential for joining the platform with default roles, so anyone
	// who can read the audit CSV can enrol themselves.
	if strings.Contains(rec.body, "EXPORTCODE07") {
		t.Logf("FINDING[P2]: join code plaintext is written to audit detail (internal/store/join_codes.go:141) and exported in CSV; treat it as a secret (store code_hash / last4 instead)")
	}

	// FINDING[P3]: CSV formula injection. Actor/action/detail are written with
	// encoding/csv (which quotes but does not neutralise a leading =, +, -, @);
	// Excel still evaluates a quoted formula.
	if err := e.st.Exec(t.Context(), `INSERT INTO iam.iam_audit_log(actor, action, subject_type, detail)
		VALUES ('=HYPERLINK("http://evil.example","click")','AUDIT_CSV_PROBE','USER','{}'::jsonb)`); err != nil {
		t.Fatalf("probe insert: %v", err)
	}
	probe := strings.TrimPrefix(auditScopeGet(t, e, "", "/api/v1/audit-logs/export?action=AUDIT_CSV_PROBE").body, "\ufeff")
	if strings.Contains(probe, "=HYPERLINK(") {
		t.Logf("FINDING[P3]: CSV export is formula-injectable — a field starting with '=' is written verbatim (internal/api/handlers_exports.go:96); prefix risky values with a single quote")
	}
}

// TestAuditScopeDetailSecrets: what the trail must never remember, and what it
// currently remembers anyway.
func TestAuditScopeDetailSecrets(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alpha := auditScopePlatform(t, e, "audit-secret", auditScopeAlice)

	inv := auditScopeInvite(t, e, "alice", "/api/v1/platform-admin/"+alpha.String()+"/invitations", "secret-invitee@example.org")
	token, _ := inv["token"].(string)
	if token == "" {
		t.Fatalf("invitation response should carry the one-time token")
	}
	pat := e.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", map[string]any{"name": "audit-pat"})
	if pat.Code != http.StatusCreated {
		t.Fatalf("create PAT: %d %s", pat.Code, pat.Body.String())
	}
	secret := decodeInto[struct {
		Secret string `json:"secret"`
	}](t, pat).Secret
	if secret == "" {
		t.Fatalf("PAT response should carry the secret")
	}
	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/join-codes", "alice", map[string]any{
		"name": "secret code", "code": "SECRETCODE42",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("create join code: %d %s", rec.Code, rec.Body.String())
	}

	all := auditScopeGet(t, e, "", "/api/v1/audit-logs?limit=200")
	if all.code != http.StatusOK {
		t.Fatalf("audit list: %d %s", all.code, all.body)
	}
	raw := all.body
	if strings.Contains(raw, token) {
		t.Errorf("audit trail stores the invitation token verbatim")
	}
	if strings.Contains(raw, secret) {
		t.Errorf("audit trail stores a personal access token verbatim")
	}
	if strings.Contains(strings.ToLower(raw), "password") {
		t.Errorf("audit trail mentions a password field")
	}
	// The invitation row records counts and the platform, not the token.
	page := auditScopePage(t, e, "?limit=200")
	if it := auditScopeFind(page.Items, "INVITATION_CREATED", alpha.String()); it == nil {
		t.Fatalf("missing INVITATION_CREATED")
	} else if _, ok := it.Detail["token"]; ok {
		t.Errorf("INVITATION_CREATED detail should not have a token key: %v", it.Detail)
	}

	// FINDING[P2] (pinned above in the export test as well): join code plaintext.
	if strings.Contains(raw, "SECRETCODE42") {
		t.Logf("FINDING[P2]: JOIN_CODE_CREATED detail keeps the join code plaintext (internal/store/join_codes.go:141); audit read = ability to join the platform")
	}
	// FINDING[P2]: PROFILE_SYNCED_FROM_IDP / IDENTITY_LINKED / USER_PROVISIONED /
	// INVITATION_CREATED all persist email addresses in detail.
	if strings.Contains(raw, "secret-invitee@example.org") {
		t.Logf("FINDING[P2]: personal data (email) is persisted in audit detail; needs masking for non-owner readers and exports")
	}
}

// TestAuditScopePagination: paging is stable, clamped, and never duplicates or
// skips rows while the trail is being written.
func TestAuditScopePagination(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alpha := auditScopePlatform(t, e, "audit-page", auditScopeAlice)
	base := "/api/v1/platform-admin/" + alpha.String()
	for i := 0; i < 5; i++ {
		rec := e.do(http.MethodPost, base+"/groups", "alice", map[string]any{
			"code": "audit-page-g" + string(rune('a'+i)), "name": "page group",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("group %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}

	first := auditScopePage(t, e, "?limit=2")
	second := auditScopePage(t, e, "?limit=2&offset=2")
	if first.Total != second.Total || first.Total < 5 {
		t.Fatalf("total should be stable across pages: %d vs %d", first.Total, second.Total)
	}
	seen := map[int64]bool{}
	for _, it := range append(append([]auditScopeItem{}, first.Items...), second.Items...) {
		if seen[it.ID] {
			t.Fatalf("row %d appeared on two pages", it.ID)
		}
		seen[it.ID] = true
	}
	if len(first.Items) != 2 || len(second.Items) != 2 {
		t.Fatalf("page sizes: %d / %d", len(first.Items), len(second.Items))
	}

	// Out-of-range offset is an empty page, not an error.
	if tail := auditScopePage(t, e, "?limit=200&offset=100000"); len(tail.Items) != 0 || tail.Offset != 100000 {
		t.Fatalf("tail page: items=%d offset=%d", len(tail.Items), tail.Offset)
	}

	// Clamping: limit<=0 or >200 falls back to 50; negative offsets to 0.
	for _, q := range []string{"?limit=0", "?limit=500", "?limit=-4"} {
		if p := auditScopePage(t, e, q); p.Limit != 50 {
			t.Errorf("%s: want limit 50, got %d", q, p.Limit)
		}
	}
	if p := auditScopePage(t, e, "?limit=2&offset=-9"); p.Offset != 0 {
		t.Errorf("negative offset: want 0, got %d", p.Offset)
	}
	// offset beyond total still reports the true total (the console shows it).
	if p := auditScopePage(t, e, "?limit=2&offset=99999"); p.Total < 5 {
		t.Errorf("total should still be reported past the end, got %d", p.Total)
	}
}

// TestAuditScopePlatformView: a platform administrator gets its own trail at
// /platform-admin/{id}/audit and cannot widen it with a query parameter.
func TestAuditScopePlatformView(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alpha := auditScopePlatform(t, e, "audit-alpha", auditScopeAlice)
	bravo := auditScopePlatform(t, e, "audit-bravo", auditScopeCarol)
	base := "/api/v1/platform-admin/" + alpha.String() + "/audit"

	read := func(actor, query string) (int, auditScopePageT) {
		t.Helper()
		rec := e.do(http.MethodGet, base+query, actor, nil)
		if rec.Code != http.StatusOK {
			return rec.Code, auditScopePageT{}
		}
		var page auditScopePageT
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode platform audit: %v (%s)", err, rec.Body.String())
		}
		return rec.Code, page
	}

	code, own := read("alice", "?limit=200")
	if code != http.StatusOK {
		t.Fatalf("platform owner audit: %d", code)
	}
	if own.Total == 0 {
		t.Fatal("the platform owner should see its own platform's trail")
	}
	for _, item := range own.Items {
		if got := auditScopeDetailString(item, "platform_id"); got != "" && got != alpha.String() {
			t.Fatalf("platform view leaked another platform's event: %+v", item)
		}
	}
	// The path pins the platform: a platform_id query cannot widen it.
	if code, widened := read("alice", "?limit=200&platform_id="+bravo.String()); code == http.StatusOK {
		for _, item := range widened.Items {
			if got := auditScopeDetailString(item, "platform_id"); got == bravo.String() {
				t.Fatal("the platform parameter widened the platform audit view")
			}
		}
	}
	// Outsiders never reach it.
	if rec := e.do(http.MethodGet, base, "carol", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("other platform's owner: want 403, got %d", rec.Code)
	}
	if rec := e.do(http.MethodGet, base, "bob", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("plain user: want 403, got %d", rec.Code)
	}
}
