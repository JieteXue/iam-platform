package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// This file pins the boundary between a GLOBAL group (the shared member source
// any platform may bind to its own roles) and a platform administrator.
//
// The questions it answers:
//   - does the platform group list leak GLOBAL groups?
//   - can a platform administrator read a GLOBAL roster (and the e-mail
//     addresses in it) without this platform having any relation to the group?
//   - can a platform administrator mutate a GLOBAL group?
//   - can a platform administrator bind a GLOBAL group (or a foreign role) from
//     the platform surface, and does the global administrator keep that power?

const (
	ggvGlobalGroupID  = "b1111111-1111-4111-8111-111111111111" // seed: developers (GLOBAL, alice+bob)
	ggvProjectGroupID = "b2222222-2222-4222-8222-222222222222" // seed: tech_department (project platform, private)
	ggvAliceID        = "a1111111-1111-4111-8111-111111111111"
	ggvBobID          = "a2222222-2222-4222-8222-222222222222"
	ggvCarolID        = "a3333333-3333-4333-8333-333333333333"
)

type ggvPage[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

type ggvGroupRow struct {
	ID         uuid.UUID  `json:"id"`
	Code       string     `json:"code"`
	GroupType  string     `json:"group_type"`
	PlatformID *uuid.UUID `json:"platform_id"`
}

type ggvMemberRow struct {
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
	Direct   bool      `json:"direct"`
	Status   string    `json:"status"`
}

type ggvBindingRow struct {
	ID         uuid.UUID `json:"id"`
	GroupID    uuid.UUID `json:"group_id"`
	PlatformID uuid.UUID `json:"platform_id"`
	RoleID     uuid.UUID `json:"role_id"`
}

func ggvCreatePlatform(t *testing.T, e *platformAdminEnv, code string, owner uuid.UUID) uuid.UUID {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": code, "owner_user_ids": []string{owner.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

func ggvCreateGroup(t *testing.T, e *platformAdminEnv, platformID uuid.UUID, actor, code string, public bool) uuid.UUID {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+platformID.String()+"/groups", actor, map[string]any{
		"code": code, "name": code, "is_public": public,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

func ggvCreateRole(t *testing.T, e *platformAdminEnv, platformID uuid.UUID, actor, code string) uuid.UUID {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+platformID.String()+"/roles", actor, map[string]any{
		"code": code, "name": code,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create role %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

// TestGlobalGroupVisibilityPlatformGroupList: the platform group list is the
// platform's own groups only; GLOBAL groups live behind the sources picker and
// the global administrator surface.
func TestGlobalGroupVisibilityPlatformGroupList(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(ggvAliceID)
	alpha := ggvCreatePlatform(t, e, "ggv-alpha", alice)
	own := ggvCreateGroup(t, e, alpha, "alice", "alpha-own", false)

	rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/groups?limit=200", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("platform groups: %d %s", rec.Code, rec.Body.String())
	}
	page := decodeInto[ggvPage[ggvGroupRow]](t, rec)
	seen := map[uuid.UUID]bool{}
	for _, g := range page.Items {
		seen[g.ID] = true
		if g.PlatformID == nil || *g.PlatformID != alpha {
			t.Errorf("platform group list leaked a non-platform group: %+v", g)
		}
		if g.ID == uuid.MustParse(ggvGlobalGroupID) {
			t.Errorf("platform group list contains the GLOBAL group %s", ggvGlobalGroupID)
		}
	}
	if !seen[own] {
		t.Errorf("platform group list is missing the platform's own group %s", own)
	}

	// Contrast: the global administrator still sees GLOBAL groups.
	rec = e.do(http.MethodGet, "/api/v1/groups?group_type=GLOBAL&limit=200", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin groups: %d %s", rec.Code, rec.Body.String())
	}
	adminPage := decodeInto[ggvPage[ggvGroupRow]](t, rec)
	found := false
	for _, g := range adminPage.Items {
		if g.ID == uuid.MustParse(ggvGlobalGroupID) {
			found = true
		}
	}
	if !found {
		t.Fatalf("global administrator cannot see the GLOBAL group")
	}

	// A plain user has no platform surface at all.
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/groups", "bob", nil); rec.Code != http.StatusForbidden {
		t.Errorf("plain user platform groups: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestGlobalGroupVisibilitySourceRoster pins the narrowed inclusion-source
// surface. A GLOBAL group is not automatically a source for every platform:
// the platform surface lists only public groups and groups this platform
// already references (inclusion or active role binding), the roster of an
// unreferenced private GLOBAL group answers 404 exactly like an unknown id,
// and the payload is trimmed to an identity handle (no mailbox, staff id or
// login history).
func TestGlobalGroupVisibilitySourceRoster(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(ggvAliceID)
	carol := uuid.MustParse(ggvCarolID)

	alpha := ggvCreatePlatform(t, e, "ggv-alpha", alice)
	bravo := ggvCreatePlatform(t, e, "ggv-bravo", carol)
	publicBravo := ggvCreateGroup(t, e, bravo, "carol", "bravo-public", true)
	privateBravo := ggvCreateGroup(t, e, bravo, "carol", "bravo-private", false)

	for _, gid := range []uuid.UUID{publicBravo, privateBravo} {
		rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+bravo.String()+"/groups/"+gid.String()+"/members", "carol",
			map[string]any{"user_id": ggvAliceID})
		if rec.Code != http.StatusOK {
			t.Fatalf("add alice to bravo group: %d %s", rec.Code, rec.Body.String())
		}
	}

	rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources?limit=200", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("group sources: %d %s", rec.Code, rec.Body.String())
	}
	sources := decodeInto[ggvPage[ggvGroupRow]](t, rec)
	byID := map[uuid.UUID]ggvGroupRow{}
	for _, g := range sources.Items {
		byID[g.ID] = g
	}
	if _, ok := byID[uuid.MustParse(ggvGlobalGroupID)]; ok {
		t.Errorf("an unreferenced private GLOBAL group leaked into alpha's source picker")
	}
	if _, ok := byID[publicBravo]; !ok {
		t.Errorf("public group of another platform missing from sources")
	}
	if _, ok := byID[privateBravo]; ok {
		t.Errorf("private group of another platform leaked into sources")
	}

	// Alpha never references the seeded GLOBAL group: its roster is not
	// readable, and the refusal is indistinguishable from an unknown group.
	rec = e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources/"+ggvGlobalGroupID+"/members?limit=200", "alice", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unreferenced GLOBAL roster: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// A public group of another platform is an explicit opt-in and stays
	// readable, but only as an identity handle.
	rec = e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources/"+publicBravo.String()+"/members?limit=200", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public cross-platform roster: %d %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, `"email"`) || strings.Contains(body, `"employee_id"`) || strings.Contains(body, `"last_login_at"`) {
		t.Errorf("public cross-platform roster leaks contact fields: %s", body)
	}
	cross := decodeInto[ggvPage[gssMemberRow]](t, rec)
	if len(cross.Items) != 1 || cross.Items[0].Username != "alice" {
		t.Errorf("public cross-platform roster: %+v", cross.Items)
	}
	if len(cross.Items) == 1 {
		if cross.Items[0].Email != "" {
			t.Errorf("public cross-platform roster returned e-mail %q", cross.Items[0].Email)
		}
		if cross.Items[0].ID == uuid.Nil || cross.Items[0].DisplayName == "" || cross.Items[0].Status == "" {
			t.Errorf("public cross-platform roster missing identity handle fields: %+v", cross.Items[0])
		}
	}

	// A private group of another platform is not a source.
	rec = e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources/"+privateBravo.String()+"/members", "alice", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("private cross-platform roster: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// Plain users have no access to the picker.
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources", "bob", nil); rec.Code != http.StatusForbidden {
		t.Errorf("plain user group sources: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestGlobalGroupVisibilityGlobalGroupWriteDenied: every mutation of a GLOBAL
// group through the platform surface is refused; the global administrator keeps
// full control.
func TestGlobalGroupVisibilityGlobalGroupWriteDenied(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(ggvAliceID)
	alpha := ggvCreatePlatform(t, e, "ggv-alpha", alice)
	gid := uuid.MustParse(ggvGlobalGroupID)
	base := "/api/v1/platform-admin/" + alpha.String() + "/groups/" + gid.String()

	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"patch", http.MethodPatch, base, map[string]any{"description": "hijacked"}},
		{"delete group", http.MethodDelete, base, nil},
		{"disable", http.MethodPost, base + "/disable", nil},
		{"duplicate", http.MethodPost, base + "/duplicate", map[string]any{"code": "copy", "name": "copy"}},
		{"move", http.MethodPost, base + "/move", map[string]any{"parent_group_id": nil}},
		{"add member", http.MethodPost, base + "/members", map[string]any{"user_id": ggvBobID}},
		{"remove member", http.MethodDelete, base + "/members/" + ggvBobID, nil},
		{"list members", http.MethodGet, base + "/members", nil},
		{"export members", http.MethodGet, base + "/members/export", nil},
		{"import members", http.MethodPost, base + "/members/import", map[string]any{"user_ids": []string{ggvBobID}}},
	}
	for _, c := range cases {
		if rec := e.do(c.method, c.path, "alice", c.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s on a GLOBAL group: want 403, got %d %s", c.name, rec.Code, rec.Body.String())
		}
	}

	// The group is untouched.
	rec := e.do(http.MethodGet, "/api/v1/groups/"+gid.String()+"/members?limit=200", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin global members: %d %s", rec.Code, rec.Body.String())
	}
	after := decodeInto[ggvPage[ggvMemberRow]](t, rec)
	if after.Total != 2 {
		t.Errorf("global roster changed after denied platform writes: total=%d %+v", after.Total, after.Items)
	}

	// The global administrator can still edit the same group.
	if rec := e.do(http.MethodPatch, "/api/v1/groups/"+gid.String(), "", map[string]any{"description": "global source roster"}); rec.Code != http.StatusOK {
		t.Errorf("admin patch global group: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/groups/"+gid.String()+"/members", "", map[string]any{"user_id": ggvCarolID}); rec.Code != http.StatusOK {
		t.Errorf("admin add global member: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodDelete, "/api/v1/groups/"+gid.String()+"/members/"+ggvCarolID, "", nil); rec.Code != http.StatusNoContent {
		t.Errorf("admin remove global member: %d %s", rec.Code, rec.Body.String())
	}
}

// TestGlobalGroupVisibilityBindingScope: the platform surface cannot bind a
// GLOBAL group (or a foreign role); only the global administrator can wire a
// GLOBAL group into a platform role.
func TestGlobalGroupVisibilityBindingScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(ggvAliceID)
	carol := uuid.MustParse(ggvCarolID)

	alpha := ggvCreatePlatform(t, e, "ggv-alpha", alice)
	bravo := ggvCreatePlatform(t, e, "ggv-bravo", carol)
	alphaGroup := ggvCreateGroup(t, e, alpha, "alice", "alpha-own", false)
	alphaRole := ggvCreateRole(t, e, alpha, "alice", "alpha_role")
	bravoRole := ggvCreateRole(t, e, bravo, "carol", "bravo_role")
	base := "/api/v1/platform-admin/" + alpha.String() + "/bindings"

	// GLOBAL group through the platform surface.
	rec := e.do(http.MethodPost, base, "alice", map[string]any{
		"group_id": ggvGlobalGroupID, "role_id": alphaRole.String(), "scope_type": "GLOBAL",
	})
	if rec.Code != http.StatusForbidden {
		t.Errorf("bind GLOBAL group from platform surface: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Foreign role through the platform surface.
	rec = e.do(http.MethodPost, base, "alice", map[string]any{
		"group_id": alphaGroup.String(), "role_id": bravoRole.String(), "scope_type": "GLOBAL",
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bind foreign role: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Sanity: the platform's own group and role bind fine.
	rec = e.do(http.MethodPost, base, "alice", map[string]any{
		"group_id": alphaGroup.String(), "role_id": alphaRole.String(), "scope_type": "GLOBAL",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("bind own group: %d %s", rec.Code, rec.Body.String())
	}

	// Foreign role via the batch user-binding surface is refused too.
	rec = e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/user-bindings", "alice", map[string]any{
		"user_ids": []string{ggvBobID}, "role_id": bravoRole.String(), "scope_type": "GLOBAL",
	})
	if rec.Code != http.StatusForbidden {
		t.Errorf("grant foreign role: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Only the global administrator may wire the GLOBAL group into alpha's role.
	rec = e.do(http.MethodPost, "/api/v1/group-role-bindings", "", map[string]any{
		"group_id": ggvGlobalGroupID, "platform_id": alpha.String(), "role_id": alphaRole.String(),
		"scope": map[string]any{"type": "GLOBAL"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin bind GLOBAL group: %d %s", rec.Code, rec.Body.String())
	}

	// The platform view lists exactly the bindings of this platform.
	rec = e.do(http.MethodGet, base, "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list platform bindings: %d %s", rec.Code, rec.Body.String())
	}
	items := decodeInto[ggvPage[ggvBindingRow]](t, rec)
	if len(items.Items) != 2 {
		t.Errorf("platform bindings: want 2 (own + GLOBAL source), got %d %+v", len(items.Items), items.Items)
	}
	for _, b := range items.Items {
		if b.PlatformID != alpha {
			t.Errorf("platform bindings leaked another platform's binding: %+v", b)
		}
	}

	if rec := e.do(http.MethodGet, base, "bob", nil); rec.Code != http.StatusForbidden {
		t.Errorf("plain user platform bindings: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}
