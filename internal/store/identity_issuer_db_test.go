package store

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestRewriteIdentityIssuer(t *testing.T) {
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
	oldIssuer := "https://old.example.edu/auth/realms/main"
	newIssuer := "https://new.example.edu/auth/realms/main"
	subject := "kc-" + suffix
	u, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "issuer-" + suffix, DisplayName: "Issuer " + suffix, Email: "issuer-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := st.CreateIdentity(ctx, u.ID, oldIssuer, subject, "keycloak", "test"); err != nil {
		t.Fatalf("create identity: %v", err)
	}

	moved, left, err := st.RewriteIdentityIssuer(ctx, oldIssuer, newIssuer)
	if err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if moved < 1 {
		t.Fatalf("moved = %d, want at least the row created above", moved)
	}
	if _, err := st.GetUserByIdentity(ctx, newIssuer, subject); err != nil {
		t.Fatalf("identity not reachable under the new issuer: %v", err)
	}
	if _, err := st.GetUserByIdentity(ctx, oldIssuer, subject); err == nil {
		t.Fatal("identity still resolvable under the old issuer")
	}
	if left != 0 {
		t.Fatalf("rows still on the old issuer: %d", left)
	}

	// A second run is a no-op rather than an error.
	if moved2, _, err := st.RewriteIdentityIssuer(ctx, oldIssuer, newIssuer); err != nil || moved2 != 0 {
		t.Fatalf("second run: moved=%d err=%v", moved2, err)
	}
}
