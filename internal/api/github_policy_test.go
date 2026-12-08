package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/store"
)

func TestStarAllowedPolicy(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()

	owner := "policy-" + uuid.NewString()[:6]
	t.Cleanup(func() {
		_ = st.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_github_repo WHERE owner='%s'`, owner))
	})
	if err := st.AddGitHubRepo(ctx, owner, "open", "allow", "test"); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := st.AddGitHubRepo(ctx, owner, "blocked", "block", "test"); err != nil {
		t.Fatalf("add block: %v", err)
	}

	open := &Server{store: st, githubStarAllowAny: true}
	strict := &Server{store: st, githubStarAllowAny: false}

	cases := []struct {
		name string
		srv  *Server
		repo string
		want error
	}{
		{"allow-any: unlisted passes", open, "unknown", nil},
		{"allow-any: allow row passes", open, "open", nil},
		{"allow-any: block row denies", open, "blocked", errRepoBlocked},
		{"strict: unlisted denies", strict, "unknown", errRepoNotAllowed},
		{"strict: allow row passes", strict, "open", nil},
		{"strict: block row denies", strict, "blocked", errRepoBlocked},
	}
	for _, tc := range cases {
		err := tc.srv.starAllowed(ctx, owner, tc.repo)
		if tc.want == nil {
			if err != nil {
				t.Errorf("%s: unexpected %v", tc.name, err)
			}
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v want %v", tc.name, err, tc.want)
		}
	}
}
