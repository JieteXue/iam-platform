package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestSessionAPITokenLifecycle(t *testing.T) {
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
	// Own rows only: this test runs alongside the seeded authorization tests.
	suffix := uuid.NewString()[:8]
	u, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "pat-" + suffix, DisplayName: "PAT " + suffix, Email: "pat-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE iam.iam_user SET email_verified=true WHERE id=$1`, u.ID); err != nil {
		t.Fatalf("verify: %v", err)
	}

	token, secret, err := st.CreateAPIToken(ctx, u.ID, "laptop", 0, nil, []string{"*"}, nil, "test")
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	if len(secret) < 40 || token.Prefix == "" {
		t.Fatalf("secret looks wrong: %q prefix %q", secret, token.Prefix)
	}
	// Only the hash is stored.
	var stored int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_api_token WHERE secret_hash=$1 AND secret_hash<>$2`, hashAPIToken(secret), secret).Scan(&stored); err != nil {
		t.Fatalf("sanity: %v", err)
	}
	if stored != 1 {
		t.Fatalf("token should be stored as a hash")
	}

	got, _, err := st.ResolveAPIToken(ctx, secret)
	if err != nil || got.ID != u.ID || !got.EmailVerified {
		t.Fatalf("resolve: %+v %v", got, err)
	}

	// Expired tokens do not resolve.
	expired, expiredSecret, err := st.CreateAPIToken(ctx, u.ID, "old", -time.Hour, nil, []string{"*"}, nil, "test")
	if err != nil {
		t.Fatalf("create expired: %v", err)
	}
	_ = expired
	if _, err := st.pool.Exec(ctx, `UPDATE iam.iam_api_token SET expires_at=now()-interval '1 hour' WHERE secret_hash=$1`, hashAPIToken(expiredSecret)); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if _, _, err := st.ResolveAPIToken(ctx, expiredSecret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired token should not resolve: %v", err)
	}

	// Deleting removes the token for good: it stops resolving and leaves the list.
	t.Cleanup(func() {
		_ = st.Exec(context.Background(), `DELETE FROM iam.iam_user WHERE id='`+u.ID.String()+`'`)
	})
	if err := st.DeleteAPIToken(ctx, u.ID, token.ID, "test"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, _, err := st.ResolveAPIToken(ctx, secret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted token should not resolve: %v", err)
	}
	if list, err := st.ListAPITokens(ctx, u.ID); err != nil {
		t.Fatalf("list: %v", err)
	} else {
		for _, item := range list {
			if item.ID == token.ID {
				t.Fatalf("deleted token is still listed: %+v", item)
			}
		}
	}
	if err := st.DeleteAPIToken(ctx, u.ID, token.ID, "test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete should be not found: %v", err)
	}
}
