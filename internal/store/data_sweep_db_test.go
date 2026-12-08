package store

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JieteXue/iam-platform/internal/model"
)

// sweepGroup creates an active global group with a unique code.
func sweepGroup(t *testing.T, prefix string) model.Group {
	t.Helper()
	g, err := testStore.CreateGroup(context.Background(), model.CreateGroupInput{
		Code: prefix + "-" + uuid.NewString()[:8], Name: prefix + " sweep", GroupType: "GLOBAL",
	}, "test")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	return g
}

func sweepUser(t *testing.T, prefix string) model.User {
	t.Helper()
	suffix := uuid.NewString()[:8]
	u, err := testStore.CreateUser(context.Background(), model.CreateUserInput{
		Username: prefix + "-" + suffix, DisplayName: prefix + " sweep", Email: prefix + "-" + suffix + "@sweep.example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func sweepPlatform(t *testing.T, prefix string) model.Platform {
	t.Helper()
	owner := sweepUser(t, prefix+"owner")
	p, err := testStore.CreatePlatform(context.Background(), model.CreatePlatformInput{
		Code: prefix + "-" + uuid.NewString()[:8], Name: prefix + " sweep", OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	return p
}

// A soft-deleted group must not silently accept new members: the old guard ran
// a SELECT through Exec, which sees zero rows as success.
func TestAddGroupMemberRejectsDeletedGroup(t *testing.T) {
	ctx := context.Background()
	g := sweepGroup(t, "sweepdel")
	u := sweepUser(t, "sweepdel")
	if err := testStore.DeleteGroup(ctx, g.ID, "test"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, g.ID, u.ID, nil, "test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("adding a member to a deleted group: err=%v, want ErrNotFound", err)
	}
	var n int
	if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group_member WHERE group_id=$1`, g.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("deleted group gained %d member rows", n)
	}
}

func TestAddGroupMemberRejectsDisabledGroup(t *testing.T) {
	ctx := context.Background()
	g := sweepGroup(t, "sweepdis")
	u := sweepUser(t, "sweepdis")
	if _, err := testStore.SetGroupStatus(ctx, g.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable group: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, g.ID, u.ID, nil, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("adding a member to a disabled group: err=%v, want ErrValidation", err)
	}
}

// The legacy ListUserGroups query must not report disabled groups; the paged
// endpoint already filters them, and the two lists disagreed.
func TestListUserGroupsExcludesInactive(t *testing.T) {
	ctx := context.Background()
	g := sweepGroup(t, "sweepghost")
	u := sweepUser(t, "sweepghost")
	if _, err := testStore.AddGroupMember(ctx, g.ID, u.ID, nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if _, err := testStore.SetGroupStatus(ctx, g.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable group: %v", err)
	}
	groups, err := testStore.ListUserGroups(ctx, u.ID)
	if err != nil {
		t.Fatalf("list user groups: %v", err)
	}
	for _, got := range groups {
		if got.ID == g.ID {
			t.Fatalf("inactive group %s still listed for user", g.Code)
		}
	}
}

// DuplicateGroup must not copy disabled membership tombstones as active rows,
// and must refuse a source from another platform even when called below the API.
func TestDuplicateGroupSkipsDisabledMembers(t *testing.T) {
	ctx := context.Background()
	p := sweepPlatform(t, "sweepdup")
	g, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "sweepdup-" + uuid.NewString()[:8], Name: "dup source", GroupType: "PLATFORM", PlatformID: &p.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create platform group: %v", err)
	}
	active := sweepUser(t, "sweepdupa")
	gone := sweepUser(t, "sweepdupb")
	if _, err := testStore.AddGroupMember(ctx, g.ID, active.ID, nil, "test"); err != nil {
		t.Fatalf("add active: %v", err)
	}
	if _, err := testStore.AddGroupMember(ctx, g.ID, gone.ID, nil, "test"); err != nil {
		t.Fatalf("add gone: %v", err)
	}
	if _, err := testStore.pool.Exec(ctx, `UPDATE iam.iam_group_member SET status='disabled' WHERE group_id=$1 AND user_id=$2`, g.ID, gone.ID); err != nil {
		t.Fatal(err)
	}
	dup, err := testStore.DuplicateGroup(ctx, p.ID, g.ID, g.Code+"-copy", g.Name+" copy", "test")
	if err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	var dups int
	if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group_member WHERE group_id=$1 AND user_id=$2`, dup.ID, gone.ID).Scan(&dups); err != nil {
		t.Fatal(err)
	}
	if dups != 0 {
		t.Fatalf("duplicate resurrected a disabled member")
	}
	var kept int
	if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group_member WHERE group_id=$1 AND user_id=$2`, dup.ID, active.ID).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 1 {
		t.Fatalf("duplicate lost the active member")
	}
	// Another platform must not be able to pull this group across.
	other := sweepPlatform(t, "sweepdupx")
	if _, err := testStore.DuplicateGroup(ctx, other.ID, g.ID, g.Code+"-x", "copy", "test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-platform duplicate: err=%v, want ErrNotFound", err)
	}
}

// A join-code grant must not resurrect membership of a group deleted after the
// code was issued, and must not grant a role disabled since.
func TestApplyJoinGrantSkipsDeadGroupsAndRoles(t *testing.T) {
	ctx := context.Background()
	p := sweepPlatform(t, "sweepjoin")
	u := sweepUser(t, "sweepjoin")
	g, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "sweepjoin-" + uuid.NewString()[:8], Name: "join group", GroupType: "PLATFORM", PlatformID: &p.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	role, err := testStore.CreateRole(ctx, p.ID, model.CreateRoleInput{Code: "jr", Name: "JR"}, "test")
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if err := testStore.DeleteGroup(ctx, g.ID, "test"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	if _, err := testStore.SetRoleStatus(ctx, role.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable role: %v", err)
	}
	err = testStore.withTx(ctx, func(tx pgx.Tx) error {
		return applyJoinGrant(ctx, tx, u.ID, []uuid.UUID{role.ID}, []uuid.UUID{g.ID})
	})
	if err != nil {
		t.Fatalf("applyJoinGrant: %v", err)
	}
	var members, bindings int
	if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_group_member WHERE user_id=$1`, u.ID).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_user_role_binding WHERE user_id=$1`, u.ID).Scan(&bindings); err != nil {
		t.Fatal(err)
	}
	if members != 0 || bindings != 0 {
		t.Fatalf("dead group/role still granted: members=%d bindings=%d", members, bindings)
	}
}

func TestCreateUserBindingRejectsDisabledPlatform(t *testing.T) {
	ctx := context.Background()
	p := sweepPlatform(t, "sweepub")
	u := sweepUser(t, "sweepub")
	role, err := testStore.CreateRole(ctx, p.ID, model.CreateRoleInput{Code: "ub", Name: "UB"}, "test")
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if _, err := testStore.SetPlatformStatus(ctx, p.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable platform: %v", err)
	}
	t.Cleanup(func() { _, _ = testStore.SetPlatformStatus(context.Background(), p.ID, "active", "test") })
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: u.ID, PlatformID: p.ID, RoleID: role.ID,
	}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("binding on a disabled platform: err=%v, want ErrValidation", err)
	}
}

func TestSweepIndexesExist(t *testing.T) {
	ctx := context.Background()
	for _, idx := range []string{
		"idx_iam_audit_platform", "idx_iam_outbox_status_id", "idx_iam_session_device_updated",
	} {
		var exists bool
		if err := testStore.pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM pg_indexes WHERE schemaname='iam' AND indexname=$1)`, idx).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("index %s missing after migration", idx)
		}
	}
}

// Pagination must not repeat or drop rows when sort keys tie.
func TestListUsersPaginationStableOnTies(t *testing.T) {
	ctx := context.Background()
	prefix := "sweeptie-" + uuid.NewString()[:8]
	var ids []uuid.UUID
	for i := 0; i < 3; i++ {
		u := sweepUser(t, prefix)
		ids = append(ids, u.ID)
	}
	if _, err := testStore.pool.Exec(ctx, `UPDATE iam.iam_user SET created_at='2026-01-01T00:00:00Z' WHERE id = ANY($1)`, ids); err != nil {
		t.Fatal(err)
	}
	seen := map[uuid.UUID]bool{}
	for offset := 0; offset < 6; offset += 2 {
		page, _, err := testStore.ListUsers(ctx, prefix, "", 2, offset)
		if err != nil {
			t.Fatalf("list page %d: %v", offset, err)
		}
		for _, u := range page {
			if seen[u.ID] {
				t.Fatalf("user %s repeated across pages", u.Username)
			}
			seen[u.ID] = true
		}
	}
	if len(seen) != 3 {
		t.Fatalf("saw %d of 3 users across pages", len(seen))
	}
}

func TestCreateRoleRejectsDisabledPlatform(t *testing.T) {
	ctx := context.Background()
	p := sweepPlatform(t, "sweeproledis")
	if _, err := testStore.SetPlatformStatus(ctx, p.ID, "disabled", "test"); err != nil {
		t.Fatalf("disable platform: %v", err)
	}
	t.Cleanup(func() { _, _ = testStore.SetPlatformStatus(context.Background(), p.ID, "active", "test") })
	if _, err := testStore.CreateRole(ctx, p.ID, model.CreateRoleInput{Code: "ghost", Name: "Ghost"}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("creating a role on a disabled platform: err=%v, want ErrValidation", err)
	}
}
