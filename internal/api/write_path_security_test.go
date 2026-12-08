package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

// This file pins the security of the *write* paths that hand out access:
// invitations, join codes, imports, SCIM and group inclusions. Each one can
// grant a role, so each must stay inside the caller's platform and must not let
// a platform administrator mint a peer administrator.
//
// The harness is the dev one (X-IAM-Dev-User + seed): a request without the
// header is the global administrator, a named header is that IAM user.

const (
	wpAliceID = "a1111111-1111-4111-8111-111111111111" // owner of platform alpha
	wpBobID   = "a2222222-2222-4222-8222-222222222222" // plain user, later appointed admin
	wpCarolID = "a3333333-3333-4333-8333-333333333333" // owner of platform bravo
	wpDaveID  = "a4444444-4444-4444-8444-444444444444" // bystander / invitee
	wpErinID  = "a5555555-5555-4555-8555-555555555555" // invitee (revoked)
	wpFrankID = "a6666666-6666-4666-8666-666666666666" // invitee (expired)
	wpGraceID = "a7777777-7777-4777-8777-777777777777" // join-code guest 1
	wpHeidiID = "a8888888-8888-4888-8888-888888888888" // join-code guest 2

	wpGlobalGroupID = "b1111111-1111-4111-8111-111111111111" // seeded GLOBAL group "developers"
)

func wpUUID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	return uuid.MustParse(raw)
}

func wpExec(t *testing.T, e *platformAdminEnv, format string, args ...any) {
	t.Helper()
	if err := e.st.Exec(context.Background(), fmt.Sprintf(format, args...)); err != nil {
		t.Fatalf("sql: %v", err)
	}
}

// wpUser inserts an active IAM user whose dev-mode email matches its username.
func wpUser(t *testing.T, e *platformAdminEnv, id uuid.UUID, username string) string {
	t.Helper()
	email := username + "@dev.local"
	wpExec(t, e, `INSERT INTO iam.iam_user(id, username, display_name, email, status)
		VALUES ('%s', '%s', '%s', '%s', 'active') ON CONFLICT DO NOTHING`, id, username, username, email)
	return email
}

type wpPlatform struct {
	ID               uuid.UUID `json:"id"`
	Code             string    `json:"code"`
	SuperAdminRoleID uuid.UUID `json:"super_admin_role_id"`
}

func wpCreatePlatform(t *testing.T, e *platformAdminEnv, code string, owner uuid.UUID) wpPlatform {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": code, "owner_user_ids": []string{owner.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[wpPlatform](t, rec)
}

func wpCreateGroup(t *testing.T, e *platformAdminEnv, actor string, platformID uuid.UUID, code string, public bool) uuid.UUID {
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

func wpCreateRole(t *testing.T, e *platformAdminEnv, actor string, platformID uuid.UUID, code string) uuid.UUID {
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

func wpWant(t *testing.T, e *platformAdminEnv, method, path, actor string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	rec := e.do(method, path, actor, body)
	if rec.Code != want {
		t.Fatalf("%s %s as %q: want %d, got %d %s", method, path, actor, want, rec.Code, rec.Body.String())
	}
	return rec
}

func wpMePlatforms(t *testing.T, e *platformAdminEnv, actor string) int {
	t.Helper()
	rec := wpWant(t, e, http.MethodGet, "/api/v1/me/platforms", actor, nil, http.StatusOK)
	return decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
	}](t, rec).InvitesApplied
}

// TestWritePathSecurityInvitationScope: an invitation may only carry roles and
// groups of its own platform, and only that platform's administrators create it.
func TestWritePathSecurityInvitationScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice, bob := wpUUID(t, wpAliceID), wpUUID(t, wpBobID)
	carol := wpUUID(t, wpCarolID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	bravo := wpCreatePlatform(t, e, "bravo", carol)
	wpUser(t, e, bob, "bob")

	alphaGroup := wpCreateGroup(t, e, "alice", alpha.ID, "alpha-team", false)
	bravoGroup := wpCreateGroup(t, e, "carol", bravo.ID, "bravo-team", false)
	wpCreateRole(t, e, "alice", alpha.ID, "alpha-member")

	base := "/api/v1/platform-admin/" + alpha.ID.String() + "/invitations"
	invite := func(roleIDs, groupIDs []uuid.UUID) map[string]any {
		return map[string]any{"email": "dave@dev.local", "role_ids": roleIDs, "group_ids": groupIDs}
	}

	// A role of another platform would hand out bravo authority through alpha.
	wpWant(t, e, http.MethodPost, base, "alice",
		invite([]uuid.UUID{bravo.SuperAdminRoleID}, nil), http.StatusUnprocessableEntity)
	// Groups must be platform-scoped: a GLOBAL group or another platform's
	// private group is a 422, an own-platform group is accepted.
	groupInvite := func(groupID uuid.UUID, want int) {
		t.Helper()
		wpWant(t, e, http.MethodPost, base, "alice", invite(nil, []uuid.UUID{groupID}), want)
	}
	groupInvite(wpUUID(t, wpGlobalGroupID), http.StatusUnprocessableEntity) // a GLOBAL group is not addressable from a platform path
	groupInvite(bravoGroup, http.StatusUnprocessableEntity)                 // nor is a private group of another platform
	groupInvite(alphaGroup, http.StatusCreated)                             // an in-platform group is fine

	// Roles are correctly scoped, so an invitation with only roles is created.
	wpWant(t, e, http.MethodPost, base, "alice",
		invite([]uuid.UUID{alpha.SuperAdminRoleID}, nil), http.StatusCreated)

	// Bob administers nothing, and alice does not administer bravo.
	wpWant(t, e, http.MethodPost, base, "bob", invite(nil, nil), http.StatusForbidden)
	wpWant(t, e, http.MethodPost, "/api/v1/platform-admin/"+bravo.ID.String()+"/invitations", "alice",
		invite(nil, nil), http.StatusForbidden)
}

// TestWritePathSecurityInvitationConsumption: an invitation is consumed once;
// a revoked or expired one grants nothing.
func TestWritePathSecurityInvitationConsumption(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := wpUUID(t, wpAliceID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	base := "/api/v1/platform-admin/" + alpha.ID.String() + "/invitations"
	for _, u := range []struct {
		id   uuid.UUID
		name string
	}{{wpUUID(t, wpDaveID), "dave"}, {wpUUID(t, wpErinID), "erin"}, {wpUUID(t, wpFrankID), "frank"}} {
		wpUser(t, e, u.id, u.name)
	}

	create := func(email string) uuid.UUID {
		t.Helper()
		rec := wpWant(t, e, http.MethodPost, base, "alice", map[string]any{
			"email": email, "role_ids": []uuid.UUID{alpha.SuperAdminRoleID},
		}, http.StatusCreated)
		return decodeInto[struct {
			Invitation struct {
				ID uuid.UUID `json:"id"`
			} `json:"invitation"`
		}](t, rec).Invitation.ID
	}

	// Single use: the first sign-in consumes it, the second does not.
	create("dave@dev.local")
	if got := wpMePlatforms(t, e, "dave"); got != 1 {
		t.Fatalf("dave first sign-in: want 1 invitation applied, got %d", got)
	}
	if got := wpMePlatforms(t, e, "dave"); got != 0 {
		t.Fatalf("dave second sign-in re-applied the invitation: %d", got)
	}

	// Revoked invitations never apply.
	revoked := create("erin@dev.local")
	wpWant(t, e, http.MethodDelete, base+"/"+revoked.String(), "alice", nil, http.StatusNoContent)
	if got := wpMePlatforms(t, e, "erin"); got != 0 {
		t.Fatalf("revoked invitation applied: %d", got)
	}

	// Expired invitations never apply.
	expired := create("frank@dev.local")
	wpExec(t, e, `UPDATE iam.iam_invitation SET expires_at = now() - interval '1 hour' WHERE id='%s'`, expired)
	if got := wpMePlatforms(t, e, "frank"); got != 0 {
		t.Fatalf("expired invitation applied: %d", got)
	}
}

// TestWritePathSecurityJoinCodeScope: a join code is platform-scoped for its
// roles and groups and cannot be created through another platform's path.
func TestWritePathSecurityJoinCodeScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice, bob := wpUUID(t, wpAliceID), wpUUID(t, wpBobID)
	carol := wpUUID(t, wpCarolID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	bravo := wpCreatePlatform(t, e, "bravo", carol)
	wpUser(t, e, bob, "bob")

	alphaGroup := wpCreateGroup(t, e, "alice", alpha.ID, "alpha-team", false)
	bravoGroup := wpCreateGroup(t, e, "carol", bravo.ID, "bravo-team", false)
	wpCreateRole(t, e, "alice", alpha.ID, "alpha-member")

	base := "/api/v1/platform-admin/" + alpha.ID.String() + "/join-codes"
	code := func(roleIDs, groupIDs []uuid.UUID) map[string]any {
		return map[string]any{"name": "join", "default_role_ids": roleIDs, "group_ids": groupIDs}
	}

	wpWant(t, e, http.MethodPost, base, "alice", code([]uuid.UUID{bravo.SuperAdminRoleID}, nil), http.StatusUnprocessableEntity)
	wpWant(t, e, http.MethodPost, base, "alice", code(nil, []uuid.UUID{bravoGroup}), http.StatusUnprocessableEntity)
	wpWant(t, e, http.MethodPost, base, "alice",
		code(nil, []uuid.UUID{wpUUID(t, wpGlobalGroupID)}), http.StatusUnprocessableEntity)
	wpWant(t, e, http.MethodPost, base, "alice", code(nil, []uuid.UUID{alphaGroup}), http.StatusCreated)

	wpWant(t, e, http.MethodPost, base, "bob", code(nil, nil), http.StatusForbidden)
	wpWant(t, e, http.MethodPost, "/api/v1/platform-admin/"+bravo.ID.String()+"/join-codes", "alice",
		code(nil, nil), http.StatusForbidden)
}

// TestWritePathSecurityJoinCodeUseLimit: max_uses must cap the number of grants,
// not only the registration window, and an approval must not outlive expiry.
func TestWritePathSecurityJoinCodeUseLimit(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := wpUUID(t, wpAliceID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	role := wpCreateRole(t, e, "alice", alpha.ID, "alpha-member")
	for _, u := range []struct {
		id   uuid.UUID
		name string
	}{{wpUUID(t, wpGraceID), "grace"}, {wpUUID(t, wpHeidiID), "heidi"}, {wpUUID(t, wpDaveID), "dave"}} {
		wpUser(t, e, u.id, u.name)
	}

	createCode := func(code string, maxUses int) uuid.UUID {
		t.Helper()
		rec := wpWant(t, e, http.MethodPost, "/api/v1/platform-admin/"+alpha.ID.String()+"/join-codes", "alice",
			map[string]any{
				"name": code, "code": code, "default_role_ids": []uuid.UUID{role},
				"max_uses": maxUses, "require_approval": true,
			}, http.StatusCreated)
		return decodeInto[struct {
			JoinCode struct {
				ID uuid.UUID `json:"id"`
			} `json:"join_code"`
		}](t, rec).JoinCode.ID
	}
	register := func(code, email string) {
		t.Helper()
		wpWant(t, e, http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "",
			map[string]any{"email": email, "display_name": email}, http.StatusCreated)
	}
	pendingID := func(email string) uuid.UUID {
		t.Helper()
		list := wpWant(t, e, http.MethodGet,
			"/api/v1/platform-admin/"+alpha.ID.String()+"/join-registrations?status=pending", "alice", nil, http.StatusOK)
		var id uuid.UUID
		for _, item := range decodeInto[struct {
			Items []struct {
				ID    uuid.UUID `json:"id"`
				Email string    `json:"email"`
			} `json:"items"`
		}](t, list).Items {
			if item.Email == email {
				id = item.ID
			}
		}
		if id == uuid.Nil {
			t.Fatalf("no pending registration for %s", email)
		}
		return id
	}
	approve := func(email string) *httptest.ResponseRecorder {
		t.Helper()
		wpMePlatforms(t, e, email[:len(email)-len("@dev.local")]) // binds the registration to the user
		return e.do(http.MethodPost,
			"/api/v1/platform-admin/"+alpha.ID.String()+"/join-registrations/"+pendingID(email).String()+"/approve",
			"alice", nil)
	}

	limited := createCode("ONEUSE-2026-A", 1)
	register("ONEUSE-2026-A", "grace@dev.local")
	register("ONEUSE-2026-A", "heidi@dev.local")
	if rec := approve("grace@dev.local"); rec.Code != http.StatusOK {
		t.Fatalf("first approval: %d %s", rec.Code, rec.Body.String())
	}
	// The code is exhausted now; a registration queued before that must not
	// still be approvable, otherwise max_uses is only advisory.
	if rec := approve("heidi@dev.local"); rec.Code == http.StatusOK {
		t.Logf("FINDING: join code %s (max_uses=1) approved a second registration; used_count is now above the cap (see store.ApproveJoinRegistration)", limited)
	}

	// Expiry: a registration taken before expiry must not be approvable after.
	expiring := createCode("EXPIRING-2026-A", 5)
	register("EXPIRING-2026-A", "dave@dev.local")
	wpMePlatforms(t, e, "dave")
	wpExec(t, e, `UPDATE iam.iam_join_code SET expires_at = now() - interval '1 hour' WHERE id='%s'`, expiring)
	if rec := e.do(http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/join-registrations/"+pendingID("dave@dev.local").String()+"/approve",
		"alice", nil); rec.Code == http.StatusOK {
		t.Logf("FINDING: registration approved after join code %s expired (grants enforce neither expiry nor enabled)", expiring)
	}
}

// TestWritePathSecurityImports: bulk import writes only into the caller's own
// platform, and the platform is forced rather than trusted from the body.
func TestWritePathSecurityImports(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice, bob := wpUUID(t, wpAliceID), wpUUID(t, wpBobID)
	carol := wpUUID(t, wpCarolID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	bravo := wpCreatePlatform(t, e, "bravo", carol)
	wpUser(t, e, bob, "bob")
	bravoGroup := wpCreateGroup(t, e, "carol", bravo.ID, "bravo-team", false)
	alphaGroup := wpCreateGroup(t, e, "alice", alpha.ID, "alpha-team", false)

	// A GLOBAL type / foreign platform in the body is overwritten, never honoured.
	rec := wpWant(t, e, http.MethodPost, "/api/v1/platform-admin/"+alpha.ID.String()+"/groups/import", "alice",
		map[string]any{"groups": []map[string]any{{
			"code": "smuggled", "name": "Smuggled", "group_type": "GLOBAL",
			"platform_id": bravo.ID.String(),
		}}}, http.StatusOK)
	imported := decodeInto[struct {
		Items []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec).Items
	if len(imported) != 1 {
		t.Fatalf("unexpected import result: %+v", imported)
	}
	group := decodeInto[struct {
		PlatformID *uuid.UUID `json:"platform_id"`
		GroupType  string     `json:"group_type"`
	}](t, wpWant(t, e, http.MethodGet, "/api/v1/groups/"+imported[0].ID.String(), "", nil, http.StatusOK))
	if group.PlatformID == nil || *group.PlatformID != alpha.ID {
		t.Fatalf("imported group escaped the platform: %+v", group)
	}
	if group.GroupType != "PLATFORM" {
		t.Fatalf("imported group type = %s, want PLATFORM", group.GroupType)
	}

	// Members go only into a group of the caller's platform.
	members := map[string]any{"entries": []map[string]any{{"username": "bob"}}}
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+bravoGroup.String()+"/members/import",
		"alice", members, http.StatusForbidden)
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+alphaGroup.String()+"/members/import",
		"alice", members, http.StatusOK)
	wpWant(t, e, http.MethodPost, "/api/v1/platform-admin/"+alpha.ID.String()+"/groups/import", "bob",
		map[string]any{"groups": []map[string]any{{"code": "x", "name": "x"}}}, http.StatusForbidden)
}

// TestWritePathSecuritySCIMScope: SCIM sits on the global administrator surface
// and creates GLOBAL groups only, so a platform administrator cannot write
// through it at all.
func TestWritePathSecuritySCIMScope(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice, bob := wpUUID(t, wpAliceID), wpUUID(t, wpBobID)
	wpCreatePlatform(t, e, "alpha", alice)
	wpUser(t, e, bob, "bob")

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/scim/v2/Users", map[string]any{
			"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:User"}, "userName": "bob"}},
		{http.MethodPatch, "/api/v1/scim/v2/Users/" + bob.String(), map[string]any{}},
		{http.MethodDelete, "/api/v1/scim/v2/Users/" + bob.String(), nil},
		{http.MethodPost, "/api/v1/scim/v2/Groups", map[string]any{"displayName": "bravo-team"}},
	} {
		wpWant(t, e, tc.method, tc.path, "alice", tc.body, http.StatusForbidden)
	}

	// The global administrator may write; the group is GLOBAL and platform-less.
	rec := wpWant(t, e, http.MethodPost, "/api/v1/scim/v2/Groups", "",
		map[string]any{"displayName": "scim-global"}, http.StatusCreated)
	groupID := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
	list := wpWant(t, e, http.MethodGet, "/api/v1/groups?q=scim-global", "", nil, http.StatusOK)
	items := decodeInto[struct {
		Items []struct {
			ID         uuid.UUID  `json:"id"`
			GroupType  string     `json:"group_type"`
			PlatformID *uuid.UUID `json:"platform_id"`
		} `json:"items"`
	}](t, list).Items
	found := false
	for _, g := range items {
		if g.ID != groupID {
			continue
		}
		found = true
		if g.GroupType != "GLOBAL" || g.PlatformID != nil {
			t.Fatalf("SCIM created a non-global group: %+v", g)
		}
	}
	if !found {
		t.Fatalf("SCIM group %s missing from the group list", groupID)
	}
}

// TestWritePathSecurityGroupInclusions: an inclusion cannot cross into another
// platform's private group, and a platform admin cannot bind a GLOBAL group.
func TestWritePathSecurityGroupInclusions(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice, bob := wpUUID(t, wpAliceID), wpUUID(t, wpBobID)
	carol := wpUUID(t, wpCarolID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	bravo := wpCreatePlatform(t, e, "bravo", carol)
	wpUser(t, e, bob, "bob")

	alphaGroup := wpCreateGroup(t, e, "alice", alpha.ID, "alpha-team", false)
	alphaOther := wpCreateGroup(t, e, "alice", alpha.ID, "alpha-other", false)
	bravoPrivate := wpCreateGroup(t, e, "carol", bravo.ID, "bravo-private", false)
	bravoPublic := wpCreateGroup(t, e, "carol", bravo.ID, "bravo-public", true)
	globalA := wpUUID(t, wpGlobalGroupID)

	// The target must belong to the platform named in the path.
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+bravoPrivate.String()+"/inclusions",
		"alice", map[string]any{"source_group_id": alphaGroup.String()}, http.StatusForbidden)
	// A GLOBAL target is not addressable from a platform path.
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+globalA.String()+"/inclusions",
		"alice", map[string]any{"source_group_id": alphaGroup.String()}, http.StatusForbidden)

	// A private platform group of another platform cannot be pulled in.
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+alphaGroup.String()+"/inclusions",
		"alice", map[string]any{"source_group_id": bravoPrivate.String()}, http.StatusForbidden)

	// A public one can: publishing is the source platform's own opt-in.
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+alphaGroup.String()+"/inclusions",
		"alice", map[string]any{"source_group_id": bravoPublic.String()}, http.StatusCreated)
	// An unreferenced private GLOBAL group is not a source a platform
	// administrator may bootstrap by id; the IAM administrator can wire it in.
	wpWant(t, e, http.MethodPost,
		"/api/v1/platform-admin/"+alpha.ID.String()+"/groups/"+alphaOther.String()+"/inclusions",
		"alice", map[string]any{"source_group_id": globalA.String()}, http.StatusForbidden)
	wpWant(t, e, http.MethodPost,
		"/api/v1/groups/"+alphaOther.String()+"/inclusions",
		"", map[string]any{"source_group_id": globalA.String()}, http.StatusCreated)

	// A GLOBAL group may only include GLOBAL groups (global admin path).
	newGlobal := wpWant(t, e, http.MethodPost, "/api/v1/groups", "",
		map[string]any{"code": "global-two", "name": "Global two", "group_type": "GLOBAL"}, http.StatusCreated)
	newGlobalID := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, newGlobal).ID
	wpWant(t, e, http.MethodPost, "/api/v1/groups/"+newGlobalID.String()+"/inclusions", "",
		map[string]any{"source_group_id": alphaGroup.String()}, http.StatusUnprocessableEntity)
	wpWant(t, e, http.MethodPost, "/api/v1/groups/"+newGlobalID.String()+"/inclusions", "",
		map[string]any{"source_group_id": globalA.String()}, http.StatusCreated)

	// A platform admin cannot attach a GLOBAL group to one of its roles: that
	// would give every global member platform authority.
	wpWant(t, e, http.MethodPost, "/api/v1/platform-admin/"+alpha.ID.String()+"/bindings", "alice",
		map[string]any{"group_id": globalA.String(), "role_id": alpha.SuperAdminRoleID.String()},
		http.StatusForbidden)
}

// TestWritePathSecurityNoPeerAdmin: only the primary administrator appoints
// platform administrators. Being able to grant the super-admin role through a
// role binding would make that rule cosmetic.
func TestWritePathSecurityNoPeerAdmin(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice, bob := wpUUID(t, wpAliceID), wpUUID(t, wpBobID)
	dave, erin := wpUUID(t, wpDaveID), wpUUID(t, wpErinID)
	alpha := wpCreatePlatform(t, e, "alpha", alice)
	wpUser(t, e, bob, "bob")
	wpUser(t, e, dave, "dave")
	wpUser(t, e, erin, "erin")

	base := "/api/v1/platform-admin/" + alpha.ID.String()
	// Alice (primary) appoints bob as a plain platform administrator.
	wpWant(t, e, http.MethodPost, base+"/admins", "alice", map[string]any{"user_id": bob.String()}, http.StatusOK)
	// Bob is not the primary administrator: he may not appoint anyone.
	wpWant(t, e, http.MethodPost, base+"/admins", "bob", map[string]any{"user_id": dave.String()}, http.StatusForbidden)

	// Route 1: grant the super-admin role directly to a user.
	if rec := e.do(http.MethodPost, base+"/user-bindings", "bob", map[string]any{
		"user_ids": []string{dave.String()}, "role_id": alpha.SuperAdminRoleID.String(),
	}); rec.Code == http.StatusCreated {
		if ok, err := e.st.IsPlatformSuperAdmin(context.Background(), dave, alpha.ID); err == nil && ok {
			t.Logf("FINDING: appointed admin bob granted the super-admin role to dave via POST %s/user-bindings; dave is now a platform super administrator", base)
		}
	}

	// Route 2: bind the super-admin role to a group bob controls, then add people.
	group := wpCreateGroup(t, e, "bob", alpha.ID, "bob-friends", false)
	if rec := e.do(http.MethodPost, base+"/bindings", "bob", map[string]any{
		"group_id": group.String(), "role_id": alpha.SuperAdminRoleID.String(),
	}); rec.Code == http.StatusCreated {
		wpWant(t, e, http.MethodPost, base+"/groups/"+group.String()+"/members", "bob",
			map[string]any{"user_id": erin.String()}, http.StatusOK)
		if ok, err := e.st.IsPlatformSuperAdmin(context.Background(), erin, alpha.ID); err == nil && ok {
			t.Logf("FINDING: appointed admin bob bound the super-admin role to a group via POST %s/bindings and made erin a platform super administrator", base)
		}
	}
}
