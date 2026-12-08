package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Tuple projection tests.
//
// IAM PostgreSQL stays the source of truth; ExportTuples rebuilds the OpenFGA
// projection from it. In `openfga` mode the projection is *enforced*, so any
// relation that Check() honours but ExportTuples omits silently changes
// authorization. These tests pin the current projection so such drift shows up
// as a failing assertion instead of a quiet lockout (or quiet grant).

// tpEnv tracks fixture rows so each test removes exactly what it created.
type tpEnv struct {
	t      *testing.T
	users  []uuid.UUID
	groups []uuid.UUID
	roles  []uuid.UUID
}

func newTPEnv(t *testing.T) *tpEnv {
	e := &tpEnv{t: t}
	t.Cleanup(e.cleanup)
	return e
}

func uuidInList(ids []uuid.UUID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = "'" + id.String() + "'"
	}
	return strings.Join(parts, ",")
}

func (e *tpEnv) exec(format string, ids []uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	if err := testStore.Exec(context.Background(), fmt.Sprintf(format, uuidInList(ids))); err != nil {
		e.t.Logf("fixture cleanup %q: %v", format, err)
	}
}

func (e *tpEnv) cleanup() {
	// Bindings and memberships first, then the objects they reference.
	e.exec(`DELETE FROM iam.iam_user_role_binding WHERE user_id IN (%s)`, e.users)
	e.exec(`DELETE FROM iam.iam_user_role_binding WHERE role_id IN (%s)`, e.roles)
	e.exec(`DELETE FROM iam.iam_group_role_binding WHERE group_id IN (%s)`, e.groups)
	e.exec(`DELETE FROM iam.iam_group_role_binding WHERE role_id IN (%s)`, e.roles)
	e.exec(`DELETE FROM iam.iam_group_member WHERE group_id IN (%s)`, e.groups)
	e.exec(`DELETE FROM iam.iam_group_inclusion WHERE target_group_id IN (%s)`, e.groups)
	e.exec(`DELETE FROM iam.iam_group_inclusion WHERE source_group_id IN (%s)`, e.groups)
	e.exec(`DELETE FROM iam.iam_group WHERE id IN (%s)`, e.groups)
	e.exec(`DELETE FROM iam.iam_role_permission WHERE role_id IN (%s)`, e.roles)
	e.exec(`DELETE FROM iam.iam_role WHERE id IN (%s)`, e.roles)
	e.exec(`DELETE FROM iam.iam_user WHERE id IN (%s)`, e.users)
}

// user creates an active user. employeeID is optional and used by the dynamic
// member-filter tests.
func (e *tpEnv) user(employeeID string) uuid.UUID {
	suffix := strings.Split(uuid.NewString(), "-")[0]
	u, err := testStore.CreateUser(context.Background(), model.CreateUserInput{
		Username:    "tpu" + suffix,
		DisplayName: "Tuple User",
		Email:       "tpu" + suffix + "@example.edu",
		EmployeeID:  employeeID,
	}, "test")
	if err != nil {
		e.t.Fatalf("create fixture user: %v", err)
	}
	e.users = append(e.users, u.ID)
	return u.ID
}

// group creates a PLATFORM group on the project demo platform (nil filter) or a
// dynamic group when filter is set.
func (e *tpEnv) group(filter json.RawMessage) uuid.UUID {
	return e.groupWith(filter, false)
}

// publicGroup creates a public PLATFORM group, usable as an inclusion source.
func (e *tpEnv) publicGroup() uuid.UUID {
	return e.groupWith(nil, true)
}

func (e *tpEnv) groupWith(filter json.RawMessage, public bool) uuid.UUID {
	suffix := strings.Split(uuid.NewString(), "-")[0]
	platformID := mustUUID(platformProj)
	g, err := testStore.CreateGroup(context.Background(), model.CreateGroupInput{
		Code:         "tpg" + suffix,
		Name:         "Tuple Group",
		GroupType:    "PLATFORM",
		PlatformID:   &platformID,
		Description:  "tuple projection fixture",
		MemberFilter: filter,
		IsPublic:     public,
	}, "test")
	if err != nil {
		e.t.Fatalf("create fixture group: %v", err)
	}
	e.groups = append(e.groups, g.ID)
	return g.ID
}

// role creates a role on the project demo platform.
func (e *tpEnv) role() uuid.UUID {
	suffix := strings.Split(uuid.NewString(), "-")[0]
	r, err := testStore.CreateRole(context.Background(), mustUUID(platformProj), model.CreateRoleInput{
		Code: "tpr" + suffix, Name: "Tuple Role",
	}, "test")
	if err != nil {
		e.t.Fatalf("create fixture role: %v", err)
	}
	e.roles = append(e.roles, r.ID)
	return r.ID
}

func tpExport(t *testing.T) map[string]bool {
	t.Helper()
	tuples, err := testStore.ExportTuples(context.Background())
	if err != nil {
		t.Fatalf("export tuples: %v", err)
	}
	if len(tuples) != len(tpKeySet(tuples)) {
		t.Fatalf("export returned duplicate tuples (%d rows, %d distinct)", len(tuples), len(tpKeySet(tuples)))
	}
	return tpKeySet(tuples)
}

// tpRoleCode reads the code of a fixture role.
func tpRoleCode(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var code string
	if err := testStore.pool.QueryRow(context.Background(), `SELECT code FROM iam.iam_role WHERE id=$1`, id).Scan(&code); err != nil {
		t.Fatalf("read role code: %v", err)
	}
	return code
}

func tpKeySet(tuples []Tuple) map[string]bool {
	out := make(map[string]bool, len(tuples))
	for _, tup := range tuples {
		out[tup.User+"|"+tup.Relation+"|"+tup.Object] = true
	}
	return out
}

func tpMember(user, group string) string {
	return "user:" + user + "|member|group:" + group
}

func tpGroupAssignee(groupID, roleKey string) string {
	return "group:" + groupID + "#member|assignee|role:" + roleKey
}

func tpUserAssignee(userID, roleKey string) string {
	return "user:" + userID + "|assignee|role:" + roleKey
}

func tpPlatformTuple(platformCode, roleKey string) string {
	return "platform:" + platformCode + "|platform|role:" + roleKey
}

// TestTupleProjectionConsistency rebuilds the expected set from the raw IAM
// rows (the documented projection semantics) and requires ExportTuples to match
// it exactly: nothing missing, nothing left behind, nothing cross-platform.
func TestTupleProjectionConsistency(t *testing.T) {
	got := tpExport(t)
	want := tpExpected(t)

	missing, extra := 0, 0
	for key := range want {
		if !got[key] {
			missing++
			t.Errorf("missing projected tuple: %s", key)
		}
	}
	for key := range got {
		if !want[key] {
			extra++
			t.Errorf("projected tuple has no backing row: %s", key)
		}
	}
	if missing+extra > 0 {
		t.Fatalf("projection drifted from the source rows (%d missing, %d extra)", missing, extra)
	}

	// Export is a pure rebuild: repeated calls agree as sets.
	second := tpExport(t)
	if len(second) != len(got) {
		t.Fatalf("export is not stable: %d vs %d tuples", len(got), len(second))
	}
	for k := range got {
		if !second[k] {
			t.Fatalf("export is not stable: %q missing on the second run", k)
		}
	}

	// Demo seed anchors: both actor kinds (user: and group:#member) and both
	// GLOBAL and PROJECT-scoped object ids are projected.
	for _, key := range []string{
		tpMember(userAlice, groupDevs),
		tpMember(userCarol, groupTeaching),
		tpPlatformTuple("teaching", "teaching_admin"),
		tpGroupAssignee(groupDevs, "teaching_admin"),
		// Scoped keys carry the role code.
		tpPlatformTuple("project", "project_project_"+projectX+"_project_admin"),
		tpGroupAssignee(groupTech, "project_project_"+projectX+"_project_admin"),
	} {
		if !got[key] {
			t.Errorf("seed tuple missing from projection: %s", key)
		}
	}
	if got[tpMember(userCarol, groupDevs)] || got[tpMember(userAlice, groupTeaching)] {
		t.Error("membership tuple leaked across groups")
	}
	// Every role object belongs to exactly one platform, its id is prefixed with
	// that platform's code, and every assignee targets such a role object.
	rolePlatform := map[string]string{}
	for key := range got {
		parts := strings.Split(key, "|")
		if len(parts) != 3 || parts[1] != "platform" {
			continue
		}
		code := strings.TrimPrefix(parts[0], "platform:")
		roleObj := strings.TrimPrefix(parts[2], "role:")
		if prev, ok := rolePlatform[roleObj]; ok && prev != code {
			t.Errorf("role object %q claimed by two platforms: %s and %s", roleObj, prev, code)
		}
		rolePlatform[roleObj] = code
		if !strings.HasPrefix(roleObj, code+"_") {
			t.Errorf("role object %q is not prefixed with its platform code %q", roleObj, code)
		}
	}
	for key := range got {
		parts := strings.Split(key, "|")
		if len(parts) != 3 || parts[1] != "assignee" {
			continue
		}
		if _, ok := rolePlatform[strings.TrimPrefix(parts[2], "role:")]; !ok {
			t.Errorf("assignee tuple %q targets a role object without a platform claim", key)
		}
	}

	// The FGA model declares `platform.roles: [role]`, but IAM only projects the
	// reverse edge (role.platform); no tuple ever targets a platform object.
	for key := range got {
		if strings.Contains(key, "|roles|platform:") {
			t.Fatalf("unexpected platform.roles projection: %s", key)
		}
	}
	t.Logf("FINDING[P3]: authorization/openfga-model/model.fga declares platform.roles and an organization type, but ExportTuples only writes the role->platform edge and IAM no longer stores organizations (migration 0024); queries on platform.roles always return empty")
}

// tpExpected mirrors the documented projection semantics with plain SQL so the
// comparison does not depend on ExportTuples' own code.
func tpExpected(t *testing.T) map[string]bool {
	t.Helper()
	ctx := context.Background()
	out := map[string]bool{}

	// Expected membership is computed with the *authorizer's* own function
	// (direct + live/frozen inclusions + dynamic filters), so this comparison
	// does not merely mirror the export query.
	rows, err := testStore.pool.Query(ctx, `
		SELECT e.user_id, g.id
		FROM iam.iam_group g
		JOIN LATERAL iam.group_effective_members(g.id) e ON true
		JOIN iam.iam_user u ON u.id=e.user_id AND u.status='active'
		WHERE g.status='active'`)
	if err != nil {
		t.Fatalf("expected memberships: %v", err)
	}
	for rows.Next() {
		var userID, groupID uuid.UUID
		if err := rows.Scan(&userID, &groupID); err != nil {
			t.Fatalf("scan membership: %v", err)
		}
		out[tpMember(userID.String(), groupID.String())] = true
	}
	rows.Close()

	rows, err = testStore.pool.Query(ctx, `
		SELECT g.id, g.parent_group_id
		FROM iam.iam_group g
		JOIN iam.iam_group pg ON pg.id=g.parent_group_id AND pg.status='active'
		WHERE g.parent_group_id IS NOT NULL AND g.status='active'`)
	if err != nil {
		t.Fatalf("expected parent edges: %v", err)
	}
	for rows.Next() {
		var childID, parentID uuid.UUID
		if err := rows.Scan(&childID, &parentID); err != nil {
			t.Fatalf("scan parent edge: %v", err)
		}
		out["group:"+childID.String()+"#member|member|group:"+parentID.String()] = true
	}
	rows.Close()

	rows, err = testStore.pool.Query(ctx, `
		SELECT p.code, r.code, b.scope_type, b.scope_id, b.user_id, NULL::uuid
		FROM iam.iam_user_role_binding b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		JOIN iam.iam_platform p ON p.id=b.platform_id AND p.status='active'
		JOIN iam.iam_user u ON u.id=b.user_id AND u.status='active'
		WHERE b.status='active' AND b.valid_from <= now() AND (b.valid_until IS NULL OR b.valid_until > now())
		UNION ALL
		SELECT p.code, r.code, b.scope_type, b.scope_id, NULL::uuid, b.group_id
		FROM iam.iam_group_role_binding b
		JOIN iam.iam_role r ON r.id=b.role_id AND r.status='active'
		JOIN iam.iam_platform p ON p.id=b.platform_id AND p.status='active'
		JOIN iam.iam_group g ON g.id=b.group_id AND g.status='active'
		WHERE b.status='active' AND b.valid_from <= now() AND (b.valid_until IS NULL OR b.valid_until > now())`)
	if err != nil {
		t.Fatalf("expected bindings: %v", err)
	}
	for rows.Next() {
		var platformCode, roleCode, scopeType string
		var scopeID, userID, groupID *uuid.UUID
		if err := rows.Scan(&platformCode, &roleCode, &scopeType, &scopeID, &userID, &groupID); err != nil {
			t.Fatalf("scan binding: %v", err)
		}
		key := RoleObjectKey(platformCode, roleCode, scopeType, scopeID)
		out[tpPlatformTuple(platformCode, key)] = true
		switch {
		case userID != nil:
			out[tpUserAssignee(userID.String(), key)] = true
		case groupID != nil:
			out[tpGroupAssignee(groupID.String(), key)] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("expected bindings rows: %v", err)
	}
	return out
}

// TestTupleProjectionAssignees covers the write/undo lifecycle of a role
// binding: group bound + user bound to the same role, the platform tuple is
// written once, and removals/revocations drop exactly the right tuples.
func TestTupleProjectionAssignees(t *testing.T) {
	ctx := context.Background()
	env := newTPEnv(t)
	platformID := mustUUID(platformProj)
	u1 := env.user("")
	u2 := env.user("")
	g := env.group(nil)
	role := env.role()
	scope := model.Scope{Type: "GLOBAL"}

	if _, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: g, PlatformID: platformID, RoleID: role, Scope: scope,
	}, "test"); err != nil {
		t.Fatalf("bind group: %v", err)
	}
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: u1, PlatformID: platformID, RoleID: role, Scope: scope,
	}, "test"); err != nil {
		t.Fatalf("bind user: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, g, u2, nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}

	key := "project_" + tpRoleCode(t, role)

	set := tpExport(t)
	for _, want := range []string{
		tpPlatformTuple("project", key),
		tpGroupAssignee(g.String(), key),
		tpUserAssignee(u1.String(), key),
		tpMember(u2.String(), g.String()),
	} {
		if !set[want] {
			t.Fatalf("missing tuple after binding: %s", want)
		}
	}
	// The platform tuple is deduped: one per role object even with two sources.
	count := 0
	for k := range set {
		if k == tpPlatformTuple("project", key) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("platform tuple must be deduped, found %d", count)
	}

	// Removing the group member drops only the membership tuple.
	if err := testStore.RemoveGroupMember(ctx, g, u2, "test"); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	set = tpExport(t)
	if set[tpMember(u2.String(), g.String())] {
		t.Fatal("removed member still projected")
	}
	if !set[tpGroupAssignee(g.String(), key)] {
		t.Fatal("group assignee tuple must survive member removal")
	}

	// Revoking the group binding drops the group assignee, keeps the user one.
	gb, err := testStore.ListGroupBindings(ctx, &g, nil)
	if err != nil || len(gb) == 0 {
		t.Fatalf("list group bindings: %v (%d)", err, len(gb))
	}
	if _, err := testStore.RevokeGroupBinding(ctx, gb[0].ID, "test"); err != nil {
		t.Fatalf("revoke group binding: %v", err)
	}
	set = tpExport(t)
	if set[tpGroupAssignee(g.String(), key)] {
		t.Fatal("revoked group binding still projected")
	}
	if !set[tpUserAssignee(u1.String(), key)] {
		t.Fatal("user binding lost when the group binding was revoked")
	}

	// Revoking the last binding removes the platform tuple as well.
	ub, err := testStore.ListUserBindings(ctx, &u1, nil)
	if err != nil || len(ub) == 0 {
		t.Fatalf("list user bindings: %v (%d)", err, len(ub))
	}
	if _, err := testStore.RevokeUserBinding(ctx, ub[0].ID, "test"); err != nil {
		t.Fatalf("revoke user binding: %v", err)
	}
	set = tpExport(t)
	for _, gone := range []string{
		tpPlatformTuple("project", key),
		tpUserAssignee(u1.String(), key),
	} {
		if set[gone] {
			t.Fatalf("tuple %s survived revocation of every binding", gone)
		}
	}
}

// TestTupleProjectionDisabledCascade proves the projection filters disabled
// users, roles and groups, and time-boxed memberships/bindings.
func TestTupleProjectionDisabledCascade(t *testing.T) {
	ctx := context.Background()
	env := newTPEnv(t)
	platformID := mustUUID(platformProj)
	u := env.user("")
	g := env.group(nil)
	role := env.role()

	if _, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: g, PlatformID: platformID, RoleID: role, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("bind group: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, g, u, nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	roleKey := "project_" + tpRoleCode(t, role)

	set := tpExport(t)
	if !set[tpMember(u.String(), g.String())] || !set[tpGroupAssignee(g.String(), roleKey)] {
		t.Fatalf("fixture not projected before disabling: %v", set)
	}

	// Disabled user: no membership tuple (group assignee stays, the group is
	// still bound and other members may exist).
	if _, err := testStore.DisableUser(ctx, u, "test"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if tpExport(t)[tpMember(u.String(), g.String())] {
		t.Fatal("disabled user still projected as a group member")
	}
	if _, err := testStore.EnableUser(ctx, u, "test"); err != nil {
		t.Fatalf("enable user: %v", err)
	}
	if !tpExport(t)[tpMember(u.String(), g.String())] {
		t.Fatal("re-enabled user is missing from the projection")
	}

	// Disabled role: both the platform tuple and the assignee disappear.
	if _, err := testStore.SetRoleStatus(ctx, role, "disabled", "test"); err != nil {
		t.Fatalf("disable role: %v", err)
	}
	set = tpExport(t)
	if set[tpGroupAssignee(g.String(), roleKey)] || set[tpPlatformTuple("project", roleKey)] {
		t.Fatal("disabled role is still projected")
	}
	if _, err := testStore.SetRoleStatus(ctx, role, "active", "test"); err != nil {
		t.Fatalf("enable role: %v", err)
	}
	if !tpExport(t)[tpGroupAssignee(g.String(), roleKey)] {
		t.Fatal("re-enabled role did not come back in the projection")
	}

	// Disabled group: membership and its binding both disappear.
	if _, err := testStore.SetGroupStatus(ctx, g, "disabled", "test"); err != nil {
		t.Fatalf("disable group: %v", err)
	}
	set = tpExport(t)
	if set[tpMember(u.String(), g.String())] || set[tpGroupAssignee(g.String(), roleKey)] {
		t.Fatal("disabled group is still projected")
	}
	if _, err := testStore.SetGroupStatus(ctx, g, "active", "test"); err != nil {
		t.Fatalf("enable group: %v", err)
	}

	// Expired membership: present in the table, absent from the projection.
	past := time.Now().Add(-time.Hour)
	if _, err := testStore.AddGroupMember(ctx, g, u, &past, "test"); err != nil {
		t.Fatalf("add expired member: %v", err)
	}
	if tpExport(t)[tpMember(u.String(), g.String())] {
		t.Fatal("expired membership must not be projected")
	}

	// Expired binding window: same rule for role tuples.
	u2 := env.user("")
	from := time.Now().Add(-2 * time.Hour)
	until := time.Now().Add(-time.Hour)
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: u2, PlatformID: platformID, RoleID: role, Scope: model.Scope{Type: "GLOBAL"},
		ValidFrom: &from, ValidUntil: &until,
	}, "test"); err != nil {
		t.Fatalf("create expired binding: %v", err)
	}
	if tpExport(t)[tpUserAssignee(u2.String(), roleKey)] {
		t.Fatal("expired binding must not be projected")
	}
}

// TestTupleProjectionScopedRoleKey pins how scoped role object ids are built.
func TestTupleProjectionScopedRoleKey(t *testing.T) {
	ctx := context.Background()
	env := newTPEnv(t)
	platformID := mustUUID(platformProj)
	projectScopeID := mustUUID(matrixProjectX)
	docScopeID := mustUUID(matrixDocY)

	// GLOBAL keys carry both the platform and the role code.
	if got := RoleObjectKey("teaching", "student", "GLOBAL", nil); got != "teaching_student" {
		t.Fatalf("global key = %q, want teaching_student", got)
	}
	// Scope id participates in the key.
	keyX := RoleObjectKey("project", "project_admin", "PROJECT", &projectScopeID)
	keyY := RoleObjectKey("project", "project_admin", "PROJECT", &docScopeID)
	if keyX == keyY {
		t.Fatal("different scope ids must produce different role object ids")
	}
	if keyX != "project_project_"+matrixProjectX+"_project_admin" {
		t.Fatalf("scoped key = %q, want <platform>_<scope_type>_<scope>_<role>", keyX)
	}

	// Regression: the scoped key must carry the role code, otherwise every role
	// at the same scope collapses into one OpenFGA object and an assignee of one
	// role satisfies the check for its siblings.
	u1 := env.user("")
	u2 := env.user("")
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: u1, PlatformID: platformID, RoleID: mustUUID(roleProjAdmin),
		Scope: model.Scope{Type: "PROJECT", ID: &projectScopeID},
	}, "test"); err != nil {
		t.Fatalf("bind project_admin: %v", err)
	}
	viewerRole := mustUUID("c3030303-0000-4000-8000-000000000001")
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: u2, PlatformID: platformID, RoleID: viewerRole,
		Scope: model.Scope{Type: "PROJECT", ID: &projectScopeID},
	}, "test"); err != nil {
		t.Fatalf("bind viewer: %v", err)
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, `DELETE FROM iam.iam_user_role_binding WHERE user_id IN ('`+u1.String()+`','`+u2.String()+`')`)
	})

	adminKey := RoleObjectKey("project", "project_admin", "PROJECT", &projectScopeID)
	viewerKey := RoleObjectKey("project", "viewer", "PROJECT", &projectScopeID)
	if adminKey == viewerKey {
		t.Fatalf("sibling roles at one scope must not share a role object (%q)", adminKey)
	}
	set := tpExport(t)
	// Each user is projected onto its own role object, never the sibling's.
	if !set[tpUserAssignee(u1.String(), adminKey)] {
		t.Fatal("project_admin assignee missing from its role object")
	}
	if !set[tpUserAssignee(u2.String(), viewerKey)] {
		t.Fatal("viewer assignee missing from its role object")
	}
	if set[tpUserAssignee(u2.String(), adminKey)] {
		t.Fatal("the viewer must not be projected onto the project_admin role object")
	}
}

// TestTupleProjectionNestedGroups covers the parent-group edge that carries
// inheritance from a child group to its parent.
func TestTupleProjectionNestedGroups(t *testing.T) {
	ctx := context.Background()
	env := newTPEnv(t)
	platformID := mustUUID(platformProj)
	child := env.group(nil)

	if _, err := testStore.MoveGroup(ctx, platformID, child, ptrUUID(mustUUID(groupTech)), "test"); err != nil {
		t.Fatalf("move group: %v", err)
	}
	tuple := "group:" + child.String() + "#member|member|group:" + groupTech
	if !tpExport(t)[tuple] {
		t.Fatalf("nested group edge missing: %s", tuple)
	}

	if _, err := testStore.MoveGroup(ctx, platformID, child, nil, "test"); err != nil {
		t.Fatalf("detach group: %v", err)
	}
	if tpExport(t)[tuple] {
		t.Fatal("detached group still projected as a child of the parent")
	}
}

// TestTupleProjectionInclusionsAndFilters compares Check()'s membership rules
// with what the projection can express. Includes and dynamic filters grant
// authorization in SQL but never produce member tuples.
func TestTupleProjectionInclusionsAndFilters(t *testing.T) {
	ctx := context.Background()
	env := newTPEnv(t)
	platformID := mustUUID(platformProj)
	role := env.role()
	// Check() resolves the permission by code == action, so reuse the seeded
	// project permission (task.view).
	if _, err := testStore.SetRolePermissions(ctx, role, []uuid.UUID{mustUUID("d3030303-0000-4000-8000-000000000001")}, "test"); err != nil {
		t.Fatalf("attach permission: %v", err)
	}

	source := env.publicGroup()
	target := env.group(nil)
	member := env.user("")
	if _, err := testStore.AddGroupMember(ctx, source, member, nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if _, err := testStore.CreateGroupInclusion(ctx, target, source, "LIVE", "test"); err != nil {
		t.Fatalf("create inclusion: %v", err)
	}
	if _, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: target, PlatformID: platformID, RoleID: role, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("bind target group: %v", err)
	}

	// SQL says yes: the member reaches the target group through the LIVE
	// inclusion, so the binding applies.
	if d := check(t, member.String(), "project", "", "", "task.view"); !d.Allowed {
		t.Fatalf("precondition: inclusion membership should authorize, got %q", d.Reason)
	}
	set := tpExport(t)
	if !set[tpMember(member.String(), source.String())] {
		t.Fatal("direct membership in the source group must be projected")
	}
	// The projection materialises effective membership: a member reached through
	// a LIVE inclusion is projected onto the target group directly, matching what
	// Check() answers. (No group->group edge is written, so the model needs none.)
	if !set[tpMember(member.String(), target.String())] {
		t.Fatal("a member reached through a LIVE inclusion must be projected onto the target group")
	}

	// Dynamic (member-filter) groups have the same gap.
	dyn := env.group(json.RawMessage(`{"employee_id_prefix":"TPF"}`))
	dynMember := env.user("TPF001")
	dynRole := env.role()
	if _, err := testStore.SetRolePermissions(ctx, dynRole, []uuid.UUID{mustUUID("d3030303-0000-4000-8000-000000000003")}, "test"); err != nil {
		t.Fatalf("attach permission: %v", err)
	}
	if _, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: dyn, PlatformID: platformID, RoleID: dynRole, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("bind dynamic group: %v", err)
	}
	if d := check(t, dynMember.String(), "project", "", "", "task.approve"); !d.Allowed {
		t.Fatalf("precondition: filter membership should authorize, got %q", d.Reason)
	}
	// Dynamic (filter) groups are materialised at export time, mirroring Check().
	if !tpExport(t)[tpMember(dynMember.String(), dyn.String())] {
		t.Fatal("a member matching a group's filter must be projected onto that group")
	}
}
