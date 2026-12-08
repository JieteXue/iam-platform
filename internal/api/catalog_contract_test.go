package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
)

// TestCatalogCoversPlatformRoutes keeps iamctl's command catalog in step with
// every platform-scoped route. The console only exposes what is convenient to
// click; the CLI must be able to do everything a platform administrator is
// allowed to do inside their own platform.
func TestCatalogCoversPlatformRoutes(t *testing.T) {
	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	router, ok := (&Server{auth: auth, registration: devPolicy()}).routes().(chi.Routes)
	if !ok {
		t.Fatalf("router does not implement chi.Routes")
	}

	served := map[string]bool{}
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		for _, prefix := range []string{"/api/v1/platform-admin/", "/api/v1/org-admin/"} {
			if strings.HasPrefix(route, prefix) {
				served[normalizeRoute(method, route)] = true
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("walk: %v", err)
	}

	raw, err := os.ReadFile("../../internal/iamctl/catalog.json")
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var catalog struct {
		Commands []struct {
			ID     string `json:"id"`
			Method string `json:"method"`
			Path   string `json:"path"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	covered := map[string]string{}
	for _, c := range catalog.Commands {
		// A catalog path may carry a query string the router does not see.
		path := c.Path
		if i := strings.IndexByte(path, '?'); i >= 0 {
			path = path[:i]
		}
		covered[normalizeRoute(c.Method, path)] = c.ID
	}

	var missing []string
	for route := range served {
		if _, ok := covered[route]; !ok {
			missing = append(missing, route)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("platform routes with no iamctl command (%d):\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
}
