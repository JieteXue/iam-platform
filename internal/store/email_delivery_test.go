package store

import (
	"context"
	"testing"
	"time"
)

func TestEmailDeliveryThrottle(t *testing.T) {
	ctx := context.Background()
	email := "throttle-test@example.edu"
	_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_email_delivery WHERE email=$1`, email)

	id, reason, err := testStore.ReserveEmailDelivery(ctx, email, "platform_invite", "s1", time.Minute, 0, 2)
	if err != nil || id == 0 || reason != "" {
		t.Fatalf("first reserve: id=%d reason=%q err=%v", id, reason, err)
	}
	if id2, reason2, _ := testStore.ReserveEmailDelivery(ctx, email, "platform_invite", "s1", time.Minute, 0, 2); id2 != 0 || reason2 != "min_interval" {
		t.Fatalf("same kind inside interval should be suppressed, got %d %q", id2, reason2)
	}
	if id3, reason3, _ := testStore.ReserveEmailDelivery(ctx, email, "account_approved", "s2", time.Minute, 0, 2); id3 == 0 || reason3 != "" {
		t.Fatalf("different kind should be allowed, got %d %q", id3, reason3)
	}
	if id4, reason4, _ := testStore.ReserveEmailDelivery(ctx, email, "other", "s3", time.Minute, 0, 2); id4 != 0 || reason4 != "daily_cap" {
		t.Fatalf("daily cap should suppress, got %d %q", id4, reason4)
	}
	if err := testStore.ReleaseEmailDelivery(ctx, id); err != nil {
		t.Fatalf("release: %v", err)
	}
	if id5, reason5, _ := testStore.ReserveEmailDelivery(ctx, email, "platform_invite", "s1", time.Minute, 0, 2); id5 == 0 || reason5 != "" {
		t.Fatalf("released reservation should allow retry, got %d %q", id5, reason5)
	}
}

func TestEmailDeliveryDedupesIdenticalSubject(t *testing.T) {
	ctx := context.Background()
	email := "throttle-dedupe@example.edu"
	_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_email_delivery WHERE email=$1`, email)
	if id, reason, err := testStore.ReserveEmailDelivery(ctx, email, "notice", "same", 0, time.Hour, 0); id == 0 || reason != "" || err != nil {
		t.Fatalf("first: %d %q %v", id, reason, err)
	}
	if id, reason, _ := testStore.ReserveEmailDelivery(ctx, email, "notice", "same", 0, time.Hour, 0); id != 0 || reason != "duplicate" {
		t.Fatalf("duplicate subject inside window should be suppressed, got %d %q", id, reason)
	}
	if id, reason, _ := testStore.ReserveEmailDelivery(ctx, email, "notice", "other", 0, time.Hour, 0); id == 0 || reason != "" {
		t.Fatalf("different subject should pass, got %d %q", id, reason)
	}
	_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_email_delivery WHERE email=$1`, email)
}
