package store

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestAuditPIIBackfill covers the one-off rewrite of audit rows written before
// addresses were masked: dry-run must not write, the first apply must mask
// every clear-text address, and a second apply must be a no-op.
func TestAuditPIIBackfill(t *testing.T) {
	ctx := context.Background()
	actor := "PIIBACKFILL-" + uuid.NewString()[:8]
	t.Cleanup(func() {
		if _, err := testStore.pool.Exec(context.Background(),
			`DELETE FROM iam.iam_audit_log WHERE actor=$1`, actor); err != nil {
			t.Errorf("cleanup audit rows: %v", err)
		}
	})

	// Normalise whatever earlier runs of this package left behind so the counts
	// below describe only the rows created here.
	if _, _, err := testStore.MaskAuditEmails(ctx, false); err != nil {
		t.Fatalf("pre-normalise: %v", err)
	}

	insert := func(detail string) int64 {
		t.Helper()
		var id int64
		err := testStore.pool.QueryRow(ctx, `INSERT INTO iam.iam_audit_log(actor, action, subject_type, detail)
			VALUES ($1,'PII_BACKFILL_TEST','TEST',$2::jsonb) RETURNING id`, actor, detail).Scan(&id)
		if err != nil {
			t.Fatalf("insert audit row: %v", err)
		}
		return id
	}
	emailID := insert(`{"email":"jiete.xue@example.edu"}`)
	fromID := insert(`{"from":"alice@example.edu"}`)
	toID := insert(`{"to":"bob@example.edu, carol@example.edu"}`)

	detailOf := func(id int64) string {
		t.Helper()
		var raw string
		if err := testStore.pool.QueryRow(ctx,
			`SELECT detail::text FROM iam.iam_audit_log WHERE id=$1`, id).Scan(&raw); err != nil {
			t.Fatalf("read audit row %d: %v", id, err)
		}
		return raw
	}

	// dry run reports the work without touching the rows.
	if scanned, masked, err := testStore.MaskAuditEmails(ctx, true); err != nil {
		t.Fatalf("dry run: %v", err)
	} else {
		if scanned < 3 {
			t.Errorf("dry run scanned=%d, want at least 3", scanned)
		}
		if masked != 3 {
			t.Errorf("dry run masked=%d, want 3", masked)
		}
	}
	if d := detailOf(emailID); !strings.Contains(d, "jiete.xue@example.edu") {
		t.Errorf("dry run modified row: %s", d)
	}

	// first apply masks all three.
	scanned, masked, err := testStore.MaskAuditEmails(ctx, false)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if scanned < 3 || masked != 3 {
		t.Errorf("apply scanned=%d masked=%d, want scanned>=3 masked=3", scanned, masked)
	}
	wantMasked := []struct {
		id    int64
		plain string
		mask  string
	}{
		{emailID, "jiete.xue@example.edu", "j***@example.edu"},
		{fromID, "alice@example.edu", "a***@example.edu"},
		{toID, "bob@example.edu", "b***@example.edu"},
		{toID, "carol@example.edu", "c***@example.edu"},
	}
	for _, w := range wantMasked {
		d := detailOf(w.id)
		if strings.Contains(d, w.plain) {
			t.Errorf("row %d still carries %q: %s", w.id, w.plain, d)
		}
		if !strings.Contains(d, w.mask) {
			t.Errorf("row %d lacks masked form %q: %s", w.id, w.mask, d)
		}
	}

	// second apply is a no-op.
	if _, masked, err := testStore.MaskAuditEmails(ctx, false); err != nil {
		t.Fatalf("second apply: %v", err)
	} else if masked != 0 {
		t.Errorf("second apply masked=%d, want 0", masked)
	}
	if d := detailOf(emailID); !strings.Contains(d, "j***@example.edu") {
		t.Errorf("second apply changed the row: %s", d)
	}
}
