package main

import (
	"flag"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
	"github.com/JieteXue/iam-platform/internal/scopes"
)

// catalogEntry is the compact, machine-first description of a command an agent
// loads once: everything it needs to decide and call, with no prose.
type catalogEntry struct {
	ID          string         `json:"id"`
	Audience    string         `json:"audience"`
	Method      string         `json:"method"`
	Path        string         `json:"path"`
	PathParams  []string       `json:"path_params,omitempty"`
	Query       string         `json:"query,omitempty"`
	Scope       string         `json:"scope,omitempty"`
	Destructive bool           `json:"destructive,omitempty"`
	Body        map[string]any `json:"body,omitempty"`
}

// runCatalog prints the command catalog as one compact JSON document so an agent
// can discover capabilities (and required scopes) without several round trips.
func runCatalog(args []string) error {
	fs := flag.NewFlagSet("catalog", flag.ContinueOnError)
	c := addCommon(fs)
	audience := fs.String("audience", "", "filter: global|platform|self|service")
	search := fs.String("search", "", "substring filter over id/method/path")
	withBody := fs.Bool("with-body", false, "include the example request body")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cat, err := iamctl.Load(c.catalog)
	if err != nil {
		return err
	}
	term := strings.ToLower(strings.TrimSpace(*search))
	out := make([]catalogEntry, 0, len(cat.Commands))
	for _, cmd := range cat.Filter(*audience) {
		if term != "" && !strings.Contains(strings.ToLower(cmd.ID+" "+cmd.Method+" "+cmd.Path), term) {
			continue
		}
		e := catalogEntry{
			ID: cmd.ID, Audience: cmd.Audience, Method: cmd.Method, Path: cmd.Path,
			PathParams: iamctl.PathParams(cmd.Path),
		}
		if need, ok := scopes.ForRoute(cmd.Method, cmd.Path); ok {
			e.Scope = need
		}
		e.Destructive = iamctl.IsDestructive(cmd)
		if *withBody {
			e.Body = cmd.Body
		}
		out = append(out, e)
	}
	return printJSON(out)
}
