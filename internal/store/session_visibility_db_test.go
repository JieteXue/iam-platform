package store

// Device rows behind /me/sessions: one row per Keycloak session, an opaque
// column set (no e-mail, no IP), and cascade cleanup when the account goes.

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

const (
	visUAChrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
	visUAIPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"
)

func TestSessionVisibilityDeviceRows(t *testing.T) {
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	alice := uuid.MustParse(userAlice)

	sid := "vis-" + uuid.NewString()[:8]
	other := "vis-" + uuid.NewString()[:8]
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.session_device WHERE session_id IN ($1,$2)`, sid, other)
	})

	count := func(sessionID string) (rows int, ua string) {
		t.Helper()
		if err := testStore.pool.QueryRow(ctx,
			`SELECT count(*), COALESCE(max(user_agent),'') FROM iam.session_device WHERE session_id=$1`, sessionID,
		).Scan(&rows, &ua); err != nil {
			t.Fatalf("count %s: %v", sessionID, err)
		}
		return rows, ua
	}

	// First authenticated call writes the row; a repeat with the same UA is a
	// no-op (one row, not a duplicate).
	if err := testStore.RecordSessionDevice(ctx, alice, sid, visUAChrome); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := testStore.RecordSessionDevice(ctx, alice, sid, visUAChrome); err != nil {
		t.Fatalf("record again: %v", err)
	}
	if rows, ua := count(sid); rows != 1 || ua != visUAChrome {
		t.Fatalf("same UA must stay one row: rows=%d ua=%q", rows, ua)
	}

	// A different UA on the same session updates the row: a Keycloak session is
	// one device, so the latest report wins rather than growing the list.
	if err := testStore.RecordSessionDevice(ctx, alice, sid, visUAIPhone); err != nil {
		t.Fatalf("record new UA: %v", err)
	}
	if rows, ua := count(sid); rows != 1 || ua != visUAIPhone {
		t.Fatalf("new UA must update in place: rows=%d ua=%q", rows, ua)
	}

	// A different session of the same person is its own row.
	if err := testStore.RecordSessionDevice(ctx, alice, other, visUAChrome); err != nil {
		t.Fatalf("record other: %v", err)
	}
	if rows, _ := count(other); rows != 1 {
		t.Fatalf("second session must be its own row, got %d", rows)
	}

	got, err := testStore.SessionDevices(ctx, []string{sid, other, "vis-missing"})
	if err != nil {
		t.Fatalf("SessionDevices: %v", err)
	}
	if len(got) != 2 || got[sid] != visUAIPhone || got[other] != visUAChrome {
		t.Fatalf("SessionDevices: %+v", got)
	}
	if empty, err := testStore.SessionDevices(ctx, nil); err != nil || len(empty) != 0 {
		t.Fatalf("empty lookup: %v %+v", err, empty)
	}

	// The row carries only opaque fields: no e-mail, no IP, no display name.
	rows, err := testStore.pool.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema='iam' AND table_name='session_device' ORDER BY ordinal_position`)
	if err != nil {
		t.Fatalf("columns: %v", err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		cols = append(cols, c)
	}
	sort.Strings(cols)
	want := []string{"created_at", "session_id", "updated_at", "user_agent", "user_id"}
	if strings.Join(cols, ",") != strings.Join(want, ",") {
		t.Fatalf("session_device columns changed: %v (want %v)", cols, want)
	}

	// Deleting the account removes its device rows with it.
	suffix := uuid.NewString()[:8]
	u, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "vis-" + suffix, DisplayName: "Vis " + suffix, Email: "vis-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	throwaway := "vis-" + uuid.NewString()[:8]
	if err := testStore.RecordSessionDevice(ctx, u.ID, throwaway, visUAChrome); err != nil {
		t.Fatalf("record throwaway: %v", err)
	}
	if _, err := testStore.pool.Exec(ctx, `DELETE FROM iam.iam_user WHERE id=$1`, u.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if rows, _ := count(throwaway); rows != 0 {
		t.Fatalf("device row must cascade with the user, still have %d", rows)
	}
}
