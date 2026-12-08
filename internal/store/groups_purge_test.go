package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Soft-deleted groups keep a tombstone so their code can be reused; retention
// must be able to hard-delete those tombstones without touching live groups.
func TestPurgeDeletedGroupsBefore(t *testing.T) {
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

	mk := func(code string) model.Group {
		g, err := st.CreateGroup(ctx, model.CreateGroupInput{Code: code, Name: code, GroupType: "GLOBAL"}, "test")
		if err != nil {
			t.Fatalf("group %s: %v", code, err)
		}
		return g
	}
	suffix := uuid.NewString()[:8]
	dead := mk("purge-dead-" + suffix)
	live := mk("purge-live-" + suffix)
	if err := st.DeleteGroup(ctx, dead.ID, "test"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	// Cutoff in the future: every tombstone qualifies, nothing live does.
	future := time.Now().Add(time.Hour)
	n, err := st.CountDeletedGroupsBefore(ctx, future)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n < 1 {
		t.Fatalf("count = %d, want >= 1", n)
	}
	if _, err := st.PurgeDeletedGroupsBefore(ctx, future); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n, err := st.CountDeletedGroupsBefore(ctx, future); err != nil || n != 0 {
		t.Fatalf("after purge count = %d, err = %v", n, err)
	}
	// The live sibling must survive.
	if _, err := st.GetGroup(ctx, live.ID); err != nil {
		t.Fatalf("live group gone: %v", err)
	}
	// And the tombstoned code is reusable once the row is gone.
	if _, err := st.CreateGroup(ctx, model.CreateGroupInput{Code: "purge-dead-" + suffix, Name: "again", GroupType: "GLOBAL"}, "test"); err != nil {
		t.Fatalf("reuse code: %v", err)
	}
}
