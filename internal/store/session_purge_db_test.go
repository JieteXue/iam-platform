package store

// Device rows are refreshed on authenticated calls at most once an hour per
// session, so retention can drop anything that has not been seen for a while
// without touching live sessions.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestDeleteSessionsOlderThan(t *testing.T) {
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	u, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "purgesess-" + suffix, DisplayName: "Purge " + suffix, Email: "purgesess-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	oldID := "purge-old-" + uuid.NewString()[:8]
	newID := "purge-new-" + uuid.NewString()[:8]
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.session_device WHERE session_id IN ($1,$2)`, oldID, newID)
	})

	if err := testStore.RecordSessionDevice(ctx, u.ID, newID, visUAChrome); err != nil {
		t.Fatalf("record fresh: %v", err)
	}
	// A row that has not reported in for 40 days.
	if _, err := testStore.pool.Exec(ctx,
		`INSERT INTO iam.session_device (session_id, user_id, user_agent, created_at, updated_at)
		 VALUES ($1, $2, $3, now() - interval '40 days', now() - interval '40 days')`,
		oldID, u.ID, visUAIPhone); err != nil {
		t.Fatalf("insert stale: %v", err)
	}

	n, err := testStore.DeleteSessionsOlderThan(ctx, time.Now().Add(-30*24*time.Hour))
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n != 1 {
		t.Fatalf("deleted = %d, want 1", n)
	}
	var oldLeft, newLeft int
	if err := testStore.pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE session_id=$1), count(*) FILTER (WHERE session_id=$2)
		 FROM iam.session_device`, oldID, newID).Scan(&oldLeft, &newLeft); err != nil {
		t.Fatalf("count: %v", err)
	}
	if oldLeft != 0 || newLeft != 1 {
		t.Fatalf("stale=%d fresh=%d, want 0/1", oldLeft, newLeft)
	}
	// Repeating the sweep is a no-op, not an error.
	if n, err := testStore.DeleteSessionsOlderThan(ctx, time.Now().Add(-30*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("second sweep: n=%d err=%v", n, err)
	}
}

// The refreshed-at stamp is throttled to once an hour: repeated calls in the
// same window must not rewrite updated_at, while an old row (or a changed
// User-Agent) must.
func TestRecordSessionDeviceThrottle(t *testing.T) {
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	u := sweepUser(t, "sessdev")
	sid := "sessdev-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.session_device WHERE session_id=$1`, sid)
	})
	stamp := func() time.Time {
		t.Helper()
		var ts time.Time
		if err := testStore.pool.QueryRow(ctx,
			`SELECT updated_at FROM iam.session_device WHERE session_id=$1`, sid).Scan(&ts); err != nil {
			t.Fatalf("read updated_at: %v", err)
		}
		return ts
	}
	setStamp := func(age string) {
		t.Helper()
		if _, err := testStore.pool.Exec(ctx,
			`UPDATE iam.session_device SET updated_at = now() - $2::interval WHERE session_id=$1`, sid, age); err != nil {
			t.Fatalf("age updated_at: %v", err)
		}
	}

	if err := testStore.RecordSessionDevice(ctx, u.ID, sid, visUAChrome); err != nil {
		t.Fatalf("first record: %v", err)
	}
	// Same UA inside the hour: no refresh.
	setStamp("10 minutes")
	recent := stamp()
	if err := testStore.RecordSessionDevice(ctx, u.ID, sid, visUAChrome); err != nil {
		t.Fatalf("repeat record: %v", err)
	}
	if got := stamp(); !got.Equal(recent) {
		t.Fatalf("updated_at moved for a repeat call within the hour: %s -> %s", recent, got)
	}
	// Same UA but older than an hour: refresh.
	setStamp("2 hours")
	stale := stamp()
	if err := testStore.RecordSessionDevice(ctx, u.ID, sid, visUAChrome); err != nil {
		t.Fatalf("stale record: %v", err)
	}
	if got := stamp(); !got.After(stale) || time.Since(got) > time.Minute {
		t.Fatalf("updated_at was not refreshed for a stale row: %s -> %s", stale, got)
	}
	// A changed UA refreshes even inside the hour.
	setStamp("10 minutes")
	beforeUA := stamp()
	if err := testStore.RecordSessionDevice(ctx, u.ID, sid, visUAIPhone); err != nil {
		t.Fatalf("UA change record: %v", err)
	}
	var ua string
	if err := testStore.pool.QueryRow(ctx,
		`SELECT user_agent FROM iam.session_device WHERE session_id=$1`, sid).Scan(&ua); err != nil {
		t.Fatalf("read user_agent: %v", err)
	}
	if ua != visUAIPhone || !stamp().After(beforeUA) {
		t.Fatalf("UA change did not refresh the row: ua=%q before=%s after=%s", ua, beforeUA, stamp())
	}
}
