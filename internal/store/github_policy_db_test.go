package store

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestGitHubRepoPolicyKind(t *testing.T) {
	ctx := context.Background()
	owner, name := "acme-"+uuid.NewString()[:6], "demo"
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_github_repo WHERE owner='%s'`, owner))
	})

	if kind, err := testStore.GitHubRepoPolicy(ctx, owner, name); err != nil || kind != "" {
		t.Fatalf("absent repo: kind=%q err=%v", kind, err)
	}
	if err := testStore.AddGitHubRepo(ctx, owner, name, "allow", "test"); err != nil {
		t.Fatalf("add allow: %v", err)
	}
	if ok, _ := testStore.GitHubRepoAllowed(ctx, owner, name); !ok {
		t.Fatal("allow row must be allowed")
	}
	// Same repo flips to block: the row is updated, not duplicated.
	if err := testStore.AddGitHubRepo(ctx, owner, name, "block", "test"); err != nil {
		t.Fatalf("add block: %v", err)
	}
	if kind, _ := testStore.GitHubRepoPolicy(ctx, owner, name); kind != "block" {
		t.Fatalf("kind=%q", kind)
	}
	if ok, _ := testStore.GitHubRepoAllowed(ctx, owner, name); ok {
		t.Fatal("block row must not be allowed")
	}
	if err := testStore.AddGitHubRepo(ctx, owner, name, "nonsense", "test"); err == nil {
		t.Fatal("invalid kind must be rejected")
	}
	repos, err := testStore.ListGitHubRepos(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, r := range repos {
		if r.Owner == owner && r.Name == name && r.Kind == "block" {
			found = true
		}
	}
	if !found {
		t.Fatal("list must include the block row with its kind")
	}
}

func TestGitHubStarQuota(t *testing.T) {
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	user, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "star-" + suffix, DisplayName: "Star Budget",
		Email: "star-" + suffix + "@example.edu", EmployeeID: "STAR" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user WHERE id='%s'`, user.ID))
	})

	if used, ok, err := testStore.ReserveGitHubStar(ctx, user.ID, 2); err != nil || !ok || used != 1 {
		t.Fatalf("first reserve: used=%d ok=%v err=%v", used, ok, err)
	}
	if used, ok, _ := testStore.ReserveGitHubStar(ctx, user.ID, 2); !ok || used != 2 {
		t.Fatalf("second reserve: used=%d ok=%v", used, ok)
	}
	if used, ok, _ := testStore.ReserveGitHubStar(ctx, user.ID, 2); ok || used != 2 {
		t.Fatalf("third reserve should be refused: used=%d ok=%v", used, ok)
	}
	if used, err := testStore.GitHubStarUsage(ctx, user.ID); err != nil || used != 2 {
		t.Fatalf("usage: %d %v", used, err)
	}
	// cap 0 disables the budget.
	if _, ok, err := testStore.ReserveGitHubStar(ctx, user.ID, 0); err != nil || !ok {
		t.Fatalf("cap 0 must always allow: %v %v", ok, err)
	}
}
