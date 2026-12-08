package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Groups live in one platform and nest freely; the hierarchy must refuse a
// cycle, a parent from another platform and a disabled parent — as validation
// errors (422), not as SQL failures.
func TestGroupMoveAndParentValidation(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	suffix := uuid.NewString()[:8]
	owner, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "mv-owner-" + suffix, DisplayName: "Move Owner", Email: "mv-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	mk := func(code string) *uuid.UUID {
		p, err := st.CreatePlatform(ctx, model.CreatePlatformInput{Code: code, Name: code, OwnerUserIDs: []uuid.UUID{owner.ID}}, "test")
		if err != nil {
			t.Fatalf("platform %s: %v", code, err)
		}
		return &p.ID
	}
	platformA := mk("mv-a-" + suffix)
	platformB := mk("mv-b-" + suffix)

	newGroup := func(platformID *uuid.UUID, code string, parent *uuid.UUID) model.Group {
		g, err := st.CreateGroup(ctx, model.CreateGroupInput{
			Code: code, Name: code, GroupType: "PLATFORM", PlatformID: platformID, ParentGroupID: parent,
		}, "test")
		if err != nil {
			t.Fatalf("create %s: %v", code, err)
		}
		return g
	}

	parent := newGroup(platformA, "parent-"+suffix, nil)
	child := newGroup(platformA, "child-"+suffix, &parent.ID)
	other := newGroup(platformB, "other-"+suffix, nil)

	// A group cannot become a child of its own descendant.
	_, err = st.MoveGroup(ctx, *platformA, parent.ID, &child.ID, "test")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("cycle must be a validation error, got %v", err)
	}
	// A parent from another platform is refused.
	_, err = st.MoveGroup(ctx, *platformA, child.ID, &other.ID, "test")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("cross-platform parent must be refused, got %v", err)
	}
	// Moving to the root works and keeps the subtree intact.
	moved, err := st.MoveGroup(ctx, *platformA, parent.ID, nil, "test")
	if err != nil || moved.ParentGroupID != nil {
		t.Fatalf("move to root: %+v %v", moved, err)
	}
	// A new group may not be created under another platform's group.
	_, err = st.CreateGroup(ctx, model.CreateGroupInput{
		Code: "bad-" + suffix, Name: "bad", GroupType: "PLATFORM", PlatformID: platformA, ParentGroupID: &other.ID,
	}, "test")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("creating under a foreign parent must be refused, got %v", err)
	}
	// Nested move keeps the child attached.
	if _, err := st.MoveGroup(ctx, *platformA, parent.ID, &parent.ID, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("self-parent must be refused, got %v", err)
	}
	again, err := st.GetGroup(ctx, child.ID)
	if err != nil || again.ParentGroupID == nil || *again.ParentGroupID != parent.ID {
		t.Fatalf("child lost its parent: %+v %v", again, err)
	}

	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_group WHERE platform_id IN ($1,$2)`, *platformA, *platformB)
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_platform WHERE id IN ($1,$2)`, *platformA, *platformB)
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_user WHERE id=$1`, owner.ID)
	})
}

// Duplicating a group copies people and bindings but stays in the same place.
func TestDuplicateGroupCopiesMembersAndBindings(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	suffix := uuid.NewString()[:8]
	owner, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "dup-owner-" + suffix, DisplayName: "Dup Owner", Email: "dup-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	platform, err := st.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "dup-" + suffix, Name: "Dup", OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("platform: %v", err)
	}
	parent, err := st.CreateGroup(ctx, model.CreateGroupInput{
		Code: "parent-" + suffix, Name: "Parent", GroupType: "PLATFORM", PlatformID: &platform.ID,
	}, "test")
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	src, err := st.CreateGroup(ctx, model.CreateGroupInput{
		Code: "src-" + suffix, Name: "Source", GroupType: "PLATFORM", PlatformID: &platform.ID, ParentGroupID: &parent.ID,
	}, "test")
	if err != nil {
		t.Fatalf("source: %v", err)
	}
	if _, err := st.AddGroupMember(ctx, src.ID, owner.ID, nil, "test"); err != nil {
		t.Fatalf("member: %v", err)
	}
	role, err := st.CreateRole(ctx, platform.ID, model.CreateRoleInput{Code: "viewer-" + suffix, Name: "Viewer"}, "test")
	if err != nil {
		t.Fatalf("role: %v", err)
	}
	if _, err := st.CreateGroupBinding(ctx, model.CreateGroupBindingInput{
		GroupID: src.ID, PlatformID: platform.ID, RoleID: role.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); err != nil {
		t.Fatalf("binding: %v", err)
	}

	copy, err := st.DuplicateGroup(ctx, platform.ID, src.ID, "copy-"+suffix, "Copy", "test")
	if err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	if copy.ParentGroupID == nil || *copy.ParentGroupID != parent.ID {
		t.Fatalf("copy lost its parent: %+v", copy)
	}
	members, total, err := st.ListGroupMembers(ctx, copy.ID, "", 50, 0)
	if err != nil || total != 1 || len(members) != 1 {
		t.Fatalf("members not copied: %+v %v", members, err)
	}
	bindings, err := st.ListGroupBindings(ctx, nil, &platform.ID)
	if err != nil {
		t.Fatalf("bindings: %v", err)
	}
	copied := 0
	for _, b := range bindings {
		if b.GroupID == copy.ID && b.RoleID == role.ID && b.Status == "active" {
			copied++
		}
	}
	if copied != 1 {
		t.Fatalf("binding not copied: %+v", bindings)
	}
	if _, err := st.DuplicateGroup(ctx, platform.ID, src.ID, "copy-"+suffix, "Copy again", "test"); err == nil {
		t.Fatal("duplicating into an existing code must fail")
	}

	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_group WHERE platform_id=$1`, platform.ID)
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_platform WHERE id=$1`, platform.ID)
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_user WHERE id=$1`, owner.ID)
	})
}
