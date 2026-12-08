package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// The authorization matrix: things that must never leak across resources,
// platforms, groups or time windows. Each case pins the *current* contract; a
// failure means a behaviour change that needs a conscious decision.
const (
	matrixProjectPlatform   = "project"
	matrixProjectPlatformID = "22222222-2222-4222-8222-000000000003"
	matrixProjectX          = "e1111111-1111-4111-8111-111111111111"
	matrixDocY              = "e2222222-2222-4222-8222-222222222222"
	matrixRoleProjectAdm    = "c3030303-0000-4000-8000-000000000003"
)

func TestAuthzMatrixResourceHierarchy(t *testing.T) {
	// alice has project_admin on project X through tech_department; a document
	// inside project X inherits that scope, an unrelated resource does not.
	if d := check(t, userAlice, matrixProjectPlatform, "task", matrixProjectX, "task.approve"); !d.Allowed {
		t.Fatalf("project X: denied (%s)", d.Reason)
	}
	if d := check(t, userAlice, matrixProjectPlatform, "document", matrixDocY, "task.approve"); !d.Allowed {
		t.Fatalf("child document must inherit the project scope: %s", d.Reason)
	}
	if d := check(t, userAlice, matrixProjectPlatform, "project", uuid.NewString(), "task.approve"); d.Allowed {
		t.Fatal("an unrelated project must be denied")
	}
}

func TestAuthzMatrixScopeDoesNotLeakUpwards(t *testing.T) {
	ctx := context.Background()
	// Bind bob to the *document* only, then check the parent project.
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: mustUUID(userBob), PlatformID: mustUUID(matrixProjectPlatformID), RoleID: mustUUID(matrixRoleProjectAdm),
		Scope: model.Scope{Type: "RESOURCE", ID: ptrUUID(mustUUID(matrixDocY))},
	}, "test"); err != nil {
		t.Fatalf("create binding: %v", err)
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user_role_binding WHERE user_id='%s' AND role_id='%s'`,
			userBob, matrixRoleProjectAdm))
	})
	if d := check(t, userBob, matrixProjectPlatform, "document", matrixDocY, "task.approve"); !d.Allowed {
		t.Fatalf("document-scoped binding denied on its own resource: %s", d.Reason)
	}
	if d := check(t, userBob, matrixProjectPlatform, "project", matrixProjectX, "task.approve"); d.Allowed {
		t.Fatal("a document-scoped binding must not grant the parent project")
	}
}

func TestAuthzMatrixUnknownAndInvalidInputs(t *testing.T) {
	cases := []struct{ name, platform, resID, action, wantReason string }{
		{"unknown platform", "nope", "", "task.view", "platform not found"},
		{"unknown action", matrixProjectPlatform, "", "task.nope", "no matching role binding for this permission, platform and scope"},
		{"bad resource id", matrixProjectPlatform, "not-a-uuid", "task.view", "resource id must be a UUID"},
		{"unknown resource", matrixProjectPlatform, uuid.NewString(), "task.view", "resource not found or disabled"},
	}
	for _, tc := range cases {
		d := check(t, userAlice, tc.platform, "task", tc.resID, tc.action)
		if d.Allowed {
			t.Errorf("%s: must be denied", tc.name)
		}
		if d.Reason != tc.wantReason {
			t.Errorf("%s: reason = %q, want %q", tc.name, d.Reason, tc.wantReason)
		}
	}
}

func TestAuthzMatrixDisabledUserAndPlatform(t *testing.T) {
	ctx := context.Background()
	if d := check(t, userCarol, "teaching", "", "", "course.view"); !d.Allowed {
		t.Fatalf("carol should start allowed: %s", d.Reason)
	}
	if _, err := testStore.DisableUser(ctx, mustUUID(userCarol), "test"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if d := check(t, userCarol, "teaching", "", "", "course.view"); d.Allowed || d.Reason != "user is disabled" {
		t.Fatalf("disabled user must be denied: allowed=%v reason=%q", d.Allowed, d.Reason)
	}
	if _, err := testStore.EnableUser(ctx, mustUUID(userCarol), "test"); err != nil {
		t.Fatalf("re-enable: %v", err)
	}

	if _, err := testStore.SetPlatformStatus(ctx, mustUUID(platformRes), "disabled", "test"); err != nil {
		t.Fatalf("disable platform: %v", err)
	}
	t.Cleanup(func() { _, _ = testStore.SetPlatformStatus(ctx, mustUUID(platformRes), "active", "test") })
	if d := check(t, userBob, "research", "", "", "project.view"); d.Allowed || d.Reason != "platform is disabled" {
		t.Fatalf("disabled platform must deny: allowed=%v reason=%q", d.Allowed, d.Reason)
	}
}

func TestAuthzMatrixBindingValidityWindows(t *testing.T) {
	ctx := context.Background()
	early := time.Now().Add(-2 * time.Hour)
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user_role_binding WHERE user_id='%s' AND role_id='%s'`,
			userBob, matrixRoleProjectAdm))
	})
	// Expired binding must not grant.
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: mustUUID(userBob), PlatformID: mustUUID(matrixProjectPlatformID), RoleID: mustUUID(matrixRoleProjectAdm),
		Scope: model.Scope{Type: "GLOBAL"}, ValidFrom: &early, ValidUntil: &past,
	}, "test"); err != nil {
		t.Fatalf("create expired binding: %v", err)
	}
	if d := check(t, userBob, matrixProjectPlatform, "", "", "task.view"); d.Allowed {
		t.Fatal("an expired binding must not grant")
	}
	// Future start must not grant yet.
	_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user_role_binding WHERE user_id='%s'`, userBob))
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: mustUUID(userBob), PlatformID: mustUUID(matrixProjectPlatformID), RoleID: mustUUID(matrixRoleProjectAdm),
		Scope: model.Scope{Type: "GLOBAL"}, ValidFrom: &future,
	}, "test"); err != nil {
		t.Fatalf("create future binding: %v", err)
	}
	if d := check(t, userBob, matrixProjectPlatform, "", "", "task.view"); d.Allowed {
		t.Fatal("a not-yet-valid binding must not grant")
	}
}

func TestAuthzMatrixExpiredGroupMembership(t *testing.T) {
	ctx := context.Background()
	if d := check(t, userAlice, "teaching", "", "", "user.manage"); !d.Allowed {
		t.Fatalf("baseline: %s", d.Reason)
	}
	// Expire alice's membership of the developers group (which carries teaching admin).
	if err := testStore.Exec(ctx, fmt.Sprintf(`UPDATE iam.iam_group_member SET expires_at = now() - interval '1 minute'
		WHERE user_id='%s'`, userAlice)); err != nil {
		t.Fatalf("expire membership: %v", err)
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`UPDATE iam.iam_group_member SET expires_at = NULL WHERE user_id='%s'`, userAlice))
	})
	if d := check(t, userAlice, "teaching", "", "", "user.manage"); d.Allowed {
		t.Fatal("an expired group membership must not grant")
	}
}

func TestAuthzMatrixDisabledResource(t *testing.T) {
	ctx := context.Background()
	if _, err := testStore.SetResourceStatus(ctx, mustUUID(matrixDocY), "disabled", "test"); err != nil {
		t.Fatalf("disable resource: %v", err)
	}
	t.Cleanup(func() { _, _ = testStore.SetResourceStatus(ctx, mustUUID(matrixDocY), "active", "test") })
	if d := check(t, userAlice, matrixProjectPlatform, "document", matrixDocY, "task.approve"); d.Allowed {
		t.Fatal("a disabled resource must be denied")
	}
	// The parent is unaffected.
	if d := check(t, userAlice, matrixProjectPlatform, "project", matrixProjectX, "task.approve"); !d.Allowed {
		t.Fatalf("parent must stay allowed: %s", d.Reason)
	}
}

func TestAuthzMatrixSuperAdminScopedBinding(t *testing.T) {
	ctx := context.Background()
	// carol is a plain teacher on teaching; give her the super-admin role scoped
	// to project X on the project platform and prove it does not leak upwards.
	var superRole uuid.UUID
	if err := testStore.pool.QueryRow(ctx, `SELECT id FROM iam.iam_role WHERE platform_id=$1 AND is_super_admin LIMIT 1`,
		mustUUID(matrixProjectPlatformID)).Scan(&superRole); err != nil {
		// The seeded project platform has no super-admin role; create one.
		if err := testStore.pool.QueryRow(ctx, `INSERT INTO iam.iam_role(platform_id, code, name, description, is_super_admin)
			VALUES ($1,'super_admin','Platform super administrator','test',true) RETURNING id`,
			mustUUID(matrixProjectPlatformID)).Scan(&superRole); err != nil {
			t.Fatalf("create super role: %v", err)
		}
		t.Cleanup(func() {
			_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_role WHERE id='%s'`, superRole))
		})
	}
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: mustUUID(userCarol), PlatformID: mustUUID(matrixProjectPlatformID), RoleID: superRole,
		Scope: model.Scope{Type: "PROJECT", ID: ptrUUID(mustUUID(matrixProjectX))},
	}, "test"); err != nil {
		t.Fatalf("create super binding: %v", err)
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user_role_binding WHERE user_id='%s' AND role_id='%s'`,
			userCarol, superRole))
	})
	// Any action is allowed inside the scoped project…
	if d := check(t, userCarol, matrixProjectPlatform, "project", matrixProjectX, "anything.at.all"); !d.Allowed {
		t.Fatalf("scoped super admin should allow inside the scope: %s", d.Reason)
	}
	// …but an unscoped question (no resource) is not covered by a PROJECT scope.
	if d := check(t, userCarol, matrixProjectPlatform, "", "", "task.view"); d.Allowed {
		t.Fatal("a PROJECT-scoped super admin must not grant platform-wide")
	}
	// …and another project is outside the scope.
	if d := check(t, userCarol, matrixProjectPlatform, "project", uuid.NewString(), "task.view"); d.Allowed {
		t.Fatal("a PROJECT-scoped super admin must not grant another project")
	}
}

func TestAuthzMatrixOverlappingRolesAreDeduped(t *testing.T) {
	ctx := context.Background()
	// Two different roles that both carry task.view: the decision must list a
	// single source per binding, not one source per matching permission row.
	for _, role := range []string{"c3030303-0000-4000-8000-000000000002", matrixRoleProjectAdm} {
		if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
			UserID: mustUUID(userBob), PlatformID: mustUUID(matrixProjectPlatformID), RoleID: mustUUID(role),
			Scope: model.Scope{Type: "GLOBAL"},
		}, "test"); err != nil {
			t.Fatalf("binding %s: %v", role, err)
		}
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user_role_binding WHERE user_id='%s'`, userBob))
	})
	d := check(t, userBob, matrixProjectPlatform, "", "", "task.view")
	if !d.Allowed {
		t.Fatalf("overlapping roles must allow: %s", d.Reason)
	}
	seen := map[uuid.UUID]bool{}
	for _, src := range d.Sources {
		if seen[src.BindingID] {
			t.Fatalf("source %s listed twice", src.BindingID)
		}
		seen[src.BindingID] = true
	}
	// An exact duplicate binding is rejected by the schema.
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: mustUUID(userBob), PlatformID: mustUUID(matrixProjectPlatformID),
		RoleID: mustUUID(matrixRoleProjectAdm), Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err == nil {
		t.Fatal("an identical binding must be rejected as a conflict")
	}
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }
