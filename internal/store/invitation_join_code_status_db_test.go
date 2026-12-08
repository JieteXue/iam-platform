package store

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Invitations and join codes are only useful if activation can apply them.
// Deleted groups and disabled roles are skipped at activation, so creation must
// reject them instead of issuing a token that silently grants nothing.
func TestCreateInvitationRejectsInactiveTargets(t *testing.T) {
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	p := sweepPlatform(t, "invstatus-"+suffix)
	g, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "invstatus-g-" + suffix, Name: "invitation status group", GroupType: "PLATFORM", PlatformID: &p.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	role, err := testStore.CreateRole(ctx, p.ID, model.CreateRoleInput{Code: "invrole-" + suffix, Name: "invitation status role"}, "test")
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	invitations := func(email string) int {
		t.Helper()
		var n int
		if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_invitation WHERE email=$1`, email).Scan(&n); err != nil {
			t.Fatalf("count invitations: %v", err)
		}
		return n
	}

	// Active group and role: accepted (control case).
	if _, _, err := testStore.CreateInvitation(ctx, model.CreateInvitationInput{
		Email: "invstatus-ok-" + suffix + "@example.edu", PlatformID: p.ID,
		GroupIDs: []uuid.UUID{g.ID}, RoleIDs: []uuid.UUID{role.ID},
	}, "test"); err != nil {
		t.Fatalf("active target rejected: %v", err)
	}

	// Disabled group -> ErrValidation (422) and no row.
	if _, err := testStore.SetGroupStatus(ctx, g.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable group: %v", err)
	}
	disabledEmail := "invstatus-dis-" + suffix + "@example.edu"
	if _, _, err := testStore.CreateInvitation(ctx, model.CreateInvitationInput{
		Email: disabledEmail, PlatformID: p.ID, GroupIDs: []uuid.UUID{g.ID}, RoleIDs: []uuid.UUID{role.ID},
	}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("disabled group invitation err=%v, want ErrValidation", err)
	}
	if n := invitations(disabledEmail); n != 0 {
		t.Fatalf("disabled group invitation left %d row(s)", n)
	}

	// Soft-deleted group -> ErrNotFound and no row.
	if _, err := testStore.SetGroupStatus(ctx, g.ID, "active", "test"); err != nil {
		t.Fatalf("re-enable group: %v", err)
	}
	if err := testStore.DeleteGroup(ctx, g.ID, "test"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	deletedEmail := "invstatus-del-" + suffix + "@example.edu"
	if _, _, err := testStore.CreateInvitation(ctx, model.CreateInvitationInput{
		Email: deletedEmail, PlatformID: p.ID, GroupIDs: []uuid.UUID{g.ID}, RoleIDs: []uuid.UUID{role.ID},
	}, "test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted group invitation err=%v, want ErrNotFound", err)
	}
	if n := invitations(deletedEmail); n != 0 {
		t.Fatalf("deleted group invitation left %d row(s)", n)
	}

	// Disabled role -> ErrValidation and no row.
	g2, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "invstatus-g2-" + suffix, Name: "invitation status group 2", GroupType: "PLATFORM", PlatformID: &p.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group 2: %v", err)
	}
	if _, err := testStore.SetRoleStatus(ctx, role.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable role: %v", err)
	}
	roleEmail := "invstatus-role-" + suffix + "@example.edu"
	if _, _, err := testStore.CreateInvitation(ctx, model.CreateInvitationInput{
		Email: roleEmail, PlatformID: p.ID, GroupIDs: []uuid.UUID{g2.ID}, RoleIDs: []uuid.UUID{role.ID},
	}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("disabled role invitation err=%v, want ErrValidation", err)
	}
	if n := invitations(roleEmail); n != 0 {
		t.Fatalf("disabled role invitation left %d row(s)", n)
	}
}

func TestCreateJoinCodeRejectsInactiveTargets(t *testing.T) {
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	p := sweepPlatform(t, "jcstatus-"+suffix)
	g, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "jcstatus-g-" + suffix, Name: "joincode status group", GroupType: "PLATFORM", PlatformID: &p.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	role, err := testStore.CreateRole(ctx, p.ID, model.CreateRoleInput{Code: "jcrole-" + suffix, Name: "joincode status role"}, "test")
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	codes := func(name string) int {
		t.Helper()
		var n int
		if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_join_code WHERE name=$1`, name).Scan(&n); err != nil {
			t.Fatalf("count join codes: %v", err)
		}
		return n
	}

	// Active group and role: accepted (control case).
	if _, err := testStore.CreateJoinCode(ctx, p.ID, CreateJoinCodeInput{
		Name: "jcstatus-ok-" + suffix, DefaultRoleIDs: []uuid.UUID{role.ID}, GroupIDs: []uuid.UUID{g.ID},
	}, "test"); err != nil {
		t.Fatalf("active target rejected: %v", err)
	}

	// Disabled group -> ErrValidation and no row.
	if _, err := testStore.SetGroupStatus(ctx, g.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable group: %v", err)
	}
	disName := "jcstatus-dis-" + suffix
	if _, err := testStore.CreateJoinCode(ctx, p.ID, CreateJoinCodeInput{
		Name: disName, DefaultRoleIDs: []uuid.UUID{role.ID}, GroupIDs: []uuid.UUID{g.ID},
	}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("disabled group join code err=%v, want ErrValidation", err)
	}
	if n := codes(disName); n != 0 {
		t.Fatalf("disabled group join code left %d row(s)", n)
	}

	// Soft-deleted group -> ErrNotFound and no row.
	if _, err := testStore.SetGroupStatus(ctx, g.ID, "active", "test"); err != nil {
		t.Fatalf("re-enable group: %v", err)
	}
	if err := testStore.DeleteGroup(ctx, g.ID, "test"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	delName := "jcstatus-del-" + suffix
	if _, err := testStore.CreateJoinCode(ctx, p.ID, CreateJoinCodeInput{
		Name: delName, DefaultRoleIDs: []uuid.UUID{role.ID}, GroupIDs: []uuid.UUID{g.ID},
	}, "test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted group join code err=%v, want ErrNotFound", err)
	}
	if n := codes(delName); n != 0 {
		t.Fatalf("deleted group join code left %d row(s)", n)
	}

	// Disabled role -> ErrValidation and no row.
	if _, err := testStore.SetRoleStatus(ctx, role.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable role: %v", err)
	}
	roleName := "jcstatus-role-" + suffix
	if _, err := testStore.CreateJoinCode(ctx, p.ID, CreateJoinCodeInput{
		Name: roleName, DefaultRoleIDs: []uuid.UUID{role.ID},
	}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("disabled role join code err=%v, want ErrValidation", err)
	}
	if n := codes(roleName); n != 0 {
		t.Fatalf("disabled role join code left %d row(s)", n)
	}
}
