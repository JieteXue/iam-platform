// Package arch holds dependency-rule tests: they assert the module still has
// the layering the refactor promised, so a stray import fails CI instead of
// silently re-coupling packages.
package arch

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type pkgImports struct {
	Path    string
	Imports []string
}

// repoRoot walks up from this file (internal/arch/arch_test.go) to the module root.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

func loadImports(t *testing.T) []pkgImports {
	t.Helper()
	cmd := exec.Command("go", "list", "-f", `{{.ImportPath}}|{{join .Imports " "}}`, "./...")
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	var pkgs []pkgImports
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		path, imports, _ := strings.Cut(line, "|")
		pkgs = append(pkgs, pkgImports{Path: path, Imports: strings.Fields(imports)})
	}
	if len(pkgs) == 0 {
		t.Fatal("go list returned no packages")
	}
	return pkgs
}

func hasPrefix(list []string, prefixes ...string) (string, bool) {
	for _, imp := range list {
		for _, p := range prefixes {
			if imp == p || strings.HasPrefix(imp, p+"/") {
				return imp, true
			}
		}
	}
	return "", false
}

// store is the persistence layer: it must never reach up into HTTP handlers or binaries.
func TestStoreDoesNotDependOnTransport(t *testing.T) {
	for _, p := range loadImports(t) {
		if !strings.HasPrefix(p.Path, "github.com/JieteXue/iam-platform/internal/store") {
			continue
		}
		if imp, bad := hasPrefix(p.Imports, "github.com/JieteXue/iam-platform/internal/api", "github.com/JieteXue/iam-platform/cmd"); bad {
			t.Errorf("%s imports %s (store must not depend on api/cmd)", p.Path, imp)
		}
	}
}

// model is the shared vocabulary; keep it dependency-light so every layer can import it freely.
func TestModelStaysDependencyLight(t *testing.T) {
	// github.com/google/uuid is the single allowed third-party import (ID types).
	allowExternal := map[string]bool{"github.com/google/uuid": true}
	for _, p := range loadImports(t) {
		if p.Path != "github.com/JieteXue/iam-platform/internal/model" && !strings.HasPrefix(p.Path, "github.com/JieteXue/iam-platform/internal/model/") {
			continue
		}
		for _, imp := range p.Imports {
			if strings.HasPrefix(imp, "github.com/JieteXue/iam-platform/") {
				t.Errorf("%s imports %s (model must not depend on other IAM packages)", p.Path, imp)
				continue
			}
			first, _, _ := strings.Cut(imp, "/")
			if strings.Contains(first, ".") && !allowExternal[imp] {
				t.Errorf("%s imports %s (only stdlib + google/uuid allowed in model)", p.Path, imp)
			}
		}
	}
}

// api talks to the store, never to postgres directly.
func TestAPIHasNoDirectDatabaseDriver(t *testing.T) {
	for _, p := range loadImports(t) {
		if !strings.HasPrefix(p.Path, "github.com/JieteXue/iam-platform/internal/api") {
			continue
		}
		if imp, bad := hasPrefix(p.Imports, "github.com/jackc/pgx", "github.com/jackc/pgconn", "github.com/jackc/pgxpool"); bad {
			t.Errorf("%s imports %s (use store; do not import a pgx driver in handlers)", p.Path, imp)
		}
	}
}

// cmd/* are thin launchers over internal/app; they must not assemble handlers themselves.
func TestCommandsOnlyUseApp(t *testing.T) {
	// No exceptions today. If one is ever needed, add `iam/cmd/x: "reason"` here
	// and explain why the binary cannot go through internal/app.
	whitelist := map[string]string{}
	for _, p := range loadImports(t) {
		if !strings.HasPrefix(p.Path, "github.com/JieteXue/iam-platform/cmd/") {
			continue
		}
		if imp, bad := hasPrefix(p.Imports, "github.com/JieteXue/iam-platform/internal/api"); bad {
			if _, ok := whitelist[p.Path]; ok {
				continue
			}
			t.Errorf("%s imports %s (cmd must go through internal/app)", p.Path, imp)
		}
		if imp, bad := hasPrefix(p.Imports, "github.com/jackc/pgx"); bad {
			t.Errorf("%s imports %s (cmd must go through internal/app)", p.Path, imp)
		}
	}
}

// Only the assembly layer (internal/app) may import the HTTP layer. Domain
// packages and the store must stay usable without a router, otherwise the
// "thin api" rule is a comment rather than a fact.
func TestOnlyAppImportsAPI(t *testing.T) {
	allowed := map[string]bool{"github.com/JieteXue/iam-platform/internal/app": true, "github.com/JieteXue/iam-platform/internal/api": true}
	for _, p := range loadImports(t) {
		if !strings.HasPrefix(p.Path, "github.com/JieteXue/iam-platform/internal/") || allowed[p.Path] {
			continue
		}
		if imp, bad := hasPrefix(p.Imports, "github.com/JieteXue/iam-platform/internal/api"); bad {
			t.Errorf("%s imports %s (only internal/app may depend on the HTTP layer)", p.Path, imp)
		}
	}
}
