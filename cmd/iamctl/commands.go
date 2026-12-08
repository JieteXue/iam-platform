package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

func runCommands(args []string) error {
	fs := flag.NewFlagSet("commands", flag.ContinueOnError)
	c := addCommon(fs)
	audience := fs.String("audience", "", "global|platform|org|service")
	search := fs.String("search", "", "substring filter over id/method/path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cat, err := iamctl.Load(c.catalog)
	if err != nil {
		return err
	}
	items := cat.Filter(*audience)
	if term := strings.ToLower(strings.TrimSpace(*search)); term != "" {
		kept := items[:0]
		for _, cmd := range items {
			if strings.Contains(strings.ToLower(cmd.ID+" "+cmd.Method+" "+cmd.Path), term) {
				kept = append(kept, cmd)
			}
		}
		items = kept
	}
	if c.jsonOut {
		return printJSON(items)
	}
	for _, cmd := range items {
		fmt.Printf("%-24s %-8s %-6s %s\n", cmd.ID, cmd.Audience, cmd.Method, cmd.Path)
	}
	fmt.Printf("\n%d commands\n", len(items))
	return nil
}

// extractCommandID finds a catalog id anywhere in args so flags may come before
// or after the positional id.

func runDescribe(args []string) error {
	fs := flag.NewFlagSet("describe", flag.ContinueOnError)
	c := addCommon(fs)
	cat, err := iamctl.Load(c.catalog)
	if err != nil {
		return err
	}
	id, rest, err := extractCommandID(args, cat)
	if err != nil {
		return err
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}
	cmd, err := cat.Get(id)
	if err != nil {
		return err
	}
	if c.jsonOut {
		return printJSON(cmd)
	}
	fmt.Printf("%s  (%s)\n  %s %s\n", cmd.ID, cmd.Audience, cmd.Method, cmd.Path)
	if params := iamctl.PathParams(cmd.Path); len(params) > 0 {
		fmt.Printf("  path params: %s\n", strings.Join(params, ", "))
	}
	if len(cmd.Expect) > 0 {
		fmt.Printf("  expect: %v\n", cmd.Expect)
	}
	if cmd.Body != nil {
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("  ", "  ")
		_ = enc.Encode(cmd.Body)
		fmt.Printf("  body:\n  %s", buf.String())
	}
	if cmd.Note != "" {
		fmt.Printf("  note: %s\n", cmd.Note)
	}
	if cmd.Verify != "" {
		fmt.Printf("  verify: %s\n", cmd.Verify)
	}
	if iamctl.IsDestructive(cmd) {
		fmt.Printf("  destructive: needs --yes\n")
	}
	return nil
}

// extractCommandID finds a catalog id anywhere in args so flags may come before
// or after the positional id.
func extractCommandID(args []string, cat *iamctl.Catalog) (string, []string, error) {
	for i, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if _, err := cat.Get(a); err == nil {
			rest := make([]string, 0, len(args)-1)
			rest = append(rest, args[:i]...)
			rest = append(rest, args[i+1:]...)
			return a, rest, nil
		}
	}
	return "", args, fmt.Errorf("missing or unknown command id (try `iamctl commands`)")
}
