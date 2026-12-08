package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/JieteXue/iam-platform/internal/secretbox"
)

func testNotifyKey(t *testing.T) *secretbox.Key {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notify.key")
	if err := secretbox.GenerateKeyFile(path); err != nil {
		t.Fatalf("key: %v", err)
	}
	key, err := secretbox.LoadKeyFile(path)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	return key
}

func openMailStore(t *testing.T) *Store {
	t.Helper()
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
	st.SetNotifySecretKey(testNotifyKey(t))
	return st
}

func TestEmailQueueLifecycle(t *testing.T) {
	st := openMailStore(t)
	ctx := context.Background()
	to := "queue-" + time.Now().Format("150405.000000") + "@example.edu"

	id, err := st.EnqueueEmailJob(ctx, EmailJobInput{Kind: "platform_invite", To: to, Subject: "Hello", Body: "secret body"})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	// The body is sealed at rest.
	var stored []byte
	var status string
	if err := st.pool.QueryRow(ctx, `SELECT body_enc, status FROM iam.iam_email_job WHERE id=$1`, id).Scan(&stored, &status); err != nil {
		t.Fatalf("read row: %v", err)
	}
	if status != "pending" || string(stored) == "secret body" || !containsPrefix(string(stored), secretPrefix) {
		t.Fatalf("body not sealed: status=%s body=%q", status, stored)
	}

	jobs, err := st.ClaimEmailJobs(ctx, 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("claim: %v n=%d", err, len(jobs))
	}
	if jobs[0].Body != "secret body" || jobs[0].Attempts != 1 {
		t.Fatalf("claimed job: %+v", jobs[0])
	}

	// A failure schedules a retry instead of dropping it.
	if err := st.MarkEmailJobFailed(ctx, id, "smtp down", 0, 5); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	jobs, err = st.ClaimEmailJobs(ctx, 10)
	if err != nil || len(jobs) != 1 || jobs[0].Attempts != 2 {
		t.Fatalf("retry claim: %v n=%d", err, len(jobs))
	}
	if err := st.MarkEmailJobSent(ctx, id); err != nil {
		t.Fatalf("mark sent: %v", err)
	}
	var bodyNull bool
	if err := st.pool.QueryRow(ctx, `SELECT status='sent' AND body_enc IS NULL FROM iam.iam_email_job WHERE id=$1`, id).Scan(&bodyNull); err != nil || !bodyNull {
		t.Fatalf("sent row should clear the body: err=%v", err)
	}
}

func TestEmailQueueGivesUpAfterMaxAttempts(t *testing.T) {
	st := openMailStore(t)
	ctx := context.Background()
	to := "giveup-" + time.Now().Format("150405.000000") + "@example.edu"
	id, err := st.EnqueueEmailJob(ctx, EmailJobInput{Kind: "account_approved", To: to, Subject: "Hi", Body: "x"})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := st.ClaimEmailJobs(ctx, 10); err != nil {
			t.Fatalf("claim %d: %v", i, err)
		}
		if err := st.MarkEmailJobFailed(ctx, id, "still down", 0, 2); err != nil {
			t.Fatalf("fail %d: %v", i, err)
		}
	}
	var final string
	var bodyNull bool
	if err := st.pool.QueryRow(ctx, `SELECT status, body_enc IS NULL FROM iam.iam_email_job WHERE id=$1`, id).Scan(&final, &bodyNull); err != nil {
		t.Fatalf("read: %v", err)
	}
	if final != "failed" || !bodyNull {
		t.Fatalf("want failed with cleared body, got %s null=%v", final, bodyNull)
	}
	// A terminal job is no longer claimed.
	if jobs, _ := st.ClaimEmailJobs(ctx, 10); len(jobs) != 0 {
		t.Fatalf("failed job reclaimed: %d", len(jobs))
	}
}

func TestPurgeEmailJobs(t *testing.T) {
	st := openMailStore(t)
	ctx := context.Background()
	id, err := st.EnqueueEmailJob(ctx, EmailJobInput{Kind: "platform_invite", To: "purge@example.edu", Subject: "s", Body: "b"})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if _, err := st.ClaimEmailJobs(ctx, 1); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if err := st.MarkEmailJobSent(ctx, id); err != nil {
		t.Fatalf("sent: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE iam.iam_email_job SET created_at = now() - interval '40 days' WHERE id=$1`, id); err != nil {
		t.Fatalf("age: %v", err)
	}
	n, err := st.PurgeEmailJobsBefore(ctx, time.Now().Add(-30*24*time.Hour))
	if err != nil || n < 1 {
		t.Fatalf("purge: n=%d err=%v", n, err)
	}
}

func containsPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}
