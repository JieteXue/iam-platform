package api

// RBAC catalogue cascade coverage: a change to a role, a permission or a
// binding has to be visible to the very next authorization decision, a failed
// catalogue edit must leave the previous state untouched, and every write has
// to be audited and advance the public policy_version. The decision cache is
// enabled on purpose in the revocation tests: a stale ALLOW there is the bug
// operators actually hit.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/cache"
)

var (
	rbacTeaching = uuid.MustParse("22222222-2222-4222-8222-000000000001")
	rbacResearch = uuid.MustParse("22222222-2222-4222-8222-000000000002")

	rbacAlice = uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	rbacBob   = uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	rbacCarol = uuid.MustParse("a3333333-3333-4333-8333-333333333333")

	// seed roles: teaching admin (no is_super_admin), teaching teacher,
	// research researcher (used as the "wrong platform" role).
	rbacTeachingAdminRole      = uuid.MustParse("c1010101-0000-4000-8000-000000000003")
	rbacTeachingTeacherRole    = uuid.MustParse("c1010101-0000-4000-8000-000000000002")
	rbacResearchResearcherRole = uuid.MustParse("c2020202-0000-4000-8000-000000000001")

	rbacPermCourseView     = uuid.MustParse("d1010101-0000-4000-8000-000000000001")
	rbacPermCourseCreate   = uuid.MustParse("d1010101-0000-4000-8000-000000000002")
	rbacPermHomeworkGrade  = uuid.MustParse("d1010101-0000-4000-8000-000000000004")
	rbacPermUserManage     = uuid.MustParse("d1010101-0000-4000-8000-000000000005")
	rbacPermResearchView   = uuid.MustParse("d2020202-0000-4000-8000-000000000001")
	rbacPermResearchCreate = uuid.MustParse("d2020202-0000-4000-8000-000000000002")

	rbacDevelopersGroupBinding = uuid.MustParse("f1111111-1111-4111-8111-111111111111")
	rbacTeachingOpsGroup       = uuid.MustParse("b3333333-3333-4333-8333-333333333333")
	rbacCarolTeacherBinding    = uuid.MustParse("f2222222-2222-4222-8222-222222222221")
)

type rbacDecision struct {
	Allowed       bool   `json:"allowed"`
	Reason        string `json:"reason"`
	PolicyVersion int    `json:"policy_version"`
}

func rbacDo(t *testing.T, h http.Handler, method, path, actor string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func rbacCheck(t *testing.T, h http.Handler, user uuid.UUID, platform, action string) rbacDecision {
	t.Helper()
	rec := rbacDo(t, h, http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"user_id":  user.String(),
		"platform": platform,
		"resource": map[string]any{"type": "", "id": ""},
		"action":   action,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("check %s/%s: %d %s", platform, action, rec.Code, rec.Body.String())
	}
	return decodeInto[rbacDecision](t, rec)
}

type rbacCodeList struct {
	Items []struct {
		ID   uuid.UUID `json:"id"`
		Code string    `json:"code"`
	} `json:"items"`
}

func rbacRolePermissionCodes(t *testing.T, h http.Handler, roleID uuid.UUID) []string {
	t.Helper()
	rec := rbacDo(t, h, http.MethodGet, "/api/v1/roles/"+roleID.String()+"/permissions", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list role permissions: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeInto[rbacCodeList](t, rec)
	codes := make([]string, 0, len(out.Items))
	for _, it := range out.Items {
		codes = append(codes, it.Code)
	}
	return codes
}

func rbacEffectiveCodes(t *testing.T, h http.Handler, user uuid.UUID, platform string) []string {
	t.Helper()
	rec := rbacDo(t, h, http.MethodGet,
		"/api/v1/users/"+user.String()+"/effective-permissions?platform="+platform, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("effective permissions: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeInto[rbacCodeList](t, rec)
	codes := make([]string, 0, len(out.Items))
	for _, it := range out.Items {
		codes = append(codes, it.Code)
	}
	return codes
}

func rbacHas(codes []string, want string) bool {
	for _, c := range codes {
		if c == want {
			return true
		}
	}
	return false
}

func rbacAuditTotal(t *testing.T, h http.Handler, action string) int {
	t.Helper()
	rec := rbacDo(t, h, http.MethodGet, "/api/v1/audit-logs?action="+action+"&limit=5", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit %s: %d %s", action, rec.Code, rec.Body.String())
	}
	var out struct {
		Items []struct {
			Action    string         `json:"action"`
			SubjectID *uuid.UUID     `json:"subject_id"`
			Detail    map[string]any `json:"detail"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode audit: %v", err)
	}
	for _, it := range out.Items {
		if it.Action != action {
			t.Fatalf("action filter leaked %q for %q", it.Action, action)
		}
		if it.Detail == nil {
			t.Fatalf("audit %s has no detail", action)
		}
	}
	return out.Total
}

// TestRBACCascadeRolePermissionSet: PUT /roles/{id}/permissions replaces the
// set atomically. A cross-platform or unknown permission id must be rejected
// without clearing the previous grant, and a successful change must reach
// users who hold the role.
func TestRBACCascadeRolePermissionSet(t *testing.T) {
	e := newPlatformAdminEnv(t)
	path := "/api/v1/roles/" + rbacTeachingTeacherRole.String() + "/permissions"

	base := rbacRolePermissionCodes(t, e.handler, rbacTeachingTeacherRole)
	if len(base) != 3 || !rbacHas(base, "course.view") || !rbacHas(base, "course.create") ||
		!rbacHas(base, "homework.grade") {
		t.Fatalf("seed teacher role must hold course.view, course.create and homework.grade, got %v", base)
	}
	// carol holds the teacher role on teaching through a user binding.
	if d := rbacCheck(t, e.handler, rbacCarol, "teaching", "course.view"); !d.Allowed {
		t.Fatalf("carol should see courses through the teacher role: %+v", d)
	}

	// Narrowing the set must take effect for the holders immediately.
	rec := rbacDo(t, e.handler, http.MethodPut, path, "", map[string]any{
		"permission_ids": []string{rbacPermHomeworkGrade.String()},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("set role permissions: %d %s", rec.Code, rec.Body.String())
	}
	if codes := rbacRolePermissionCodes(t, e.handler, rbacTeachingTeacherRole); len(codes) != 1 ||
		!rbacHas(codes, "homework.grade") {
		t.Fatalf("role permissions after PUT: %v", codes)
	}
	if d := rbacCheck(t, e.handler, rbacCarol, "teaching", "course.view"); d.Allowed {
		t.Fatalf("a removed permission must deny immediately: %+v", d)
	}

	// Mixed platform: reject and keep the previous single permission.
	rec = rbacDo(t, e.handler, http.MethodPut, path, "", map[string]any{
		"permission_ids": []string{rbacPermCourseView.String(), rbacPermResearchView.String()},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "validation_failed") {
		t.Fatalf("cross-platform permission id: want 422, got %d %s", rec.Code, rec.Body.String())
	}
	if codes := rbacRolePermissionCodes(t, e.handler, rbacTeachingTeacherRole); len(codes) != 1 ||
		!rbacHas(codes, "homework.grade") {
		t.Fatalf("rejected PUT must not clear the old set: %v", codes)
	}

	// Unknown permission id: rejected by the FK, transaction rolled back.
	rec = rbacDo(t, e.handler, http.MethodPut, path, "", map[string]any{
		"permission_ids": []string{uuid.NewString()},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown permission id: want 422, got %d %s", rec.Code, rec.Body.String())
	}
	// FINDING[P3] store/roles.go:104: unknown permission ids skip the
	// platform-consistency probe (count(*) over existing rows is 0) and only
	// trip the FK inside the transaction; the 422 body then carries the raw
	// Postgres constraint text. Rollback keeps the old set, so the only damage
	// is leaking schema names to the caller. Suggest rejecting
	// count(*) <> len(ids) with a clean ErrValidation message.
	t.Logf("FINDING[P3]: unknown permission id body = %s", strings.TrimSpace(rec.Body.String()))
	if codes := rbacRolePermissionCodes(t, e.handler, rbacTeachingTeacherRole); len(codes) != 1 {
		t.Fatalf("unknown id must not clear the old set: %v", codes)
	}

	// An empty body list is a legitimate "revoke everything".
	rec = rbacDo(t, e.handler, http.MethodPut, path, "", map[string]any{"permission_ids": []string{}})
	if rec.Code != http.StatusOK {
		t.Fatalf("empty permission set: %d %s", rec.Code, rec.Body.String())
	}
	if codes := rbacRolePermissionCodes(t, e.handler, rbacTeachingTeacherRole); len(codes) != 0 {
		t.Fatalf("empty set should clear: %v", codes)
	}
	if d := rbacCheck(t, e.handler, rbacCarol, "teaching", "homework.grade"); d.Allowed {
		t.Fatalf("cleared role must deny immediately: %+v", d)
	}
	// Restore the seed grant for the other tests' sanity (each test seeds its
	// own database anyway).
	rbacDo(t, e.handler, http.MethodPut, path, "", map[string]any{
		"permission_ids": []string{rbacPermCourseView.String(), rbacPermCourseCreate.String(), rbacPermHomeworkGrade.String()},
	})
}

// TestRBACCascadeRoleDisableImmediate: disabling a role must deny its holders
// on the next check even with the decision cache warm, and enabling restores.
func TestRBACCascadeRoleDisableImmediate(t *testing.T) {
	e := newPlatformAdminEnv(t)
	cached := NewWithOptions(e.st, devAuth(t), Options{
		Registration: devPolicy(),
		Cache:        cache.NewMemory(),
		CacheTTL:     5 * time.Minute,
	})

	// alice reaches the teaching admin role through the global developers group.
	first := rbacCheck(t, cached, rbacAlice, "teaching", "user.manage")
	if !first.Allowed {
		t.Fatalf("baseline: alice should hold user.manage: %+v", first)
	}

	rec := rbacDo(t, cached, http.MethodPost, "/api/v1/roles/"+rbacTeachingAdminRole.String()+"/disable", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable role: %d %s", rec.Code, rec.Body.String())
	}
	denied := rbacCheck(t, cached, rbacAlice, "teaching", "user.manage")
	if denied.Allowed {
		t.Fatalf("disabled role must stop granting (stale cache?): %+v", denied)
	}
	if denied.PolicyVersion <= first.PolicyVersion {
		t.Fatalf("policy_version must advance on a role disable: %d -> %d", first.PolicyVersion, denied.PolicyVersion)
	}

	rec = rbacDo(t, cached, http.MethodPost, "/api/v1/roles/"+rbacTeachingAdminRole.String()+"/enable", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable role: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, cached, rbacAlice, "teaching", "user.manage"); !d.Allowed {
		t.Fatalf("re-enabled role must grant again: %+v", d)
	}

	if n := rbacAuditTotal(t, cached, "ROLE_STATUS_CHANGED"); n < 2 {
		t.Fatalf("role status changes must be audited, got %d", n)
	}
}

// TestRBACCascadePermissionDisableScoped: a disabled permission denies exactly
// its own action; the rest of the role keeps working, and the permission drops
// out of the effective-permission listing.
func TestRBACCascadePermissionDisableScoped(t *testing.T) {
	e := newPlatformAdminEnv(t)

	if d := rbacCheck(t, e.handler, rbacAlice, "teaching", "user.manage"); !d.Allowed {
		t.Fatalf("baseline user.manage: %+v", d)
	}
	if d := rbacCheck(t, e.handler, rbacAlice, "teaching", "course.create"); !d.Allowed {
		t.Fatalf("baseline course.create: %+v", d)
	}
	before := rbacEffectiveCodes(t, e.handler, rbacAlice, "teaching")
	if !rbacHas(before, "user.manage") || !rbacHas(before, "course.create") {
		t.Fatalf("baseline effective permissions: %v", before)
	}

	rec := rbacDo(t, e.handler, http.MethodPost, "/api/v1/permissions/"+rbacPermUserManage.String()+"/disable", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable permission: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, e.handler, rbacAlice, "teaching", "user.manage"); d.Allowed {
		t.Fatalf("disabled permission still allowed: %+v", d)
	}
	if d := rbacCheck(t, e.handler, rbacAlice, "teaching", "course.create"); !d.Allowed {
		t.Fatalf("a sibling permission must keep working: %+v", d)
	}
	mid := rbacEffectiveCodes(t, e.handler, rbacAlice, "teaching")
	if rbacHas(mid, "user.manage") {
		t.Fatalf("disabled permission must leave effective permissions: %v", mid)
	}
	if !rbacHas(mid, "course.create") {
		t.Fatalf("sibling permission dropped from effective permissions: %v", mid)
	}

	rec = rbacDo(t, e.handler, http.MethodPost, "/api/v1/permissions/"+rbacPermUserManage.String()+"/enable", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable permission: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, e.handler, rbacAlice, "teaching", "user.manage"); !d.Allowed {
		t.Fatalf("re-enabled permission must allow again: %+v", d)
	}

	// Attaching an already-disabled permission to a role is allowed but inert,
	// and enabling it afterwards revives the grant. That is the catalogue
	// semantics operators rely on when they stage a rollout.
	teacherPath := "/api/v1/roles/" + rbacTeachingTeacherRole.String() + "/permissions"
	if rec := rbacDo(t, e.handler, http.MethodPost, "/api/v1/permissions/"+rbacPermCourseCreate.String()+"/disable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable course.create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := rbacDo(t, e.handler, http.MethodPut, teacherPath, "", map[string]any{
		"permission_ids": []string{rbacPermCourseCreate.String()},
	}); rec.Code != http.StatusOK {
		t.Fatalf("attach a disabled permission: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, e.handler, rbacCarol, "teaching", "course.create"); d.Allowed {
		t.Fatalf("a disabled permission must stay inert even when bound: %+v", d)
	}
	if rec := rbacDo(t, e.handler, http.MethodPost, "/api/v1/permissions/"+rbacPermCourseCreate.String()+"/enable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable course.create: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, e.handler, rbacCarol, "teaching", "course.create"); !d.Allowed {
		t.Fatalf("enabling a staged permission must revive the grant: %+v", d)
	}
	rbacDo(t, e.handler, http.MethodPut, teacherPath, "", map[string]any{
		"permission_ids": []string{rbacPermCourseView.String(), rbacPermCourseCreate.String(), rbacPermHomeworkGrade.String()},
	})
}

// TestRBACCascadeBindingValidation: the API refuses to create a binding that
// points at another platform's role or at a disabled role.
func TestRBACCascadeBindingValidation(t *testing.T) {
	e := newPlatformAdminEnv(t)

	// Cross-platform role on a group binding.
	rec := rbacDo(t, e.handler, http.MethodPost, "/api/v1/group-role-bindings", "", map[string]any{
		"group_id":    rbacTeachingOpsGroup.String(),
		"platform_id": rbacTeaching.String(),
		"role_id":     rbacResearchResearcherRole.String(),
		"scope":       map[string]any{"type": "GLOBAL"},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "role does not belong") {
		t.Fatalf("cross-platform group binding: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Cross-platform role on a user binding.
	rec = rbacDo(t, e.handler, http.MethodPost, "/api/v1/user-role-bindings", "", map[string]any{
		"user_id":     rbacBob.String(),
		"platform_id": rbacTeaching.String(),
		"role_id":     rbacResearchResearcherRole.String(),
		"scope":       map[string]any{"type": "GLOBAL"},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "role does not belong") {
		t.Fatalf("cross-platform user binding: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Disabled role cannot be handed out.
	if rec := rbacDo(t, e.handler, http.MethodPost, "/api/v1/roles/"+rbacTeachingTeacherRole.String()+"/disable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable teacher role: %d %s", rec.Code, rec.Body.String())
	}
	rec = rbacDo(t, e.handler, http.MethodPost, "/api/v1/user-role-bindings", "", map[string]any{
		"user_id":     rbacBob.String(),
		"platform_id": rbacTeaching.String(),
		"role_id":     rbacTeachingTeacherRole.String(),
		"scope":       map[string]any{"type": "GLOBAL"},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "role is disabled") {
		t.Fatalf("disabled role binding: want 422, got %d %s", rec.Code, rec.Body.String())
	}
	rbacDo(t, e.handler, http.MethodPost, "/api/v1/roles/"+rbacTeachingTeacherRole.String()+"/enable", "", nil)

	// Nothing above may have left a binding behind for bob on teaching.
	rec = rbacDo(t, e.handler, http.MethodGet, "/api/v1/user-role-bindings?user_id="+rbacBob.String()+
		"&platform_id="+rbacTeaching.String(), "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list bob bindings: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode bindings: %v", err)
	}
	if out.Total != 0 {
		t.Fatalf("rejected bindings must not persist, found %d", out.Total)
	}
}

// TestRBACCascadeRevokeBindingImmediate: revoking a group or a user binding
// takes effect on the next check with the cache warm.
func TestRBACCascadeRevokeBindingImmediate(t *testing.T) {
	e := newPlatformAdminEnv(t)
	cached := NewWithOptions(e.st, devAuth(t), Options{
		Registration: devPolicy(),
		Cache:        cache.NewMemory(),
		CacheTTL:     5 * time.Minute,
	})

	// bob: developers group -> teaching admin.
	if d := rbacCheck(t, cached, rbacBob, "teaching", "user.manage"); !d.Allowed {
		t.Fatalf("baseline bob user.manage: %+v", d)
	}
	// carol: direct teacher binding -> homework.grade.
	if d := rbacCheck(t, cached, rbacCarol, "teaching", "homework.grade"); !d.Allowed {
		t.Fatalf("baseline carol homework.grade: %+v", d)
	}

	if rec := rbacDo(t, cached, http.MethodDelete, "/api/v1/group-role-bindings/"+rbacDevelopersGroupBinding.String(), "", nil); rec.Code != http.StatusOK {
		t.Fatalf("revoke group binding: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, cached, rbacBob, "teaching", "user.manage"); d.Allowed {
		t.Fatalf("revoked group binding still grants (stale cache?): %+v", d)
	}

	if rec := rbacDo(t, cached, http.MethodDelete, "/api/v1/user-role-bindings/"+rbacCarolTeacherBinding.String(), "", nil); rec.Code != http.StatusOK {
		t.Fatalf("revoke user binding: %d %s", rec.Code, rec.Body.String())
	}
	if d := rbacCheck(t, cached, rbacCarol, "teaching", "homework.grade"); d.Allowed {
		t.Fatalf("revoked user binding still grants: %+v", d)
	}

	// Re-revoking a binding that is already revoked is a 404, not a second audit.
	if rec := rbacDo(t, cached, http.MethodDelete, "/api/v1/user-role-bindings/"+rbacCarolTeacherBinding.String(), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("double revoke: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	if n := rbacAuditTotal(t, cached, "GROUP_ROLE_REVOKED"); n < 1 {
		t.Fatalf("group binding revoke must be audited")
	}
	if n := rbacAuditTotal(t, cached, "USER_ROLE_REVOKED"); n != 1 {
		t.Fatalf("user binding revoke must be audited exactly once, got %d", n)
	}
}

// TestRBACCascadeAuditAndPolicyVersion: every catalogue write lands in the
// audit log and advances policy_version, so a client that caches decisions on
// that fingerprint sees the change.
func TestRBACCascadeAuditAndPolicyVersion(t *testing.T) {
	e := newPlatformAdminEnv(t)

	pv := func() int { return rbacCheck(t, e.handler, rbacAlice, "teaching", "course.create").PolicyVersion }
	prev := pv()

	type step struct {
		name  string
		audit string
		do    func() *httptest.ResponseRecorder
	}
	var createdBinding uuid.UUID
	steps := []step{
		{"set role permissions", "ROLE_PERMISSIONS_SET", func() *httptest.ResponseRecorder {
			return rbacDo(t, e.handler, http.MethodPut, "/api/v1/roles/"+rbacTeachingTeacherRole.String()+"/permissions", "",
				map[string]any{"permission_ids": []string{rbacPermHomeworkGrade.String(), rbacPermCourseView.String()}})
		}},
		{"disable role", "ROLE_STATUS_CHANGED", func() *httptest.ResponseRecorder {
			return rbacDo(t, e.handler, http.MethodPost, "/api/v1/roles/"+rbacTeachingTeacherRole.String()+"/disable", "", nil)
		}},
		{"enable role", "ROLE_STATUS_CHANGED", func() *httptest.ResponseRecorder {
			return rbacDo(t, e.handler, http.MethodPost, "/api/v1/roles/"+rbacTeachingTeacherRole.String()+"/enable", "", nil)
		}},
		{"disable permission", "PERMISSION_STATUS_CHANGED", func() *httptest.ResponseRecorder {
			return rbacDo(t, e.handler, http.MethodPost, "/api/v1/permissions/"+rbacPermCourseCreate.String()+"/disable", "", nil)
		}},
		{"enable permission", "PERMISSION_STATUS_CHANGED", func() *httptest.ResponseRecorder {
			return rbacDo(t, e.handler, http.MethodPost, "/api/v1/permissions/"+rbacPermCourseCreate.String()+"/enable", "", nil)
		}},
		{"create user binding", "USER_ROLE_BOUND", func() *httptest.ResponseRecorder {
			rec := rbacDo(t, e.handler, http.MethodPost, "/api/v1/user-role-bindings", "", map[string]any{
				"user_id":     rbacBob.String(),
				"platform_id": rbacTeaching.String(),
				"role_id":     rbacTeachingTeacherRole.String(),
				"scope":       map[string]any{"type": "GLOBAL"},
			})
			if rec.Code == http.StatusCreated {
				var b struct {
					ID uuid.UUID `json:"id"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &b); err == nil {
					createdBinding = b.ID
				}
			}
			return rec
		}},
		{"revoke user binding", "USER_ROLE_REVOKED", func() *httptest.ResponseRecorder {
			if createdBinding == uuid.Nil {
				t.Fatalf("previous step did not return a binding id")
			}
			return rbacDo(t, e.handler, http.MethodDelete, "/api/v1/user-role-bindings/"+createdBinding.String(), "", nil)
		}},
	}

	for _, s := range steps {
		rec := s.do()
		if rec.Code < 200 || rec.Code >= 300 {
			t.Fatalf("%s: %d %s", s.name, rec.Code, rec.Body.String())
		}
		now := pv()
		if now <= prev {
			t.Fatalf("%s must advance policy_version: %d -> %d", s.name, prev, now)
		}
		prev = now
		if n := rbacAuditTotal(t, e.handler, s.audit); n < 1 {
			t.Fatalf("%s must leave a %s audit entry", s.name, s.audit)
		}
	}
}
