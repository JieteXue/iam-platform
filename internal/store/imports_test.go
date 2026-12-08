package store

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestGroupImportPaginationAndRoster(t *testing.T) {
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	results, err := testStore.ImportGroups(ctx, []model.ImportGroupInput{
		{Code: "imp-a-" + suffix, Name: "Import A", GroupType: "GLOBAL"},
		{Code: "imp-b-" + suffix, Name: "Import B", GroupType: "GLOBAL"},
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Status != "created" || results[1].ID == nil {
		t.Fatalf("unexpected group import: %+v", results)
	}
	groups, total, err := testStore.ListGroups(ctx, "GLOBAL", nil, suffix, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(groups) != 1 {
		t.Fatalf("unexpected pagination: total=%d items=%d", total, len(groups))
	}

	groupID := *results[0].ID
	members, err := testStore.ImportGroupMembers(ctx, groupID, []model.ImportMemberEntry{
		{Username: "alice"}, {Email: "bob@example.edu"},
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 2 || members[0].Status != "added" || members[1].Status != "added" {
		t.Fatalf("unexpected member import: %+v", members)
	}
	list, memberTotal, err := testStore.ListGroupMembers(ctx, groupID, "alice", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if memberTotal != 1 || len(list) != 1 || list[0].Username != "alice" {
		t.Fatalf("unexpected member search: total=%d %+v", memberTotal, list)
	}
}
