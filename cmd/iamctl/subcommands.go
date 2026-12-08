package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

// exec emits one ad-hoc request and returns the decoded body.
func exec(ctx context.Context, c *commonFlags, method, path string, params map[string]string, body any, query map[string]string, expect ...int) (json.RawMessage, error) {
	client, err := c.client(true)
	if err != nil {
		return nil, err
	}
	raw := ""
	if body != nil {
		enc, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		raw = string(enc)
	}
	cmd := iamctl.Command{Method: method, Path: path, Expect: expect}
	res, err := client.ExecuteQuery(ctx, cmd, params, nil, raw, false, query)
	if err != nil {
		return nil, err
	}
	printBody(res.Body)
	return res.Body, nil
}

// ---- iamctl me -----------------------------------------------------------

func runMe(args []string) error {
	if len(args) > 0 && args[0] == "update" {
		return runMeUpdate(args[1:])
	}
	fs := flag.NewFlagSet("me", flag.ContinueOnError)
	c := addCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	client, err := c.client(true)
	if err != nil {
		return err
	}
	get := func(id, path string) json.RawMessage {
		res, e := client.Execute(ctx, iamctl.Command{ID: id, Method: "GET", Path: path, Expect: []int{200}}, nil, nil, "", false)
		if e != nil {
			return json.RawMessage(`null`)
		}
		return res.Body
	}
	snapshot := map[string]json.RawMessage{
		"profile":   get("me.profile", "/api/v1/me/profile"),
		"platforms": get("me.platforms", "/api/v1/me/platforms"),
		"groups":    get("me.groups", "/api/v1/me/groups"),
		"roles":     get("me.roles", "/api/v1/me/roles"),
	}
	if c.jsonOut {
		return printJSON(snapshot)
	}
	for _, k := range []string{"profile", "platforms", "groups", "roles"} {
		fmt.Printf("== %s ==\n", k)
		printBody(snapshot[k])
	}
	return nil
}

func runMeUpdate(args []string) error {
	fs := flag.NewFlagSet("me update", flag.ContinueOnError)
	c := addCommon(fs)
	var sets multiFlag
	fs.Var(&sets, "set", "field override path=value (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(sets) == 0 {
		return fmt.Errorf("me update needs at least one --set key=value")
	}
	body, err := iamctl.ApplySets(nil, sets)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	_, err = exec(ctx, c, "PATCH", "/api/v1/me/profile", nil, body, nil, 200)
	return err
}

// ---- iamctl token --------------------------------------------------------

func runToken(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: iamctl token list|create|rename|regenerate|delete")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("token list", flag.ContinueOnError)
		c := addCommon(fs)
		if err := fs.Parse(rest); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_, err := exec(ctx, c, "GET", "/api/v1/me/api-tokens", nil, nil, nil, 200)
		return err
	case "create", "new":
		return runTokenCreate(rest)
	case "rename":
		return runTokenRename(rest)
	case "regenerate", "rotate":
		if len(rest) == 0 {
			return fmt.Errorf("usage: iamctl token regenerate <id>")
		}
		fs := flag.NewFlagSet("token regenerate", flag.ContinueOnError)
		c := addCommon(fs)
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_, err := exec(ctx, c, "POST", "/api/v1/me/api-tokens/"+rest[0]+"/regenerate", nil, nil, nil, 200)
		return err
	case "delete", "rm":
		if len(rest) == 0 {
			return fmt.Errorf("usage: iamctl token delete <id> --yes")
		}
		fs := flag.NewFlagSet("token delete", flag.ContinueOnError)
		c := addCommon(fs)
		yes := fs.Bool("yes", false, "confirm deletion")
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		if !*yes {
			return fmt.Errorf("token delete is permanent; re-run with --yes")
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_, err := exec(ctx, c, "DELETE", "/api/v1/me/api-tokens/"+rest[0], nil, nil, nil, 200, 204)
		return err
	default:
		return fmt.Errorf("unknown token subcommand %q", sub)
	}
}

func runTokenCreate(args []string) error {
	fs := flag.NewFlagSet("token create", flag.ContinueOnError)
	c := addCommon(fs)
	name := fs.String("name", "", "token note (required)")
	days := fs.Int("days", 90, "expiration in days (0 = never)")
	var scopesFlag, platformsFlag, integrationsFlag multiFlag
	fs.Var(&scopesFlag, "scope", "scope like profile:read (repeatable)")
	fs.Var(&integrationsFlag, "integration", "platform:action[,action] or platform:* (repeatable)")
	fs.Bool("all-read", false, "grant read on every group")
	fs.Bool("all-write", false, "grant write on every group")
	fs.Var(&platformsFlag, "platform-id", "restrict to a platform id (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return fmt.Errorf("--name is required")
	}
	scopes := append([]string{}, scopesFlag...)
	if allRead := lookupBool(fs, "all-read"); allRead {
		for _, s := range []string{"profile:read", "sessions:read", "tokens:read", "github:read", "platform:read", "admin:read"} {
			scopes = append(scopes, s)
		}
	}
	if allWrite := lookupBool(fs, "all-write"); allWrite {
		for _, s := range []string{"profile:write", "sessions:write", "tokens:write", "github:write", "platform:write", "admin:write"} {
			scopes = append(scopes, s)
		}
	}
	body := map[string]any{"name": strings.TrimSpace(*name), "expires_in_days": *days}
	if len(scopes) > 0 {
		body["scopes"] = scopes
	}
	if len(platformsFlag) > 0 {
		body["platform_ids"] = []string(platformsFlag)
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	if len(integrationsFlag) > 0 {
		grants, err := buildIntegrationGrants(ctx, c, integrationsFlag)
		if err != nil {
			return err
		}
		body["integration_grants"] = grants
	}
	raw, err := exec(ctx, c, "POST", "/api/v1/me/api-tokens", nil, body, nil, 201)
	if err != nil {
		return err
	}
	if !c.jsonOut {
		var out struct {
			Secret string `json:"secret"`
		}
		_ = json.Unmarshal(raw, &out)
		if out.Secret != "" {
			fmt.Printf("\nexport IAM_TOKEN=%s\n", out.Secret)
		}
	}
	return nil
}

func runTokenRename(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: iamctl token rename <id> --name <new>")
	}
	fs := flag.NewFlagSet("token rename", flag.ContinueOnError)
	c := addCommon(fs)
	name := fs.String("name", "", "new token note")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return fmt.Errorf("--name is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	_, err := exec(ctx, c, "PATCH", "/api/v1/me/api-tokens/"+args[0], nil, map[string]string{"name": *name}, nil, 200)
	return err
}

// lookupBool reads a bool flag value by name after Parse.
func lookupBool(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	if f == nil {
		return false
	}
	return f.Value.String() == "true"
}

// ---- iamctl github -------------------------------------------------------

func runGitHub(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: iamctl github connection|connect|disconnect|star|unstar|status")
	}
	sub := args[0]
	rest := args[1:]
	base := addCommon
	switch sub {
	case "connection":
		fs := flag.NewFlagSet("github connection", flag.ContinueOnError)
		c := base(fs)
		if err := fs.Parse(rest); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_, err := exec(ctx, c, "GET", "/api/v1/github/connection", nil, nil, nil, 200)
		return err
	case "connect":
		fs := flag.NewFlagSet("github connect", flag.ContinueOnError)
		c := base(fs)
		returnTo := fs.String("return-to", "", "allowed origin URL to return to after GitHub redirects (required)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*returnTo) == "" {
			return fmt.Errorf("github connect needs --return-to <url>; the server only allows configured origins")
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_, err := exec(ctx, c, "POST", "/api/v1/github/connect", nil, map[string]string{"return_to": *returnTo}, nil, 200)
		return err
	case "disconnect":
		fs := flag.NewFlagSet("github disconnect", flag.ContinueOnError)
		c := base(fs)
		if err := fs.Parse(rest); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_, err := exec(ctx, c, "POST", "/api/v1/github/disconnect", nil, nil, nil, 200)
		return err
	case "star", "unstar", "status":
		if len(rest) == 0 {
			return fmt.Errorf("usage: iamctl github %s <owner>/<repo>", sub)
		}
		repo := rest[0]
		owner, name, ok := strings.Cut(repo, "/")
		if !ok || owner == "" || name == "" {
			return fmt.Errorf("repo must be owner/name, got %q", repo)
		}
		fs := flag.NewFlagSet("github "+sub, flag.ContinueOnError)
		c := base(fs)
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		switch sub {
		case "star":
			_, err := exec(ctx, c, "PUT", "/api/v1/github/starred/"+owner+"/"+name, nil, nil, nil, 200, 204)
			return err
		case "unstar":
			_, err := exec(ctx, c, "DELETE", "/api/v1/github/starred/"+owner+"/"+name, nil, nil, nil, 200, 204)
			return err
		default:
			_, err := exec(ctx, c, "GET", "/api/v1/github/starred", nil, nil, map[string]string{"repo": owner + "/" + name}, 200)
			return err
		}
	default:
		return fmt.Errorf("unknown github subcommand %q", sub)
	}
}

// buildIntegrationGrants turns --integration platform:action[,action] (or
// platform:*) into grants, resolving platform codes to ids.
func buildIntegrationGrants(ctx context.Context, c *commonFlags, specs []string) ([]map[string]any, error) {
	items, err := fetchIntegrations(ctx, c)
	if err != nil {
		return nil, err
	}
	byCode := map[string]integrationInfo{}
	for _, it := range items {
		byCode[it.PlatformCode] = it
	}
	grants := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		code, acts, ok := strings.Cut(spec, ":")
		code = strings.TrimSpace(code)
		if !ok || code == "" || strings.TrimSpace(acts) == "" {
			return nil, fmt.Errorf("--integration wants platform:action or platform:* (got %q)", spec)
		}
		it, found := byCode[code]
		if !found {
			return nil, fmt.Errorf("no active integration for platform %q (see `iamctl integrations`)", code)
		}
		var actions []string
		if strings.TrimSpace(acts) == "*" {
			actions = []string{"*"}
		} else {
			for _, a := range strings.Split(acts, ",") {
				if a = strings.TrimSpace(a); a != "" {
					actions = append(actions, a)
				}
			}
		}
		grants = append(grants, map[string]any{"platform_id": it.PlatformID, "actions": actions})
	}
	return grants, nil
}
