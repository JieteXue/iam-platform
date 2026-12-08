package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

const version = "0.1.0"

func usage() {
	fmt.Fprint(os.Stderr, `iamctl — execute IAM admin commands safely

  iamctl catalog [--audience …] [--search q] [--with-body]   # compact machine spec (incl. scope)
  iamctl commands [--audience …] [--search q] [--json]
  iamctl describe <command-id> [--json]
  iamctl call <command-id> [flags]
  iamctl batch --file ops.json         # run a JSON array of steps in one process
  iamctl integrations [--search q]     # platforms whose API a token may be granted
  iamctl do <platform>.<action> [--id --query --data]   # call a platform via IAM
  iamctl plan -f manifest.yaml            # 只读：显示将创建/更新什么
  iamctl apply -f manifest.yaml           # 幂等应用（平台/权限/角色/资源/群组/成员/绑定）
  iamctl me [update --set k=v]         # your profile + platforms/groups/roles
  iamctl token list|create|rename|regenerate|delete
  iamctl github connection|connect|disconnect|star|unstar|status
  iamctl whoami
  iamctl doctor

call flags:
  --param name=value      path parameter (repeatable)
  --query key=value       query-string parameter, e.g. q= or limit= (repeatable)
  --set path=value        body override, dot path allowed (repeatable)
  --body '<json>'         replace the catalog body
  --allow-placeholders    send body even if <...> placeholders remain
  --dry-run               print the request without sending
  --yes                   required for DELETE and */disable commands
  --verify                run the catalog "verify" command afterwards
  --platform <code|id>    fill the platformId path parameter (or IAM_PLATFORM)
  --json                  machine-readable output
  --no-auth               no Authorization header (dev mode)
  --header name=value     extra header, e.g. X-IAM-Dev-User=alice

environment:
  IAM_BASE                 default http://localhost:8080
  IAM_TOKEN                static bearer token (personal access token from the account page)
  IAM_PLATFORM             default platform for --platform
  IAM_OPS_CLIENT_ID / IAM_OPS_CLIENT_SECRET / IAM_TOKEN_URL   client credentials
  IAMCTL_CATALOG           override the embedded catalog

exit codes: 0 ok · 1 usage/config · 2 API 4xx · 3 API 5xx
`)
}

func runWhoami(args []string) error {
	fs := flag.NewFlagSet("whoami", flag.ContinueOnError)
	c := addCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	client, err := c.client(true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	res, err := client.Execute(ctx, iamctl.Command{ID: "me.profile", Method: "GET", Path: "/api/v1/me/profile", Expect: []int{200}}, nil, nil, "", false)
	if err != nil {
		return err
	}
	if c.jsonOut {
		return printJSON(res.Body)
	}
	printBody(res.Body)
	return nil
}

func runDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	c := addCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	anon := iamctl.NewClient(c.base, nil)
	report := map[string]any{}
	meta, metaErr := anon.Execute(ctx, iamctl.Command{ID: "meta", Method: "GET", Path: "/api/v1/meta", Expect: []int{200}}, nil, nil, "", false)
	report["meta_ok"] = metaErr == nil
	if metaErr == nil {
		var doc map[string]any
		_ = json.Unmarshal(meta.Body, &doc)
		report["api_version"] = doc["api_version"]
		report["authz_engine"] = doc["authz_engine"]
		report["limits"] = doc["limits"]
	} else {
		report["meta_error"] = metaErr.Error()
	}
	health, healthErr := anon.Execute(ctx, iamctl.Command{ID: "health", Method: "GET", Path: "/healthz", Expect: []int{200}}, nil, nil, "", false)
	report["healthz_ok"] = healthErr == nil && health.Status == 200

	if client, err := c.client(false); err == nil && client.Token != nil {
		res, err := client.Execute(ctx, iamctl.Command{ID: "me", Method: "GET", Path: "/api/v1/me/profile", Expect: []int{200}}, nil, nil, "", false)
		report["token_ok"] = err == nil
		if err == nil {
			var doc map[string]any
			_ = json.Unmarshal(res.Body, &doc)
			report["user"] = doc["user"]
			report["identity"] = doc["identity"]
		}
	} else {
		report["token_ok"] = false
		report["token_error"] = "no credentials configured"
	}
	if c.jsonOut {
		return printJSON(report)
	}
	encoded, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(encoded))
	if ok, _ := report["meta_ok"].(bool); !ok {
		return fmt.Errorf("meta endpoint unreachable")
	}
	return nil
}
