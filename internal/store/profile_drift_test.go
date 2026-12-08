package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestProfileDriftListing(t *testing.T) {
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

	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1e12)
	issuer := "https://drift.test/realms/" + suffix
	otherIssuer := "https://other.test/realms/" + suffix
	actor := "test"

	active, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "drift-a-" + suffix, DisplayName: "Jiete Xue",
		Email: "drift-a-" + suffix + "@example.edu", EmployeeID: "E" + suffix,
		Issuer: issuer, Subject: "sub-a-" + suffix,
	}, actor)
	if err != nil {
		t.Fatalf("create active: %v", err)
	}
	disabled, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "drift-d-" + suffix, DisplayName: "Disabled Person",
		Email:  "drift-d-" + suffix + "@example.edu",
		Issuer: issuer, Subject: "sub-d-" + suffix,
	}, actor)
	if err != nil {
		t.Fatalf("create disabled: %v", err)
	}
	foreign, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "drift-f-" + suffix, DisplayName: "Other Issuer",
		Email:  "drift-f-" + suffix + "@example.edu",
		Issuer: otherIssuer, Subject: "sub-f-" + suffix,
	}, actor)
	if err != nil {
		t.Fatalf("create foreign: %v", err)
	}
	t.Cleanup(func() {
		for _, id := range []uuid.UUID{active.ID, disabled.ID, foreign.ID} {
			_, _ = st.pool.Exec(context.Background(), `DELETE FROM iam.iam_user WHERE id=$1`, id)
		}
	})
	if _, err := st.DisableUser(ctx, disabled.ID, actor); err != nil {
		t.Fatalf("disable: %v", err)
	}
	// A second identity for the same user must not produce a duplicate row.
	if _, err := st.CreateIdentity(ctx, active.ID, otherIssuer, "sub-a2-"+suffix, "keycloak", actor); err != nil {
		t.Fatalf("second identity: %v", err)
	}
	login := "drift-user-" + suffix
	if err := st.UpsertGitHubIdentity(ctx, GitHubIdentityInput{
		UserID: active.ID, GitHubID: int64(len(suffix)), Login: login,
		AccessToken: []byte("token"),
	}); err != nil {
		t.Fatalf("github identity: %v", err)
	}

	people, err := st.ListManagedIdentities(ctx, issuer)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var mine []ManagedIdentity
	for _, p := range people {
		if p.UserID == active.ID || p.UserID == disabled.ID || p.UserID == foreign.ID {
			mine = append(mine, p)
		}
	}
	if len(mine) != 1 {
		t.Fatalf("want exactly 1 managed identity for the fixtures, got %d (%+v)", len(mine), mine)
	}
	got := mine[0]
	if got.UserID != active.ID || got.Username != active.Username ||
		got.DisplayName != "Jiete Xue" || got.EmployeeID != "E"+suffix ||
		got.Email != "drift-a-"+suffix+"@example.edu" || got.Subject != "sub-a-"+suffix {
		t.Fatalf("unexpected managed identity: %+v", got)
	}

	logins, err := st.GitHubLogins(ctx)
	if err != nil {
		t.Fatalf("github logins: %v", err)
	}
	if logins[active.ID] != login {
		t.Fatalf("github login for %s = %q, want %q", active.ID, logins[active.ID], login)
	}
	if _, ok := logins[disabled.ID]; ok {
		t.Fatalf("disabled user should have no github login entry")
	}
}
