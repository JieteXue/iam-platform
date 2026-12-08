package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestGitHubIdentityStateAndRepos(t *testing.T) {
	ctx := context.Background()
	user := uuid.MustParse(userAlice)
	if _, err := testStore.GetGitHubIdentity(ctx, user); err != ErrNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
	err := testStore.UpsertGitHubIdentity(ctx, GitHubIdentityInput{
		UserID: user, GitHubID: 42, Login: "alice-gh",
		AccessToken: []byte("ct"), RefreshToken: []byte("rt"), Scopes: "read:user public_repo",
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	id, err := testStore.GetGitHubIdentity(ctx, user)
	if err != nil || id.Login != "alice-gh" || id.GitHubID != 42 {
		t.Fatalf("get: %v %+v", err, id)
	}
	// A second user cannot claim the same GitHub id.
	if err := testStore.UpsertGitHubIdentity(ctx, GitHubIdentityInput{
		UserID: uuid.MustParse(userBob), GitHubID: 42, Login: "alice-gh", AccessToken: []byte("x"),
	}); err != ErrConflict {
		t.Fatalf("expected conflict, got %v", err)
	}

	state := "state-123"
	if err := testStore.CreateGitHubOAuthState(ctx, state, user, "https://iam.test/#/account"); err != nil {
		t.Fatalf("state: %v", err)
	}
	gotUser, gotReturn, err := testStore.ConsumeGitHubOAuthState(ctx, state)
	if err != nil || gotUser != user || gotReturn != "https://iam.test/#/account" {
		t.Fatalf("consume: %v %v %q", err, gotUser, gotReturn)
	}
	if _, _, err := testStore.ConsumeGitHubOAuthState(ctx, state); err != ErrNotFound {
		t.Fatalf("state must be single use, got %v", err)
	}

	if ok, _ := testStore.GitHubRepoAllowed(ctx, "acme", "demo"); ok {
		t.Fatal("repo should not be allowed yet")
	}
	if err := testStore.AddGitHubRepo(ctx, "Acme", "Demo", "allow", "test"); err != nil {
		t.Fatalf("add repo: %v", err)
	}
	if ok, _ := testStore.GitHubRepoAllowed(ctx, "acme", "demo"); !ok {
		t.Fatal("repo should be allowed (case-insensitive)")
	}
	repos, err := testStore.ListGitHubRepos(ctx)
	if err != nil || len(repos) != 1 {
		t.Fatalf("list: %v %d", err, len(repos))
	}
}

func TestFilterTemplateScopes(t *testing.T) {
	ctx := context.Background()
	pid := uuid.MustParse(platformTeach)
	f := json.RawMessage(`{"combinator":"and","rules":[{"field":"employee_id","operator":"starts_with","value":"X-"}]}`)
	if _, err := testStore.CreateFilterTemplate(ctx, "shared", f, "test", nil); err != nil {
		t.Fatalf("global: %v", err)
	}
	if _, err := testStore.CreateFilterTemplate(ctx, "shared", f, "test", &pid); err != nil {
		t.Fatalf("platform (same name is allowed in another scope): %v", err)
	}
	global, err := testStore.ListFilterTemplates(ctx, nil)
	if err != nil || len(global) != 1 || global[0].PlatformID != nil {
		t.Fatalf("global list: %v %+v", err, global)
	}
	both, err := testStore.ListFilterTemplates(ctx, &pid)
	if err != nil || len(both) != 2 {
		t.Fatalf("platform list: %v %d", err, len(both))
	}
	var platformTpl FilterTemplate
	for _, tpl := range both {
		if tpl.PlatformID != nil {
			platformTpl = tpl
		}
	}
	if platformTpl.ID == uuid.Nil {
		t.Fatal("missing platform template")
	}
	if err := testStore.RenameFilterTemplate(ctx, platformTpl.ID, "shared-p2", &pid); err != nil {
		t.Fatalf("rename: %v", err)
	}
	both, _ = testStore.ListFilterTemplates(ctx, &pid)
	foundRenamed := false
	for _, tpl := range both {
		if tpl.Name == "shared-p2" {
			foundRenamed = true
		}
	}
	if !foundRenamed {
		t.Fatal("rename not applied")
	}
	if err := testStore.DeleteFilterTemplate(ctx, platformTpl.ID, nil); err != nil {
		t.Fatalf("admin delete: %v", err)
	}
	both, _ = testStore.ListFilterTemplates(ctx, &pid)
	if len(both) != 1 {
		t.Fatalf("after delete: %d", len(both))
	}
}
