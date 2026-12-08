package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

type integrationInfo struct {
	PlatformID   string   `json:"platform_id"`
	PlatformCode string   `json:"platform_code"`
	PlatformName string   `json:"platform_name"`
	Actions      []string `json:"actions"`
}

// runIntegrations lists the platforms whose agent API a token may be granted.
func runIntegrations(args []string) error {
	fs := flag.NewFlagSet("integrations", flag.ContinueOnError)
	c := addCommon(fs)
	search := fs.String("search", "", "substring filter over platform code/name/action")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	items, err := fetchIntegrations(ctx, c)
	if err != nil {
		return err
	}
	if term := strings.ToLower(strings.TrimSpace(*search)); term != "" {
		kept := items[:0]
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.PlatformCode+" "+it.PlatformName+" "+strings.Join(it.Actions, " ")), term) {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	return printJSON(items)
}

func fetchIntegrations(ctx context.Context, c *commonFlags) ([]integrationInfo, error) {
	client, err := c.client(true)
	if err != nil {
		return nil, err
	}
	var page struct {
		Items []integrationInfo `json:"items"`
	}
	if err := client.GetJSON(ctx, "/api/v1/me/integrations", &page); err != nil {
		return nil, err
	}
	return page.Items, nil
}

// runDo invokes one platform action as the token's owner:
//
//	iamctl do calendar.event.list --query limit=5
//	iamctl do calendar.event.create --data '{"title":"x"}'
func runDo(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: iamctl do <platform>.<action> [--id --query --data]")
	}
	target := args[0]
	fs := flag.NewFlagSet("do", flag.ContinueOnError)
	c := addCommon(fs)
	id := fs.String("id", "", "resource id (for get/update/delete)")
	data := fs.String("data", "", "JSON request body (or @file)")
	var queries multiFlag
	fs.Var(&queries, "query", "query parameter name=value (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	code, action, ok := strings.Cut(target, ".")
	if !ok || code == "" || action == "" {
		return fmt.Errorf("target must be <platform>.<action>, e.g. calendar.event.list")
	}
	body := map[string]any{"action": action}
	if strings.TrimSpace(*id) != "" {
		body["id"] = strings.TrimSpace(*id)
	}
	if q, err := queries.Map(); err != nil {
		return err
	} else if len(q) > 0 {
		body["query"] = q
	}
	if strings.TrimSpace(*data) != "" {
		raw := *data
		if strings.HasPrefix(raw, "@") {
			b, err := os.ReadFile(raw[1:])
			if err != nil {
				return err
			}
			raw = string(b)
		}
		var parsed any
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return fmt.Errorf("--data must be valid JSON: %w", err)
		}
		body["data"] = parsed
	}
	encoded, _ := json.Marshal(body)
	client, err := c.client(true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	cmd := iamctl.Command{ID: "integration.invoke", Method: "POST", Path: "/api/v1/integrations/" + code + "/invoke", Expect: []int{200}}
	res, err := client.ExecuteQuery(ctx, cmd, nil, nil, string(encoded), false, nil)
	if err != nil {
		return err
	}
	var env struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	_ = json.Unmarshal(res.Body, &env)
	if c.jsonOut {
		return printJSON(env)
	}
	printBody(env.Body)
	return nil
}
