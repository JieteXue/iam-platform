package store

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/reconcile"
)

// ---------------------------------------------------------------------------
// Projection consistency: what IAM exports as "the expected relation set",
// and whether reconcile can converge OpenFGA onto it.
// ---------------------------------------------------------------------------

// fakeTupleStore is an in-memory OpenFGA: /check answers from a tuple set,
// /write applies writes and deletes (idempotently, like the real API).
type fakeTupleStore struct {
	mu      sync.Mutex
	set     map[string]bool
	writes  int
	deletes int
	srv     *httptest.Server
}

func tupleKey(t openfga.Tuple) string {
	return t.User + "|" + t.Relation + "|" + t.Object
}

func newFakeTupleStore(t *testing.T) *fakeTupleStore {
	t.Helper()
	f := &fakeTupleStore{set: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/check"):
			var body struct {
				TupleKey openfga.Tuple `json:"tuple_key"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			allowed := f.set[tupleKey(body.TupleKey)]
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"allowed": allowed})
		case strings.HasSuffix(r.URL.Path, "/write"):
			var body struct {
				Writes struct {
					TupleKeys []openfga.Tuple `json:"tuple_keys"`
				} `json:"writes"`
				Deletes struct {
					TupleKeys []openfga.Tuple `json:"tuple_keys"`
				} `json:"deletes"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			for _, tup := range body.Writes.TupleKeys {
				if !f.set[tupleKey(tup)] {
					f.set[tupleKey(tup)] = true
				}
				f.writes++
			}
			for _, tup := range body.Deletes.TupleKeys {
				delete(f.set, tupleKey(tup))
				f.deletes++
			}
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{})
		default:
			t.Errorf("unexpected OpenFGA path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTupleStore) client() *openfga.Client {
	return openfga.New(f.srv.URL, "store", "model", f.srv.Client())
}

func (f *fakeTupleStore) has(ts ...Tuple) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tup := range ts {
		if !f.set[tupleKey(toOpenFGA(tup))] {
			return false
		}
	}
	return true
}

func (f *fakeTupleStore) add(tup Tuple) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.set[tupleKey(toOpenFGA(tup))] = true
}

func (f *fakeTupleStore) size() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.set)
}

func toOpenFGA(t Tuple) openfga.Tuple {
	return openfga.Tuple{User: t.User, Relation: t.Relation, Object: t.Object}
}

func toFGAList(ts []Tuple) []openfga.Tuple {
	out := make([]openfga.Tuple, 0, len(ts))
	for _, tup := range ts {
		out = append(out, toOpenFGA(tup))
	}
	return out
}

func hasTuple(tuples []Tuple, want Tuple) bool {
	for _, tup := range tuples {
		if tup == want {
			return true
		}
	}
	return false
}

// shadowProjFixture is an isolated platform with two roles, a group and a
// project resource, so projection assertions never touch seeded demo data.
type shadowProjFixture struct {
	user     model.User
	other    model.User
	platform model.Platform
	roleA    model.Role
	roleB    model.Role
	roleC    model.Role
	project  model.Resource
}

func newShadowProjFixture(t *testing.T) *shadowProjFixture {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	mkUser := func(prefix string) model.User {
		u, err := testStore.CreateUser(ctx, model.CreateUserInput{
			Username: prefix + "-" + suffix, DisplayName: prefix + " proj",
			Email: prefix + "-" + suffix + "@proj.example.edu", EmployeeID: strings.ToUpper(prefix) + suffix, EmailVerified: true,
		}, "test")
		if err != nil {
			t.Fatalf("create user %s: %v", prefix, err)
		}
		return u
	}
	f := &shadowProjFixture{user: mkUser("prja"), other: mkUser("prjb")}
	platform, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "prj-" + suffix, Name: "Projection " + suffix, OwnerUserIDs: []uuid.UUID{f.other.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	f.platform = platform
	mkRole := func(code string) model.Role {
		r, err := testStore.CreateRole(ctx, platform.ID, model.CreateRoleInput{Code: code, Name: code}, "test")
		if err != nil {
			t.Fatalf("create role %s: %v", code, err)
		}
		return r
	}
	f.roleA, f.roleB, f.roleC = mkRole("role-a"), mkRole("role-b"), mkRole("role-c")
	project, err := testStore.CreateResource(ctx, platform.ID, model.CreateResourceInput{
		ResourceType: "project", Code: "proj-1", Name: "Proj 1",
	}, "test")
	if err != nil {
		t.Fatalf("create project resource: %v", err)
	}
	f.project = project
	t.Cleanup(func() {
		c := context.Background()
		_ = testStore.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_outbox_event WHERE platform_id='%s'`, platform.ID))
		_ = testStore.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_audit_log WHERE detail->>'platform_id'='%s'`, platform.ID))
		_ = testStore.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_platform WHERE id='%s'`, platform.ID))
		_ = testStore.Exec(c, fmt.Sprintf(`DELETE FROM iam.iam_user WHERE id IN ('%s','%s')`, f.user.ID, f.other.ID))
	})
	return f
}

func (f *shadowProjFixture) export(t *testing.T) []Tuple {
	t.Helper()
	tuples, err := testStore.ExportTuples(context.Background())
	if err != nil {
		t.Fatalf("export tuples: %v", err)
	}
	return tuples
}

func (f *shadowProjFixture) roleObject(role model.Role, scope string) string {
	key := f.platform.Code + "_" + role.Code
	if scope != "" {
		key += "_" + scope
	}
	return "role:" + key
}

func TestAuthzShadowExportTuplesProjection(t *testing.T) {
	ctx := context.Background()
	f := newShadowProjFixture(t)

	globalObj := f.roleObject(f.roleA, "")
	userTuple := Tuple{User: "user:" + f.user.ID.String(), Relation: "assignee", Object: globalObj}
	platformTuple := Tuple{User: "platform:" + f.platform.Code, Relation: "platform", Object: globalObj}

	if hasTuple(f.export(t), userTuple) {
		t.Fatal("a user with no binding must not be projected")
	}

	// 1. User binding → assignee + platform tuples.
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: f.user.ID, PlatformID: f.platform.ID, RoleID: f.roleA.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("create user binding: %v", err)
	}
	tuples := f.export(t)
	if !hasTuple(tuples, userTuple) || !hasTuple(tuples, platformTuple) {
		t.Fatalf("user binding not projected: %+v", tuples)
	}

	// 2. Group member + group binding → membership and group assignee tuples.
	group, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "grp-" + f.platform.Code, Name: "Group", GroupType: "PLATFORM", PlatformID: &f.platform.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, group.ID, f.user.ID, nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	groupObj := f.roleObject(f.roleB, "")
	groupAssignee := Tuple{User: "group:" + group.ID.String() + "#member", Relation: "assignee", Object: groupObj}
	memberTuple := Tuple{User: "user:" + f.user.ID.String(), Relation: "member", Object: "group:" + group.ID.String()}
	if _, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: group.ID, PlatformID: f.platform.ID, RoleID: f.roleB.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("create group binding: %v", err)
	}
	tuples = f.export(t)
	if !hasTuple(tuples, memberTuple) || !hasTuple(tuples, groupAssignee) {
		t.Fatalf("group projection missing: member=%v assignee=%v", hasTuple(tuples, memberTuple), hasTuple(tuples, groupAssignee))
	}

	// 3. Project-scoped bindings keep the role code in the object key, so two
	//    roles on the same project never share an OpenFGA object.
	scopedObj := "role:" + f.platform.Code + "_project_" + f.project.ID.String() + "_" + f.roleC.Code
	scopedTuple := Tuple{User: "user:" + f.user.ID.String(), Relation: "assignee", Object: scopedObj}
	scopedA, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: f.user.ID, PlatformID: f.platform.ID, RoleID: f.roleC.ID,
		Scope: model.Scope{Type: "PROJECT", ID: &f.project.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create scoped binding: %v", err)
	}
	if !hasTuple(f.export(t), scopedTuple) {
		t.Fatalf("project-scoped binding not projected as %s", scopedObj)
	}
	if scopedA.ScopeType != "PROJECT" {
		t.Fatalf("scope not stored: %+v", scopedA)
	}
	scopedB, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: f.user.ID, PlatformID: f.platform.ID, RoleID: f.roleB.ID,
		Scope: model.Scope{Type: "PROJECT", ID: &f.project.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create second scoped binding: %v", err)
	}
	otherObj := "role:" + f.platform.Code + "_project_" + f.project.ID.String() + "_" + f.roleB.Code
	if otherObj == scopedObj {
		t.Fatal("sibling roles on one project must not share an object key")
	}
	otherTuple := Tuple{User: "user:" + f.user.ID.String(), Relation: "assignee", Object: otherObj}
	if !hasTuple(f.export(t), otherTuple) {
		t.Fatalf("second scoped role not projected as %s", otherObj)
	}
	assignees, platformTuples := 0, 0
	for _, tup := range f.export(t) {
		if tup.Object != scopedObj {
			continue
		}
		switch tup.Relation {
		case "assignee":
			assignees++
		case "platform":
			platformTuples++
		}
	}
	if assignees != 1 || platformTuples != 1 {
		t.Fatalf("one scoped role should project 1 assignee + 1 platform tuple, got assignee=%d platform=%d", assignees, platformTuples)
	}
	// Revoking one binding leaves the other role's projection untouched.
	if _, err := testStore.RevokeUserBinding(ctx, scopedB.ID, "test"); err != nil {
		t.Fatalf("revoke scoped binding: %v", err)
	}
	if !hasTuple(f.export(t), scopedTuple) {
		t.Fatal("the surviving scoped role must still project its own tuple")
	}

	// 4. Removing the member drops only the membership tuple.
	if err := testStore.RemoveGroupMember(ctx, group.ID, f.user.ID, "test"); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	tuples = f.export(t)
	if hasTuple(tuples, memberTuple) {
		t.Fatal("removed membership must not be projected")
	}
	if !hasTuple(tuples, groupAssignee) {
		t.Fatal("the group's role binding must survive a member removal")
	}

	// 5. Revoking the group binding drops the group assignee.
	if _, err := testStore.RevokeGroupBinding(ctx, mustGroupBindingID(t, group.ID), "test"); err != nil {
		t.Fatalf("revoke group binding: %v", err)
	}
	if hasTuple(f.export(t), groupAssignee) {
		t.Fatal("revoked group binding must not be projected")
	}

	// 6. Expired membership and expired binding window are not projected.
	expired := time.Now().Add(-time.Minute)
	otherGroup, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "grpx-" + f.platform.Code, Name: "Group X", GroupType: "PLATFORM", PlatformID: &f.platform.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group x: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, otherGroup.ID, f.other.ID, &expired, "test"); err != nil {
		t.Fatalf("add expired member: %v", err)
	}
	if hasTuple(f.export(t), Tuple{User: "user:" + f.other.ID.String(), Relation: "member", Object: "group:" + otherGroup.ID.String()}) {
		t.Fatal("an expired membership must not be projected")
	}

	// 7. Disabled role removes its assignments but keeps the platform scope only
	//    while another active binding shares the object.
	if _, err := testStore.SetRoleStatus(ctx, f.roleA.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable role: %v", err)
	}
	tuples = f.export(t)
	if hasTuple(tuples, userTuple) || hasTuple(tuples, platformTuple) {
		t.Fatal("a disabled role must not be projected")
	}

	// 8. Disabling the platform removes every tuple for it.
	if _, err := testStore.SetPlatformStatus(ctx, f.platform.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable platform: %v", err)
	}
	for _, tup := range f.export(t) {
		if strings.Contains(tup.Object, f.platform.Code+"_") {
			t.Fatalf("disabled platform still projects %+v", tup)
		}
	}
}

// mustGroupBindingID finds the single active binding for a group.
func mustGroupBindingID(t *testing.T, groupID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := testStore.pool.QueryRow(context.Background(),
		`SELECT id FROM iam.iam_group_role_binding WHERE group_id=$1 AND status='active'`, groupID).Scan(&id); err != nil {
		t.Fatalf("find group binding: %v", err)
	}
	return id
}

func TestAuthzShadowReconcileConvergesMissing(t *testing.T) {
	ctx := context.Background()
	f := newShadowProjFixture(t)
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: f.user.ID, PlatformID: f.platform.ID, RoleID: f.roleA.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("create user binding: %v", err)
	}
	expected := f.export(t)

	// Materialise the full projection, then delete one tuple to simulate drift.
	fga := newFakeTupleStore(t)
	client := fga.client()
	if err := client.Write(ctx, toFGAList(expected), nil); err != nil {
		t.Fatalf("prime projection: %v", err)
	}
	if missing, err := reconcile.Verify(ctx, client, toFGAList(expected)); err != nil || len(missing) != 0 {
		t.Fatalf("primed projection should reconcile clean: missing=%d err=%v", len(missing), err)
	}

	victim := toOpenFGA(Tuple{User: "user:" + f.user.ID.String(), Relation: "assignee", Object: f.roleObject(f.roleA, "")})
	fga.mu.Lock()
	delete(fga.set, tupleKey(victim))
	fga.mu.Unlock()

	missing, err := reconcile.Verify(ctx, client, toFGAList(expected))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(missing) != 1 || missing[0] != victim {
		t.Fatalf("expected exactly the deleted tuple, got %+v", missing)
	}

	// Repair, then repair again: the second pass is a no-op.
	if err := client.Write(ctx, missing, nil); err != nil {
		t.Fatalf("repair: %v", err)
	}
	if again, err := reconcile.Verify(ctx, client, toFGAList(expected)); err != nil || len(again) != 0 {
		t.Fatalf("repair did not converge: missing=%d err=%v", len(again), err)
	}
	before := fga.size()
	if err := client.Write(ctx, missing, nil); err != nil {
		t.Fatalf("repeat repair must be tolerated by the client: %v", err)
	}
	if after := fga.size(); after != before {
		t.Fatalf("repeat repair changed the projection size: %d → %d", before, after)
	}
	if again, err := reconcile.Verify(ctx, client, toFGAList(expected)); err != nil || len(again) != 0 {
		t.Fatalf("projection drifted after repeat repair: missing=%d err=%v", len(again), err)
	}
}

func TestAuthzShadowReconcileBlindToSurplusTuples(t *testing.T) {
	ctx := context.Background()
	f := newShadowProjFixture(t)
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: f.user.ID, PlatformID: f.platform.ID, RoleID: f.roleA.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("create user binding: %v", err)
	}
	expected := f.export(t)
	fga := newFakeTupleStore(t)
	for _, tup := range expected {
		fga.add(tup)
	}

	// A tuple that IAM would never export (e.g. left over from a removed
	// binding) is invisible to Verify: it only walks the expected set.
	surplus := Tuple{
		User: "user:" + f.other.ID.String(), Relation: "assignee",
		Object: f.roleObject(f.roleA, ""),
	}
	fga.add(surplus)
	missing, err := reconcile.Verify(ctx, fga.client(), toFGAList(expected))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("surplus tuples are not reported as missing, got %+v", missing)
	}

	// And disabling the user leaves the stale tuple behind: projection cleanup
	// relies on events, so a disable that only flips a flag keeps the relation.
	if _, err := testStore.DisableUser(ctx, f.user.ID, "test"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	afterDisable := f.export(t)
	if hasTuple(afterDisable, Tuple{User: "user:" + f.user.ID.String(), Relation: "assignee", Object: f.roleObject(f.roleA, "")}) {
		t.Fatal("a disabled user must not be exported")
	}
	if missing, err := reconcile.Verify(ctx, fga.client(), toFGAList(afterDisable)); err != nil || len(missing) != 0 {
		t.Fatalf("stale tuples are not surfaced: missing=%d err=%v", len(missing), err)
	}
	// The SQL prefilter still denies, so the stale relation cannot grant access
	// in openfga mode.
	decision, err := testStore.Check(ctx, model.CheckRequest{UserID: f.user.ID, Platform: f.platform.Code, Action: "shadow.read"})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if decision.Allowed {
		t.Fatalf("disabled user must be denied by SQL: %+v", decision)
	}
}
