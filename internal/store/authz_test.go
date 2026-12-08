package store

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/model"
)

const (
	userAlice      = "a1111111-1111-4111-8111-111111111111"
	userBob        = "a2222222-2222-4222-8222-222222222222"
	userCarol      = "a3333333-3333-4333-8333-333333333333"
	groupDevs      = "b1111111-1111-4111-8111-111111111111"
	groupTech      = "b2222222-2222-4222-8222-222222222222"
	groupTeaching  = "b3333333-3333-4333-8333-333333333333"
	platformTeach  = "22222222-2222-4222-8222-000000000001"
	platformRes    = "22222222-2222-4222-8222-000000000002"
	platformProj   = "22222222-2222-4222-8222-000000000003"
	roleResearcher = "c2020202-0000-4000-8000-000000000001"
	roleProjAdmin  = "c3030303-0000-4000-8000-000000000003"
	projectX       = "e1111111-1111-4111-8111-111111111111"
	orgExample     = "11111111-1111-4111-8111-111111111111"
)

var testStore *Store

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		fmt.Println("TEST_DATABASE_URL not set; skipping store integration tests")
		os.Exit(0)
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		fmt.Printf("open test db: %v\n", err)
		os.Exit(1)
	}
	testStore = st
	if err := st.Migrate(ctx); err != nil {
		fmt.Printf("migrate test db: %v\n", err)
		os.Exit(1)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity, iam.iam_platform,
		iam.iam_group, iam.iam_group_member, iam.iam_role, iam.iam_permission, iam.iam_role_permission,
		iam.iam_resource, iam.iam_group_role_binding, iam.iam_user_role_binding,
		iam.iam_audit_log, iam.iam_outbox_event,
		iam.iam_github_identity, iam.iam_github_oauth_state, iam.iam_github_repo CASCADE`); err != nil {
		fmt.Printf("truncate test db: %v\n", err)
		os.Exit(1)
	}
	seed, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		fmt.Printf("read seed: %v\n", err)
		os.Exit(1)
	}
	if err := st.Exec(ctx, string(seed)); err != nil {
		fmt.Printf("seed test db: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	st.Close()
	os.Exit(code)
}

func mustUUID(s string) uuid.UUID { return uuid.MustParse(s) }

func check(t *testing.T, user, platform, resType, resID, action string) model.Decision {
	t.Helper()
	d, err := testStore.Check(context.Background(), model.CheckRequest{
		UserID:   mustUUID(user),
		Platform: platform,
		Resource: model.CheckResource{Type: resType, ID: resID},
		Action:   action,
	})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return d
}

// 1. One account works on three platforms while keeping a single internal user id.
func TestOneUserThreePlatforms(t *testing.T) {
	ctx := context.Background()
	for _, platform := range []string{"teaching", "research", "project"} {
		roles, err := testStore.EffectiveRoles(ctx, mustUUID(userAlice), platform)
		if err != nil {
			t.Fatalf("effective roles %s: %v", platform, err)
		}
		if len(roles) == 0 {
			t.Fatalf("expected roles for alice on %s", platform)
		}
		for _, r := range roles {
			if r.PlatformCode != platform {
				t.Fatalf("role %s leaked from platform %s", r.RoleCode, r.PlatformCode)
			}
		}
	}
}

// 2. A global group can be granted different roles on different platforms.
func TestGlobalGroupCrossPlatform(t *testing.T) {
	if d := check(t, userAlice, "teaching", "", "", "user.manage"); !d.Allowed {
		t.Fatalf("expected teaching admin via developers, got %s", d.Reason)
	}
	if d := check(t, userAlice, "research", "", "", "project.view"); !d.Allowed {
		t.Fatalf("expected research researcher via developers, got %s", d.Reason)
	}
	if d := check(t, userAlice, "project", "", "", "task.view"); d.Allowed {
		t.Fatal("developers group must not grant project platform permissions")
	}
}

// 4. Platform groups can only be bound to their own platform.
func TestPlatformGroupIsolation(t *testing.T) {
	ctx := context.Background()
	_, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID:    mustUUID(groupTeaching),
		PlatformID: mustUUID(platformRes),
		RoleID:     mustUUID(roleResearcher),
		Scope:      model.Scope{Type: "GLOBAL"},
	}, "test")
	if err == nil {
		t.Fatal("expected platform group isolation violation")
	}
}

// 5. Project-scoped roles do not leak to other projects.
func TestProjectScopeIsolation(t *testing.T) {
	if d := check(t, userAlice, "project", "project", projectX, "task.approve"); !d.Allowed {
		t.Fatalf("expected project admin on project X, got %s", d.Reason)
	}
	other := uuid.NewString()
	if d := check(t, userAlice, "project", "project", other, "task.approve"); d.Allowed {
		t.Fatal("project-scoped role leaked to another project")
	}
	// A document inherits the project scope through its parent.
	if d := check(t, userAlice, "project", "document", "e2222222-2222-4222-8222-222222222222", "member.manage"); !d.Allowed {
		t.Fatalf("expected inherited project scope for document, got %s", d.Reason)
	}
}

// 6. Removing a group member only removes that group's contribution.
func TestRemoveGroupMember(t *testing.T) {
	ctx := context.Background()
	if err := testStore.RemoveGroupMember(ctx, mustUUID(groupTech), mustUUID(userAlice), "test"); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testStore.AddGroupMember(context.Background(), mustUUID(groupTech), mustUUID(userAlice), nil, "test")
	})
	if d := check(t, userAlice, "project", "project", projectX, "task.approve"); d.Allowed {
		t.Fatal("project admin should be revoked after leaving technical department")
	}
	if d := check(t, userAlice, "teaching", "", "", "user.manage"); !d.Allowed {
		t.Fatal("developers group contribution must survive removal from another group")
	}
}

func TestDisabledUserDenied(t *testing.T) {
	ctx := context.Background()
	user, err := testStore.CreateUser(ctx, model.CreateUserInput{Username: "dave", DisplayName: "Dave"}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	platform := mustUUID(platformTeach)
	role := mustUUID("c1010101-0000-4000-8000-000000000001")
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: user.ID, PlatformID: platform, RoleID: role, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("bind role: %v", err)
	}
	if d := check(t, user.ID.String(), "teaching", "", "", "course.view"); !d.Allowed {
		t.Fatalf("expected course.view before disable, got %s", d.Reason)
	}
	if _, err := testStore.DisableUser(ctx, user.ID, "test"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if d := check(t, user.ID.String(), "teaching", "", "", "course.view"); d.Allowed {
		t.Fatal("disabled user must be denied")
	}
}

func TestEffectivePermissionsAndSources(t *testing.T) {
	ctx := context.Background()
	perms, err := testStore.EffectivePermissions(ctx, mustUUID(userCarol), "teaching")
	if err != nil {
		t.Fatalf("effective permissions: %v", err)
	}
	found := false
	for _, p := range perms {
		if p.Code == "course.create" {
			found = true
			if len(p.Sources) == 0 || p.Sources[0].Type != "USER" {
				t.Fatalf("expected direct user binding source, got %+v", p.Sources)
			}
		}
	}
	if !found {
		t.Fatal("carol should have course.create via direct teacher binding")
	}
	d := check(t, userAlice, "teaching", "", "", "user.manage")
	if len(d.Sources) == 0 || d.Sources[0].GroupName == "" {
		t.Fatalf("expected group source explanation, got %+v", d.Sources)
	}
}

func TestOutboxAndAuditWritten(t *testing.T) {
	ctx := context.Background()
	user, err := testStore.CreateUser(ctx, model.CreateUserInput{Username: "erin", DisplayName: "Erin"}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	events, err := testStore.ListOutboxEvents(ctx, 100, "")
	if err != nil {
		t.Fatalf("outbox: %v", err)
	}
	found := false
	for _, e := range events {
		if e.AggregateID == user.ID && e.EventType == "USER_CREATED" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected USER_CREATED outbox event")
	}
	logs, err := testStore.ListAuditLogs(ctx, 100, 0)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(logs) == 0 {
		t.Fatal("expected audit entries")
	}
}

var _ = orgExample
var _ = userBob

func TestRetryOutboxEvent(t *testing.T) {
	ctx := context.Background()
	if err := testStore.Exec(ctx, `UPDATE iam.iam_outbox_event
		SET status='failed', attempts=3, last_error='boom'
		WHERE id=(SELECT max(id) FROM iam.iam_outbox_event)`); err != nil {
		t.Fatal(err)
	}
	failed, err := testStore.ListOutboxEvents(ctx, 100, "failed")
	if err != nil || len(failed) == 0 {
		t.Fatalf("failed events: %v %v", failed, err)
	}
	target := failed[0]
	if err := testStore.RetryOutboxEvent(ctx, target.ID); err != nil {
		t.Fatal(err)
	}
	pending, err := testStore.ListOutboxEvents(ctx, 100, "pending")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range pending {
		if event.ID == target.ID {
			found = true
			if event.Attempts != 0 || event.LastError != "" {
				t.Fatalf("retry did not reset event: %+v", event)
			}
		}
	}
	if !found {
		t.Fatal("retried event is not pending")
	}
}

// Child groups inherit the bindings of their ancestors; deleting the parent
// revokes them and detaches the child.
func TestChildGroupInheritsParentBinding(t *testing.T) {
	ctx := context.Background()
	platformID := mustUUID(platformTeach)
	parent, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "inh-parent-test", Name: "Inheritance Parent", GroupType: "PLATFORM", PlatformID: &platformID,
	}, "test")
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}
	child, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "inh-child-test", Name: "Inheritance Child", GroupType: "PLATFORM",
		PlatformID: &platformID, ParentGroupID: &parent.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	inhUser, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "inh-user", DisplayName: "Inheritance User", Email: "inh@example.edu", EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, child.ID, inhUser.ID, nil, "test"); err != nil {
		t.Fatalf("add user to child: %v", err)
	}
	if _, err := testStore.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: parent.ID, PlatformID: platformID, RoleID: mustUUID("c1010101-0000-4000-8000-000000000002"),
		Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("bind parent: %v", err)
	}
	if d := check(t, inhUser.ID.String(), "teaching", "course", "", "course.view"); !d.Allowed {
		t.Fatalf("expected inherited permission, got %s", d.Reason)
	}
	if err := testStore.DeleteGroup(ctx, parent.ID, "test"); err != nil {
		t.Fatalf("delete parent: %v", err)
	}
	if d := check(t, inhUser.ID.String(), "teaching", "course", "", "course.view"); d.Allowed {
		t.Fatal("expected permission to be revoked after deleting the parent group")
	}
	if err := testStore.DeleteGroup(ctx, child.ID, "test"); err != nil {
		t.Fatalf("delete child: %v", err)
	}
}
