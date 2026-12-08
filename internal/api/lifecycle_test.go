package api

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// TestLifecycleStatus proves that disable/enable flips authorization decisions
// immediately, for groups, roles and platforms.
func TestLifecycleStatus(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	carol := uuid.MustParse("a3333333-3333-4333-8333-333333333333")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "lc-platform", "name": "Lifecycle", "owner_user_ids": []string{alice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	platform := decodeInto[struct {
		ID               uuid.UUID `json:"id"`
		SuperAdminRoleID uuid.UUID `json:"super_admin_role_id"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/platforms/"+platform.ID.String()+"/permissions", "", map[string]any{
		"code": "doc.read", "name": "读文档",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create permission: %d %s", rec.Code, rec.Body.String())
	}
	permission := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/platforms/"+platform.ID.String()+"/roles", "", map[string]any{
		"code": "reader", "name": "读者",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create role: %d %s", rec.Code, rec.Body.String())
	}
	role := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	if rec := env.do(http.MethodPut, "/api/v1/roles/"+role.ID.String()+"/permissions", "",
		map[string]any{"permission_ids": []string{permission.ID.String()}}); rec.Code != http.StatusOK {
		t.Fatalf("set role permissions: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodPost, "/api/v1/groups", "", map[string]any{
		"code": "lc-group", "name": "生命周期组", "group_type": "PLATFORM", "platform_id": platform.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group: %d %s", rec.Code, rec.Body.String())
	}
	group := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	if rec := env.do(http.MethodPost, "/api/v1/group-role-bindings", "", map[string]any{
		"group_id": group.ID, "platform_id": platform.ID, "role_id": role.ID,
		"scope": map[string]any{"type": "GLOBAL"},
	}); rec.Code != http.StatusCreated {
		t.Fatalf("bind group: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPost, "/api/v1/groups/"+group.ID.String()+"/members", "",
		map[string]any{"user_id": bob.String()}); rec.Code != http.StatusOK {
		t.Fatalf("add member: %d %s", rec.Code, rec.Body.String())
	}

	allowed := func() bool {
		t.Helper()
		rec := env.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id": bob.String(), "platform": "lc-platform",
			"resource": map[string]any{"type": "", "id": ""}, "action": "doc.read",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
		}
		return decodeInto[struct {
			Allowed bool   `json:"allowed"`
			Reason  string `json:"reason"`
		}](t, rec).Allowed
	}
	if !allowed() {
		t.Fatalf("bob should be allowed before any disable")
	}

	base := "/api/v1/platform-admin/" + platform.ID.String()

	// Group disable/enable (platform admin surface).
	if rec := env.do(http.MethodPost, base+"/groups/"+group.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable group: %d %s", rec.Code, rec.Body.String())
	}
	if allowed() {
		t.Fatalf("disabled group must not authorize")
	}
	if rec := env.do(http.MethodPost, base+"/groups/"+group.ID.String()+"/enable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable group: %d %s", rec.Code, rec.Body.String())
	}
	if !allowed() {
		t.Fatalf("re-enabled group should authorize again")
	}

	// Role disable/enable.
	if rec := env.do(http.MethodPost, base+"/roles/"+role.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable role: %d %s", rec.Code, rec.Body.String())
	}
	if allowed() {
		t.Fatalf("disabled role must not authorize")
	}
	if rec := env.do(http.MethodPost, base+"/roles/"+role.ID.String()+"/enable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable role: %d %s", rec.Code, rec.Body.String())
	}
	if !allowed() {
		t.Fatalf("re-enabled role should authorize again")
	}

	// Permission disable/enable: disabled permission denies non-super roles.
	if rec := env.do(http.MethodPost, base+"/permissions/"+permission.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable permission: %d %s", rec.Code, rec.Body.String())
	}
	if allowed() {
		t.Fatalf("disabled permission must not authorize")
	}
	if rec := env.do(http.MethodPost, base+"/permissions/"+permission.ID.String()+"/enable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable permission: %d %s", rec.Code, rec.Body.String())
	}
	if !allowed() {
		t.Fatalf("re-enabled permission should authorize again")
	}

	// Resource disable/enable: a disabled resource cannot be used as a scope.
	rec = env.do(http.MethodPost, base+"/resources", "alice", map[string]any{
		"resource_type": "project", "code": "lc-proj", "name": "生命周期项目",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create resource: %d %s", rec.Code, rec.Body.String())
	}
	resource := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	// Bind the same group at RESOURCE scope for the same role.
	rec = env.do(http.MethodPost, "/api/v1/group-role-bindings", "", map[string]any{
		"group_id": group.ID, "platform_id": platform.ID, "role_id": role.ID,
		"scope": map[string]any{"type": "RESOURCE", "id": resource.ID},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("bind resource scope: %d %s", rec.Code, rec.Body.String())
	}
	resourceAllowed := func() bool {
		t.Helper()
		rec := env.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id": bob.String(), "platform": "lc-platform",
			"resource": map[string]any{"type": "project", "id": resource.ID.String()}, "action": "doc.read",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("resource check: %d %s", rec.Code, rec.Body.String())
		}
		return decodeInto[struct {
			Allowed bool `json:"allowed"`
		}](t, rec).Allowed
	}
	if !resourceAllowed() {
		t.Fatalf("resource-scoped binding should authorize while active")
	}
	if rec := env.do(http.MethodPost, base+"/resources/"+resource.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable resource: %d %s", rec.Code, rec.Body.String())
	}
	if resourceAllowed() {
		t.Fatalf("disabled resource must deny checks scoped to it")
	}
	if rec := env.do(http.MethodPost, base+"/resources/"+resource.ID.String()+"/enable", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable resource: %d %s", rec.Code, rec.Body.String())
	}
	if !resourceAllowed() {
		t.Fatalf("re-enabled resource should authorize again")
	}

	// The super administrator role cannot be disabled.
	if rec := env.do(http.MethodPost, base+"/roles/"+platform.SuperAdminRoleID.String()+"/disable", "alice", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("super admin role disable: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Platform disable/enable is global-admin only.
	if rec := env.do(http.MethodPost, "/api/v1/platforms/"+platform.ID.String()+"/disable", "alice", nil); rec.Code == http.StatusOK {
		t.Fatalf("platform owner must not disable a platform")
	}
	if rec := env.do(http.MethodPost, "/api/v1/platforms/"+platform.ID.String()+"/disable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable platform: %d %s", rec.Code, rec.Body.String())
	}
	if allowed() {
		t.Fatalf("disabled platform must not authorize")
	}
	if rec := env.do(http.MethodPost, "/api/v1/platforms/"+platform.ID.String()+"/enable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable platform: %d %s", rec.Code, rec.Body.String())
	}
	if !allowed() {
		t.Fatalf("re-enabled platform should authorize again")
	}

	// Cross-platform: alice cannot disable a group of another platform.
	rec = env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "lc-other", "name": "Other", "owner_user_ids": []string{carol.String()},
	})
	other := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = env.do(http.MethodPost, "/api/v1/groups", "", map[string]any{
		"code": "lc-other-group", "name": "其他", "group_type": "PLATFORM", "platform_id": other.ID,
	})
	otherGroup := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	if rec := env.do(http.MethodPost, base+"/groups/"+otherGroup.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-platform group disable: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}
