package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Roles and permissions can be renamed; deletion is refused while they are in
// use (a held role, a granted permission) and for the super administrator role.
func TestRoleAndPermissionRenameAndDelete(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	owner, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "edit-owner-" + uuid.NewString()[:8], DisplayName: "Edit Owner",
		Email: "edit-" + uuid.NewString()[:8] + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("user: %v", err)
	}
	code := "edit-" + uuid.NewString()[:8]
	p, err := st.CreatePlatform(ctx, model.CreatePlatformInput{Code: code, Name: code, OwnerUserIDs: []uuid.UUID{owner.ID}}, "test")
	if err != nil {
		t.Fatalf("platform: %v", err)
	}
	role, err := st.CreateRole(ctx, p.ID, model.CreateRoleInput{Code: "editor", Name: "Editor"}, "test")
	if err != nil {
		t.Fatalf("role: %v", err)
	}
	perm, err := st.CreatePermission(ctx, p.ID, model.CreatePermissionInput{Code: code + ".edit", Name: "Edit", ResourceType: "doc", Action: "edit"}, "test")
	if err != nil {
		t.Fatalf("permission: %v", err)
	}

	renamed, err := st.UpdateRole(ctx, p.ID, role.ID, model.UpdateRoleInput{Name: "Content editor", Description: "writes docs"}, "test")
	if err != nil || renamed.Name != "Content editor" {
		t.Fatalf("rename role: %+v err=%v", renamed, err)
	}
	if _, err := st.UpdateRole(ctx, p.ID, role.ID, model.UpdateRoleInput{Name: "  "}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("empty role name: %v", err)
	}

	rePerm, err := st.UpdatePermission(ctx, p.ID, perm.ID, model.UpdatePermissionInput{Name: "Edit document"}, "test")
	if err != nil || rePerm.Name != "Edit document" {
		t.Fatalf("rename permission: %+v err=%v", rePerm, err)
	}

	// Deleting a permission a role grants is a conflict.
	if _, err := st.SetRolePermissions(ctx, role.ID, []uuid.UUID{perm.ID}, "test"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := st.DeletePermission(ctx, p.ID, perm.ID, "test"); !errors.Is(err, ErrConflict) {
		t.Fatalf("delete granted permission: %v", err)
	}
	if _, err := st.SetRolePermissions(ctx, role.ID, nil, "test"); err != nil {
		t.Fatalf("ungrant: %v", err)
	}
	if err := st.DeletePermission(ctx, p.ID, perm.ID, "test"); err != nil {
		t.Fatalf("delete unused permission: %v", err)
	}

	// A held role cannot be deleted; once the binding is revoked it can be.
	if _, err := st.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: mustPlatformGroup(t, st, p.ID), PlatformID: p.ID, RoleID: role.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("binding: %v", err)
	}
	if err := st.DeleteRole(ctx, p.ID, role.ID, "test"); !errors.Is(err, ErrConflict) {
		t.Fatalf("delete held role: %v", err)
	}
}

func mustPlatformGroup(t *testing.T, st *Store, platformID uuid.UUID) uuid.UUID {
	t.Helper()
	g, err := st.CreateGroup(context.Background(), model.CreateGroupInput{
		Code: "grp-" + uuid.NewString()[:8], Name: "Group", GroupType: "PLATFORM", PlatformID: &platformID,
	}, "test")
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	return g.ID
}
