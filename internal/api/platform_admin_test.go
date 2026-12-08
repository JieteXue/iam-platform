package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPlatformAdminScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	carol := uuid.MustParse("a3333333-3333-4333-8333-333333333333")

	// A platform needs at least one owner.
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "no-owner", "name": "No owner", "owner_user_ids": []string{},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("platform without owner: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "owner-test", "name": "Owner test", "owner_user_ids": []string{alice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	rec = e.do(http.MethodGet, "/api/v1/me/platforms", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("my platforms as alice: %d %s", rec.Code, rec.Body.String())
	}
	mine := decodeInto[struct {
		GlobalAdmin bool `json:"global_admin"`
		Items       []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if mine.GlobalAdmin || len(mine.Items) != 1 || mine.Items[0].ID != created.ID {
		t.Fatalf("unexpected alice platforms: %+v", mine)
	}

	rec = e.do(http.MethodGet, "/api/v1/me/platforms", "bob", nil)
	bobMine := decodeInto[struct {
		Items []any `json:"items"`
	}](t, rec)
	if len(bobMine.Items) != 0 {
		t.Fatalf("bob should not own platforms: %+v", bobMine)
	}

	base := "/api/v1/platform-admin/" + created.ID.String()

	// Owner can administer the platform.
	if rec := e.do(http.MethodGet, base+"/summary", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("summary as owner: %d %s", rec.Code, rec.Body.String())
	}
	// No header = global dev admin.
	if rec := e.do(http.MethodGet, base+"/summary", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("summary as global admin: %d %s", rec.Code, rec.Body.String())
	}
	// Non-owner is rejected.
	if rec := e.do(http.MethodGet, base+"/summary", "bob", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("summary as bob: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Owner can manage roles/permissions/resources inside the platform.
	rec = e.do(http.MethodPost, base+"/roles", "alice", map[string]any{"code": "teacher", "name": "Teacher"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create role as owner: %d %s", rec.Code, rec.Body.String())
	}
	role := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = e.do(http.MethodPost, base+"/permissions", "alice", map[string]any{"code": "course.read", "name": "Read course"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create permission as owner: %d %s", rec.Code, rec.Body.String())
	}
	perm := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = e.do(http.MethodPut, base+"/roles/"+role.ID.String()+"/permissions", "alice", map[string]any{
		"permission_ids": []string{perm.ID.String()},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("set role permissions as owner: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, base+"/roles/"+role.ID.String()+"/permissions", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("get role permissions: %d %s", rec.Code, rec.Body.String())
	}

	// Platform groups and members.
	rec = e.do(http.MethodPost, base+"/groups", "alice", map[string]any{"code": "team-a", "name": "Team A"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group as owner: %d %s", rec.Code, rec.Body.String())
	}
	group := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = e.do(http.MethodPost, base+"/groups/"+group.ID.String()+"/members", "alice", map[string]any{"user_id": bob.String()})
	if rec.Code != http.StatusOK {
		t.Fatalf("add member as owner: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodGet, base+"/groups/"+group.ID.String()+"/members", "alice", nil)
	members := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec)
	if rec.Code != http.StatusOK || members.Total != 1 {
		t.Fatalf("list members: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, base+"/groups/export", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("export groups: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, base+"/groups/"+group.ID.String()+"/members/export", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("export members: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodGet, base+"/groups", "alice", nil)
	groups := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec)
	if groups.Total != 1 {
		t.Fatalf("platform group list should be paginated and scoped, got %d %s", groups.Total, rec.Body.String())
	}

	// CSV import is forced into this platform, whatever the payload says.
	rec = e.do(http.MethodPost, base+"/groups/import", "alice", map[string]any{"groups": []any{
		map[string]any{"code": "imported-a", "name": "Imported A", "group_type": "GLOBAL"},
	}})
	if rec.Code != http.StatusOK {
		t.Fatalf("import groups as owner: %d %s", rec.Code, rec.Body.String())
	}
	imported := decodeInto[struct {
		Items []struct {
			GroupCode string `json:"group_code"`
		} `json:"items"`
	}](t, rec)
	if len(imported.Items) != 1 {
		t.Fatalf("unexpected import result: %+v", imported)
	}
	rec = e.do(http.MethodGet, base+"/groups?q=imported-a", "alice", nil)
	if total := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec).Total; total != 1 {
		t.Fatalf("imported group should be visible in platform groups: %d %s", total, rec.Body.String())
	}
	rec = e.do(http.MethodPost, base+"/groups/"+group.ID.String()+"/members/import", "alice", map[string]any{
		"entries": []any{map[string]any{"username": "carol"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("import members as owner: %d %s", rec.Code, rec.Body.String())
	}

	// Binding a platform group to a platform role.
	rec = e.do(http.MethodPost, base+"/bindings", "alice", map[string]any{
		"group_id": group.ID.String(), "role_id": role.ID.String(), "scope_type": "GLOBAL",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create binding as owner: %d %s", rec.Code, rec.Body.String())
	}

	// Owners are platform super admins: every action inside their platform is
	// allowed, while the same action on another platform is denied. (Global
	// admin routes are gated by the iam-admin realm role in OIDC mode; dev mode
	// trusts admin calls by design.)
	check := func(platform, action string) bool {
		rec := e.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
			"user_id": alice.String(), "platform": platform,
			"resource": map[string]any{"type": "", "id": ""}, "action": action,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("check %s/%s: %d %s", platform, action, rec.Code, rec.Body.String())
		}
		return decodeInto[struct {
			Allowed bool `json:"allowed"`
		}](t, rec).Allowed
	}
	if !check("owner-test", "role.manage") {
		t.Fatalf("platform owner should be allowed inside own platform")
	}
	if check("owner-other", "role.manage") {
		t.Fatalf("platform owner must not be allowed in another platform")
	}

	// Owner cannot touch another platform.
	rec = e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "owner-other", "name": "Owner other", "owner_user_ids": []string{carol.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create second platform: %d %s", rec.Code, rec.Body.String())
	}
	other := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+other.ID.String()+"/summary", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-platform access: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+other.ID.String()+"/groups", "alice",
		map[string]any{"code": "intrude", "name": "Intrude"}); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-platform group create: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// The last owner cannot be removed.
	rec = e.do(http.MethodDelete, base+"/owners/"+alice.String(), "alice", nil)
	if rec.Code == http.StatusNoContent || rec.Code == http.StatusOK {
		t.Fatalf("removing the last owner must fail, got %d", rec.Code)
	}

	// A platform super administrator cannot mint or drop a peer: the owner list
	// is read-only here, adding/removing owners belongs to the global admin API.
	if rec := e.do(http.MethodPost, base+"/owners", "alice", map[string]any{"user_id": bob.String()}); rec.Code < 400 {
		t.Fatalf("platform admin must not add owners, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodDelete, base+"/owners/"+alice.String(), "alice", nil); rec.Code < 400 {
		t.Fatalf("platform admin must not remove owners, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, base+"/owners", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("owner list stays readable: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformAdminRequiresAuthentication(t *testing.T) {
	e := newPlatformAdminEnv(t)
	id := uuid.New()
	rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+id.String()+"/summary", "ghost", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unmapped identity: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAuditLogFilterAndExport(t *testing.T) {
	e := newPlatformAdminEnv(t)
	rec := e.do(http.MethodPost, "/api/v1/groups", "", map[string]any{"code": "audit-a", "name": "Audit A", "group_type": "GLOBAL"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/audit-logs?q=audit-a", "", nil)
	page := decodeInto[struct {
		Total int `json:"total"`
		Items []struct {
			Action string `json:"action"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || page.Total == 0 || len(page.Items) == 0 {
		t.Fatalf("filtered audit logs: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/audit-logs?action=GROUP_CREATED&limit=1", "", nil)
	if rec.Code != http.StatusOK || decodeInto[struct {
		Total int `json:"total"`
	}](t, rec).Total == 0 {
		t.Fatalf("filter by action: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/audit-logs?from=not-a-time", "", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid from: want 400, got %d", rec.Code)
	}

	rec = e.do(http.MethodGet, "/api/v1/audit-logs/export?q=audit-a", "", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("audit export: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "GROUP_CREATED") {
		t.Fatalf("audit export should contain the event: %s", rec.Body.String())
	}
}
