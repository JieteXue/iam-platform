package store

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestPlatformSuperAdmin(t *testing.T) {
	ctx := context.Background()
	if _, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "no-owner-" + uuid.NewString()[:8], Name: "No Owner",
	}, "test"); err == nil {
		t.Fatal("expected platform without owner to be rejected")
	}
	owner := mustUUID(userAlice)
	platform, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "pa-" + uuid.NewString()[:8], Name: "Platform Admin Test", OwnerUserIDs: []uuid.UUID{owner},
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if platform.SuperAdminRoleID == nil {
		t.Fatal("platform did not get a super admin role")
	}
	roles, err := testStore.ListRoles(ctx, platform.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, role := range roles {
		if role.IsSuperAdmin && role.Code == "super_admin" {
			found = true
		}
	}
	if !found {
		t.Fatalf("super_admin role missing: %+v", roles)
	}
	// The owner is bound directly and can exercise platform actions, including
	// permissions that have not been explicitly defined yet.
	d, err := testStore.Check(ctx, model.CheckRequest{
		UserID: owner, Platform: platform.Code, Action: "anything.undefined",
		Resource: model.CheckResource{Type: "", ID: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Allowed || len(d.Sources) == 0 || d.Sources[0].RoleCode != "super_admin" {
		t.Fatalf("super admin should be allowed: %+v", d)
	}
	owners, err := testStore.ListPlatformOwners(ctx, platform.ID)
	if err != nil || len(owners) != 1 {
		t.Fatalf("expected exactly one owner: %+v %v", owners, err)
	}
	if err := testStore.RemovePlatformOwner(ctx, platform.ID, owner, "test"); err == nil {
		t.Fatal("removing the last owner must be rejected")
	}
	bob := mustUUID(userBob)
	if _, err := testStore.AddPlatformOwner(ctx, platform.ID, bob, "test"); err != nil {
		t.Fatal(err)
	}
	// The primary owner (the first one) cannot simply be dropped: it has to
	// hand the role over, which demotes it to an ordinary administrator.
	if err := testStore.RemovePlatformOwner(ctx, platform.ID, owner, "test"); err == nil {
		t.Fatal("the primary owner must hand over before being removed")
	}
	if _, err := testStore.TransferPlatformPrimaryOwner(ctx, platform.ID, owner, bob, "test"); err != nil {
		t.Fatalf("hand over: %v", err)
	}
	if err := testStore.RemovePlatformOwner(ctx, platform.ID, owner, "test"); err != nil {
		t.Fatalf("after hand-over the previous primary owner is a plain admin: %v", err)
	}
	owners, _ = testStore.ListPlatformOwners(ctx, platform.ID)
	if len(owners) != 1 || owners[0].UserID != bob || !owners[0].Primary {
		t.Fatalf("unexpected remaining owners: %+v", owners)
	}
}
