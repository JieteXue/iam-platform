package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/internal/scopes"
)

func TestRequiredScopeMapping(t *testing.T) {
	cases := []struct {
		method, path, want string
	}{
		{"GET", "/api/v1/me/profile", scopes.ProfileRead},
		{"PATCH", "/api/v1/me/profile", scopes.ProfileWrite},
		{"POST", "/api/v1/me/platform-requests", scopes.ProfileWrite},
		{"GET", "/api/v1/me/api-tokens", scopes.TokensRead},
		{"POST", "/api/v1/me/api-tokens", scopes.TokensWrite},
		{"GET", "/api/v1/me/sessions", scopes.SessionsRead},
		{"POST", "/api/v1/me/logout-all", scopes.SessionsWrite},
		{"GET", "/api/v1/me/activity", scopes.SessionsRead},
		{"GET", "/api/v1/github/starred", scopes.GitHubRead},
		{"PUT", "/api/v1/github/starred/o/r", scopes.GitHubWrite},
		{"GET", "/api/v1/github/repos", scopes.AdminRead},
		{"GET", "/api/v1/me/linked-identities", scopes.GitHubRead},
		{"GET", "/api/v1/platform-admin/x/summary", scopes.PlatformRead},
		{"POST", "/api/v1/platform-admin/x/groups", scopes.PlatformWrite},
		{"GET", "/api/v1/group-filter-templates", scopes.ProfileRead},
		{"POST", "/api/v1/group-filter-templates", scopes.AdminWrite},
		{"DELETE", "/api/v1/group-filter-templates/x", scopes.AdminWrite},
		{"GET", "/api/v1/attributes", scopes.ProfileRead},
		{"GET", "/api/v1/users", scopes.AdminRead},
		{"POST", "/api/v1/users", scopes.AdminWrite},
	}
	for _, c := range cases {
		got, ok := scopes.ForRoute(c.method, c.path)
		if !ok || got != c.want {
			t.Fatalf("%s %s: got (%q,%v), want %q", c.method, c.path, got, ok, c.want)
		}
	}
	if _, ok := scopes.ForRoute("GET", "/api/v1/github/callback"); ok {
		t.Fatal("the OAuth callback must not be scope-guarded")
	}
}

// TestCatalogCommandsMapToScopes proves the scope table covers every command a
// token can actually call, so nothing slips through unmapped.
func TestCatalogCommandsMapToScopes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "iamctl", "catalog.json"))
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var cat struct {
		Commands []struct {
			ID, Method, Path, Audience string
		} `json:"commands"`
	}
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatalf("parse catalog: %v", err)
	}
	for _, c := range cat.Commands {
		if c.Audience == "service" {
			continue // service routes never reach the token-scope middleware
		}
		if c.Method == "GET" && c.Path == "/api/v1/github/callback" {
			continue
		}
		if strings.HasPrefix(c.Path, "/api/v1/integrations/") {
			continue // authorized by per-platform grants, not a static scope
		}
		need, ok := scopes.ForRoute(c.Method, c.Path)
		if !ok || need == "" {
			t.Fatalf("command %s (%s %s) has no scope mapping", c.ID, c.Method, c.Path)
		}
	}
}
