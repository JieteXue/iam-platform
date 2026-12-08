package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// --- helpers ---------------------------------------------------------------

func mfPlatform(t *testing.T, e *platformAdminEnv, code string, owners ...uuid.UUID) uuid.UUID {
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

func mfGroup(t *testing.T, e *platformAdminEnv, pid uuid.UUID, code string, extra map[string]any) uuid.UUID {
	t.Helper()
	body := map[string]any{"code": code, "name": code}
	for k, v := range extra {
		body[k] = v
	}
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+pid.String()+"/groups", "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

func mfURL(pid, gid uuid.UUID, suffix string) string {
	return "/api/v1/platform-admin/" + pid.String() + "/groups/" + gid.String() + suffix
}

// mfRaw sends a body verbatim (for malformed JSON cases).
func mfRaw(t *testing.T, e *platformAdminEnv, method, path, actor, raw string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(raw))
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

type mfPage struct {
	Items []struct {
		ID         uuid.UUID `json:"id"`
		Username   string    `json:"username"`
		Email      string    `json:"email"`
		EmployeeID string    `json:"employee_id"`
	} `json:"items"`
	Total int `json:"total"`
}

func mfPreviewUsers(t *testing.T, rec *httptest.ResponseRecorder) mfPage {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[mfPage](t, rec)
}

func mfGroupMembers(t *testing.T, e *platformAdminEnv, pid, gid uuid.UUID) int {
	t.Helper()
	rec := e.do(http.MethodGet, mfURL(pid, gid, "/members?limit=200"), "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		Total int `json:"total"`
	}](t, rec).Total
}

// mfRawItems returns the raw JSON items of a page so tests can assert that a
// field is absent rather than just empty.
func mfRawItems(t *testing.T, rec *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("page: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		Items []map[string]any `json:"items"`
	}](t, rec).Items
}

// mfAssertPlatformTrimmed asserts every item exposes only the identity
// handle. Mailbox, staff id, login history and provisioner are contact data and
// must be absent or empty on a platform surface.
func mfAssertPlatformTrimmed(t *testing.T, where string, items []map[string]any) {
	t.Helper()
	for _, it := range items {
		for _, k := range []string{"email", "employee_id", "provisioned_by"} {
			if v, ok := it[k]; ok && v != "" {
				t.Fatalf("%s leaked %q: %v", where, k, it)
			}
		}
		if v, ok := it["last_login_at"]; ok && v != nil {
			t.Fatalf("%s leaked last_login_at: %v", where, it)
		}
	}
}

// mfAssertEmailsPresent is the inverse: an IAM administrator still receives
// the full account record, so email must survive there.
func mfAssertEmailsPresent(t *testing.T, where string, items []map[string]any) {
	t.Helper()
	if len(items) == 0 {
		t.Fatalf("%s returned no items to inspect", where)
	}
	for _, it := range items {
		if v, _ := it["email"].(string); v == "" {
			t.Fatalf("%s should include email for an IAM administrator: %v", where, it)
		}
	}
}

// mfPlatformAudit is the platform-scoped audit view a platform administrator
// sees; it only returns rows whose detail carries that platform_id.
func mfPlatformAudit(t *testing.T, e *platformAdminEnv, pid uuid.UUID, action string) []map[string]any {
	t.Helper()
	path := "/api/v1/platform-admin/" + pid.String() + "/audit?limit=200&action=" + action
	return mfRawItems(t, e.do(http.MethodGet, path, "alice", nil))
}

// mfAuditTotal counts audit rows, optionally filtered by action.
func mfAuditTotal(t *testing.T, e *platformAdminEnv, action string) int {
	t.Helper()
	path := "/api/v1/audit-logs?limit=1"
	if action != "" {
		path += "&action=" + action
	}
	rec := e.do(http.MethodGet, path, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit logs: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		Total int `json:"total"`
	}](t, rec).Total
}

func mfUsernames(p mfPage) []string {
	out := make([]string, 0, len(p.Items))
	for _, i := range p.Items {
		out = append(out, i.Username)
	}
	return out
}

func mfContains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// tree builds a one-rule filter tree.
func mfTree(field, op string, value any) map[string]any {
	return map[string]any{
		"combinator": "and",
		"rules":      []any{map[string]any{"field": field, "operator": op, "value": value}},
	}
}

// --- 1. preview / impact / diff are read-only -------------------------------

func TestMemberFilterPreviewHasNoSideEffects(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	alpha := mfPlatform(t, e, "alpha", alice)
	g := mfGroup(t, e, alpha, "class-a", nil)
	// One existing direct member so the group is not empty.
	if rec := e.do(http.MethodPost, mfURL(alpha, g, "/members"), "alice", map[string]any{"user_id": alice.String()}); rec.Code != http.StatusOK {
		t.Fatalf("seed member: %d %s", rec.Code, rec.Body.String())
	}

	membersBefore := mfGroupMembers(t, e, alpha, g)
	auditBefore := mfAuditTotal(t, e, "")
	filter := mfTree("username", "contains", "o") // matches bob/carol

	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/groups/member-filter/preview", "alice", filter); rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	rec := e.do(http.MethodPost, mfURL(alpha, g, "/member-filter/impact"), "alice", filter)
	if rec.Code != http.StatusOK {
		t.Fatalf("impact: %d %s", rec.Code, rec.Body.String())
	}
	impact := decodeInto[struct {
		Added   int `json:"added"`
		Removed int `json:"removed"`
	}](t, rec)
	if impact.Added < 1 {
		t.Fatalf("impact should report candidates, got %+v", impact)
	}
	rec = e.do(http.MethodPost, mfURL(alpha, g, "/member-filter/diff"), "alice", filter)
	if rec.Code != http.StatusOK {
		t.Fatalf("diff: %d %s", rec.Code, rec.Body.String())
	}
	diff := decodeInto[struct {
		Added        []map[string]any `json:"added"`
		Removed      []map[string]any `json:"removed"`
		AddedTotal   int              `json:"added_total"`
		RemovedTotal int              `json:"removed_total"`
	}](t, rec)
	if len(diff.Added) != impact.Added || diff.AddedTotal != impact.Added {
		t.Fatalf("diff and impact disagree: %+v vs %+v", diff, impact)
	}

	if got := mfGroupMembers(t, e, alpha, g); got != membersBefore {
		t.Fatalf("preview/impact/diff changed members: %d -> %d", membersBefore, got)
	}
	if got := mfAuditTotal(t, e, ""); got != auditBefore {
		t.Fatalf("preview/impact/diff wrote audit rows: %d -> %d", auditBefore, got)
	}
	if got := mfAuditTotal(t, e, "GROUP_MEMBERS_ADDED_BY_FILTER"); got != 0 {
		t.Fatalf("read-only endpoints must not audit filter application, got %d", got)
	}
}

// --- 2. platform scope of the filter surface --------------------------------

func TestMemberFilterPlatformScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	carol := uuid.MustParse("a3333333-3333-4333-8333-333333333333")
	alpha := mfPlatform(t, e, "alpha", alice)
	bravo := mfPlatform(t, e, "bravo", carol)
	alphaGroup := mfGroup(t, e, alpha, "a-g", nil)
	bravoGroup := mfGroup(t, e, bravo, "b-g", nil)
	globalGroup := uuid.MustParse("b1111111-1111-4111-8111-111111111111") // seeded GLOBAL group

	// in_platform pointing at another platform is rejected before evaluation.
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/groups/member-filter/preview", "alice",
		mfTree("in_platform", "is", bravo.String()))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-platform in_platform: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Group-addressed endpoints refuse groups that belong elsewhere.
	for _, suffix := range []string{"/member-filter/impact", "/member-filter/diff", "/members/filter"} {
		rec := e.do(http.MethodPost, mfURL(alpha, bravoGroup, suffix), "alice", mfTree("username", "contains", "a"))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s on foreign group: want 403, got %d %s", suffix, rec.Code, rec.Body.String())
		}
	}
	rec = e.do(http.MethodPost, mfURL(alpha, globalGroup, "/member-filter/impact"), "alice", mfTree("username", "contains", "a"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GLOBAL group through platform path: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// A non-administrator is refused outright.
	rec = e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/groups/member-filter/preview", "bob",
		mfTree("username", "contains", "a"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("plain user preview: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Applying a filter is confined to the addressed platform's group.
	if rec := e.do(http.MethodPost, mfURL(alpha, alphaGroup, "/members/filter"), "alice", mfTree("username", "equals", "bob")); rec.Code != http.StatusOK {
		t.Fatalf("apply on own group: %d %s", rec.Code, rec.Body.String())
	}
	if got := mfGroupMembers(t, e, bravo, bravoGroup); got != 0 {
		t.Fatalf("bravo group must stay empty, got %d members", got)
	}
}

// --- 3. validation ----------------------------------------------------------

func TestMemberFilterValidation(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	alpha := mfPlatform(t, e, "alpha", alice)
	g := mfGroup(t, e, alpha, "class-a", nil)
	preview := "/api/v1/platform-admin/" + alpha.String() + "/groups/member-filter/preview"

	// First request as alice provisions her identity (2 audit rows); warm up so
	// the side-effect counters below only reflect the filter endpoints.
	if rec := e.do(http.MethodGet, "/api/v1/me/profile", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("warm up alice: %d %s", rec.Code, rec.Body.String())
	}
	auditBefore := mfAuditTotal(t, e, "")
	membersBefore := mfGroupMembers(t, e, alpha, g)

	// Malformed JSON is rejected by the decoder (400) before validation.
	if rec := mfRaw(t, e, http.MethodPost, preview, "alice", `{"rules": [`); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON: want 400, got %d %s", rec.Code, rec.Body.String())
	}

	deep := map[string]any{"combinator": "and", "rules": []any{mfTree("username", "contains", "a")}}
	for i := 0; i < 8; i++ {
		deep = map[string]any{"combinator": "and", "rules": []any{deep}}
	}
	rules := make([]any, 0, 61)
	for i := 0; i < 61; i++ {
		rules = append(rules, map[string]any{"field": "username", "operator": "contains", "value": fmt.Sprintf("u%d", i)})
	}

	cases := []struct {
		name string
		body any
	}{
		{"unknown field", mfTree("nope", "contains", "a")},
		{"unknown operator", mfTree("username", "regex", "a")},
		{"operator mismatch", mfTree("status", "contains", "active")},
		{"too deep", deep},
		{"too many rules", map[string]any{"combinator": "and", "rules": rules}},
		{"not an object", []any{1, 2}},
		{"bad in_platform id", mfTree("in_platform", "is", "not-a-uuid")},
		{"bad in_group id", mfTree("in_group", "is", "nope")},
		{"bad combinator", map[string]any{"combinator": "xor", "rules": []any{}}},
		{"rules not a list", map[string]any{"combinator": "and", "rules": "x"}},
	}
	for _, c := range cases {
		rec := e.do(http.MethodPost, preview, "alice", c.body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: want 422, got %d %s", c.name, rec.Code, rec.Body.String())
		}
		// The same rule must be refused when stored through group PATCH.
		rec = e.do(http.MethodPatch, mfURL(alpha, g, ""), "alice", map[string]any{"member_filter": c.body})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s via PATCH: want 422, got %d %s", c.name, rec.Code, rec.Body.String())
		}
	}

	if got := mfGroupMembers(t, e, alpha, g); got != membersBefore {
		t.Fatalf("invalid filters changed members: %d -> %d", membersBefore, got)
	}
	if got := mfAuditTotal(t, e, ""); got != auditBefore {
		t.Fatalf("invalid filters wrote audit rows: %d -> %d", auditBefore, got)
	}
}

// --- 4. applying a filter keeps normal binding semantics --------------------

func TestMemberFilterApplySemantics(t *testing.T) {
	e := newPlatformAdminEnv(t)
	ctx := context.Background()
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	carol := uuid.MustParse("a3333333-3333-4333-8333-333333333333")
	alpha := mfPlatform(t, e, "alpha", alice)
	mfPlatform(t, e, "bravo", carol)

	role := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, e.do(http.MethodPost, "/api/v1/platforms/"+alpha.String()+"/roles", "", map[string]any{"code": "editor", "name": "Editor"}))
	perm := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, e.do(http.MethodPost, "/api/v1/platforms/"+alpha.String()+"/permissions", "", map[string]any{
		"code": "doc.edit", "name": "Edit doc", "resource_type": "document", "action": "edit",
	}))
	if rec := e.do(http.MethodPut, "/api/v1/roles/"+role.ID.String()+"/permissions", "", map[string]any{"permission_ids": []string{perm.ID.String()}}); rec.Code != http.StatusOK {
		t.Fatalf("set role permissions: %d %s", rec.Code, rec.Body.String())
	}

	g := mfGroup(t, e, alpha, "team", nil)
	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/bindings", "alice", map[string]any{
		"group_id": g.String(), "role_id": role.ID.String(), "scope_type": "GLOBAL",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("bind role: %d %s", rec.Code, rec.Body.String())
	}

	auditBefore := mfAuditTotal(t, e, "GROUP_MEMBERS_ADDED_BY_FILTER")
	filter := mfTree("username", "equals", "bob")
	rec := e.do(http.MethodPost, mfURL(alpha, g, "/members/filter"), "alice", filter)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	if added := decodeInto[struct {
		Added int `json:"added"`
	}](t, rec).Added; added != 1 {
		t.Fatalf("expected 1 member added, got %d", added)
	}
	// Idempotent: re-applying selects the same person but does not duplicate.
	rec = e.do(http.MethodPost, mfURL(alpha, g, "/members/filter"), "alice", filter)
	if added := decodeInto[struct {
		Added int `json:"added"`
	}](t, rec).Added; added != 0 {
		t.Fatalf("second apply must add 0, got %d", added)
	}
	if got := mfGroupMembers(t, e, alpha, g); got != 1 {
		t.Fatalf("expected exactly 1 member, got %d", got)
	}
	if got := mfAuditTotal(t, e, "GROUP_MEMBERS_ADDED_BY_FILTER"); got != auditBefore+1 {
		t.Fatalf("filter application must be audited once: %d -> %d", auditBefore, got)
	}

	// The platform-scoped audit view only lists rows whose detail carries the
	// platform_id; a bulk add without it silently disappears from the console.
	scoped := mfPlatformAudit(t, e, alpha, "GROUP_MEMBERS_ADDED_BY_FILTER")
	if len(scoped) == 0 {
		t.Fatal("platform audit view lost the filter-apply event")
	}
	if detail, ok := scoped[0]["detail"].(map[string]any); !ok || detail["platform_id"] != alpha.String() {
		t.Fatalf("filter-apply audit detail must carry platform_id=%s, got %v", alpha, scoped[0]["detail"])
	}

	// The audit row and the outbox event use the same shape as a single-member
	// add: one GROUP_MEMBER_ADDED per person, with the platform attached.
	evts, err := e.st.ListOutboxEvents(ctx, 200, "")
	if err != nil {
		t.Fatalf("list outbox: %v", err)
	}
	perMember := 0
	for _, ev := range evts {
		if ev.EventType != "GROUP_MEMBER_ADDED" || ev.AggregateID != g {
			continue
		}
		perMember++
		if got := ev.Payload["platform_id"]; got != alpha.String() {
			t.Fatalf("outbox GROUP_MEMBER_ADDED platform_id = %v, want %s", got, alpha)
		}
	}
	if perMember != 1 {
		t.Fatalf("expected 1 GROUP_MEMBER_ADDED outbox event for the bulk add, got %d", perMember)
	}

	// The member inherits the role through the ordinary binding graph, in this
	// platform only.
	allow, err := e.st.Check(ctx, model.CheckRequest{
		UserID: bob, Platform: "alpha", Action: "doc.edit",
		Resource: model.CheckResource{Type: "document"},
	})
	if err != nil || !allow.Allowed {
		t.Fatalf("bob should gain edit in alpha: %+v err=%v", allow, err)
	}
	deny, err := e.st.Check(ctx, model.CheckRequest{
		UserID: bob, Platform: "bravo", Action: "doc.edit",
		Resource: model.CheckResource{Type: "document"},
	})
	if err != nil || deny.Allowed {
		t.Fatalf("bob must not gain edit in prod: %+v err=%v", deny, err)
	}
	if other, err := e.st.Check(ctx, model.CheckRequest{
		UserID: carol, Platform: "alpha", Action: "doc.edit",
		Resource: model.CheckResource{Type: "document"},
	}); err != nil || other.Allowed {
		t.Fatalf("carol must not be granted by bob's membership: %+v err=%v", other, err)
	}

	// A dynamic group (member_filter stored on the group) materialises members
	// and clearing the filter restores the original state.
	dyn := mfGroup(t, e, alpha, "dynamic", map[string]any{
		"member_filter": mfTree("username", "starts_with", "car"),
	})
	if got := mfGroupMembers(t, e, alpha, dyn); got != 1 {
		t.Fatalf("dynamic group should materialise carol, got %d", got)
	}
	if rec := e.do(http.MethodPatch, mfURL(alpha, dyn, ""), "alice", map[string]any{"clear_member_filter": true}); rec.Code != http.StatusOK {
		t.Fatalf("clear filter: %d %s", rec.Code, rec.Body.String())
	}
	if got := mfGroupMembers(t, e, alpha, dyn); got != 0 {
		t.Fatalf("clearing the filter should drop dynamic members, got %d", got)
	}
}

// --- 5. directory exposure through the filter surface ----------------------
//
// A platform administrator's smart-group rule must be bounded by their
// platform: it may not select the whole active directory, another platform's
// members, or members of a group they cannot see. These were P2 findings in
// the security review; each case below is now a regression test.

func TestMemberFilterDirectoryExposure(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	project := mfPlatform(t, e, "alpha", alice)
	teaching := uuid.MustParse("22222222-2222-4222-8222-000000000001")
	unreferencedGlobal := "b1111111-1111-4111-8111-111111111111" // seeded, not referenced by alpha
	privateTeachingGroup := "b3333333-3333-4333-8333-333333333333"
	publicGlobal := gssCreateGlobalGroup(t, e, "mf-public-global", true)
	gssAddMember(t, e, "/api/v1", publicGlobal.String(), "", gssCarolID)

	preview := "/api/v1/platform-admin/" + project.String() + "/groups/member-filter/preview"

	// Neither an empty legacy object nor an empty rule tree may dump the
	// directory: both select every active account with contact data.
	for _, body := range []any{
		map[string]any{},
		map[string]any{"combinator": "and", "rules": []any{}},
		map[string]any{"platform_id": ""},
	} {
		if rec := e.do(http.MethodPost, preview, "alice", body); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("empty filter %v: want 422, got %d %s", body, rec.Code, rec.Body.String())
		}
	}

	// Legacy `platform_id` and `source_group_id` are checked against the
	// caller's platform, not only the tree-shaped `in_platform` leaf.
	if rec := e.do(http.MethodPost, preview, "alice", map[string]any{"platform_id": teaching.String()}); rec.Code != http.StatusForbidden {
		t.Fatalf("legacy platform_id of another platform: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, preview, "alice", map[string]any{"source_group_id": privateTeachingGroup}); rec.Code != http.StatusForbidden {
		t.Fatalf("legacy source_group_id of a foreign private group: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// `in_group` may only name a group this platform can see: a foreign
	// platform's private group and an unreferenced private GLOBAL group are
	// both refused.
	for _, gid := range []string{privateTeachingGroup, unreferencedGlobal} {
		if rec := e.do(http.MethodPost, preview, "alice", mfTree("in_group", "is", gid)); rec.Code != http.StatusForbidden {
			t.Fatalf("in_group %s: want 403, got %d %s", gid, rec.Code, rec.Body.String())
		}
	}

	// A published GLOBAL group is a legitimate source.
	rec := e.do(http.MethodPost, preview, "alice", mfTree("in_group", "is", publicGlobal.String()))
	p := mfPreviewUsers(t, rec)
	if !mfContains(mfUsernames(p), "carol") {
		t.Fatalf("public global group should be usable, got %+v", mfUsernames(p))
	}
	// Preview is a directory read: a platform administrator must only ever get
	// the handle back, never the mailbox, staff id, login history or
	// provisioner. total still counts real rows, not the trimmed payload.
	rawPreview := mfRawItems(t, rec)
	mfAssertPlatformTrimmed(t, "platform preview", rawPreview)
	if p.Total == 0 || p.Total < len(rawPreview) {
		t.Fatalf("preview total %d inconsistent with %d trimmed items", p.Total, len(rawPreview))
	}

	// Ordinary name/staff-id rules keep working.
	p = mfPreviewUsers(t, e.do(http.MethodPost, preview, "alice", map[string]any{"q": "car"}))
	if p.Total == 0 || !mfContains(mfUsernames(p), "carol") {
		t.Fatalf("an ordinary q filter should still match people, got %+v", mfUsernames(p))
	}

	// The diff view is the same directory surface: both the added and removed
	// sides must be trimmed, while the *_total fields still count real rows.
	g := mfGroup(t, e, project, "diff-src", nil)
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	if rec := e.do(http.MethodPost, mfURL(project, g, "/members"), "alice", map[string]any{"user_id": bob.String()}); rec.Code != http.StatusOK {
		t.Fatalf("seed diff member: %d %s", rec.Code, rec.Body.String())
	}
	diffRec := e.do(http.MethodPost, mfURL(project, g, "/member-filter/diff"), "alice", map[string]any{"q": "car"})
	if diffRec.Code != http.StatusOK {
		t.Fatalf("diff: %d %s", diffRec.Code, diffRec.Body.String())
	}
	diff := decodeInto[struct {
		Added        []map[string]any `json:"added"`
		Removed      []map[string]any `json:"removed"`
		AddedTotal   int              `json:"added_total"`
		RemovedTotal int              `json:"removed_total"`
	}](t, diffRec)
	if len(diff.Added) == 0 {
		t.Fatalf("diff should list carol, got %s", diffRec.Body.String())
	}
	if len(diff.Removed) == 0 {
		t.Fatalf("diff should remove seeded member bob, got %s", diffRec.Body.String())
	}
	mfAssertPlatformTrimmed(t, "platform diff added", diff.Added)
	mfAssertPlatformTrimmed(t, "platform diff removed", diff.Removed)
	if diff.AddedTotal != len(diff.Added) || diff.RemovedTotal != len(diff.Removed) {
		t.Fatalf("diff totals must count real rows, not trimmed payload: added=%d/%d removed=%d/%d",
			diff.AddedTotal, len(diff.Added), diff.RemovedTotal, len(diff.Removed))
	}

	// An IAM administrator (no platform scope) keeps the full record.
	adminPreview := mfRawItems(t, e.do(http.MethodPost, "/api/v1/groups/member-filter/preview", "", map[string]any{"q": "car"}))
	mfAssertEmailsPresent(t, "IAM admin preview", adminPreview)
	adminDiff := decodeInto[struct {
		Added []map[string]any `json:"added"`
	}](t, e.do(http.MethodPost, "/api/v1/groups/"+g.String()+"/member-filter/diff", "", map[string]any{"q": "car"}))
	mfAssertEmailsPresent(t, "IAM admin diff", adminDiff.Added)

	// A rule is also validated when it is persisted on a group or passed to a
	// new group, so the filter cannot be smuggled in via the create/update path.
	leaky := mfGroup(t, e, project, "leaky", nil)
	if rec := e.do(http.MethodPatch, mfURL(project, leaky, ""), "alice", map[string]any{
		"member_filter": map[string]any{"platform_id": teaching.String()},
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("PATCH legacy cross-platform filter: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPatch, mfURL(project, leaky, ""), "alice", map[string]any{
		"member_filter": map[string]any{},
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH empty filter: want 422, got %d %s", rec.Code, rec.Body.String())
	}
	if got := mfGroupMembers(t, e, project, leaky); got != 0 {
		t.Fatalf("rejected filters must not materialise members, got %d", got)
	}
}
