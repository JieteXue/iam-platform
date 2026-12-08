package api

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
)

// TestOpenAPICoversRoutes keeps api/openapi.yaml in sync with the router.
// Param names are normalised, so {id} in OpenAPI matches {groupId} in chi.
func TestOpenAPICoversRoutes(t *testing.T) {
	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	s := &Server{auth: auth, registration: devPolicy()}
	router, ok := s.routes().(chi.Routes)
	if !ok {
		t.Fatalf("router does not implement chi.Routes")
	}

	served := map[string]bool{}
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		served[normalizeRoute(method, route)] = true
		return nil
	}); err != nil {
		t.Fatalf("walk: %v", err)
	}

	documented := readOpenAPIRoutes(t, "../../api/openapi.yaml")

	var missing []string
	for route := range served {
		if route == "GET /metrics" {
			continue // Prometheus scrape endpoint, documented in docs/operations/monitoring.md
		}
		if !documented[route] {
			missing = append(missing, route)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("routes missing from api/openapi.yaml (%d):\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
}

func normalizeRoute(method, route string) string {
	re := regexp.MustCompile(`\{[^}]+\}`)
	return strings.ToUpper(method) + " " + re.ReplaceAllString(route, "{}")
}

// readOpenAPIRoutes parses just the path keys and their methods; enough for a
// drift check without pulling in a YAML dependency.
func readOpenAPIRoutes(t *testing.T, path string) map[string]bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open spec: %v", err)
	}
	defer f.Close()

	out := map[string]bool{}
	pathRe := regexp.MustCompile(`^  (/[^:]+):\s*$`)
	methodRe := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	current := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if m := pathRe.FindStringSubmatch(line); m != nil {
			current = normalizeRoute("GET", m[1])
			current = strings.TrimPrefix(current, "GET ") // keep just the path
			continue
		}
		if current == "" {
			continue
		}
		if m := methodRe.FindStringSubmatch(line); m != nil {
			out[strings.ToUpper(m[1])+" "+current] = true
			continue
		}
		if line == "" || strings.HasPrefix(line, "  /") {
			continue
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan spec: %v", err)
	}
	return out
}
