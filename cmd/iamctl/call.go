package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

func runCall(args []string) error {
	fs := flag.NewFlagSet("call", flag.ContinueOnError)
	c := addCommon(fs)
	var params, sets, queries multiFlag
	var rawBody string
	var dryRun, yes, verify, allowPlaceholders bool
	platform := fs.String("platform", os.Getenv("IAM_PLATFORM"), "platform code or id; fills the platformId path parameter")
	groupRef := fs.String("group", "", "group code/name/id; fills groupId (platform commands)")
	userRef := fs.String("user", "", "username/email/id; fills userId (platform commands)")
	dataOut := fs.Bool("data", false, "print only the response body (no envelope)")
	selectKeys := fs.String("select", "", "comma-separated fields to keep in the response body")
	fs.Var(&params, "param", "path parameter name=value (repeatable)")
	fs.Var(&sets, "set", "body override path=value (repeatable)")
	fs.Var(&queries, "query", "query-string parameter name=value (repeatable)")
	fs.StringVar(&rawBody, "body", "", "replace the catalog body with this JSON")
	fs.BoolVar(&dryRun, "dry-run", false, "print the request without sending")
	fs.BoolVar(&yes, "yes", false, "confirm destructive commands")
	fs.BoolVar(&verify, "verify", false, "run the catalog verify command afterwards")
	fs.BoolVar(&allowPlaceholders, "allow-placeholders", false, "allow <...> placeholders in the body")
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
	if iamctl.IsDestructive(cmd) && !yes {
		return fmt.Errorf("%s is destructive (%s %s); re-run with --yes", cmd.ID, cmd.Method, cmd.Path)
	}

	paramMap, err := params.Map()
	if err != nil {
		return err
	}
	queryMap, err := queries.Map()
	if err != nil {
		return err
	}
	client, err := c.client(true)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	// --platform rcams / IAM_PLATFORM=rcams saves typing the UUID everywhere;
	// when the person administers exactly one platform it is filled in for them.
	needsPlatform := false
	for _, name := range iamctl.PathParams(cmd.Path) {
		if name == "platformId" {
			needsPlatform = true
		}
	}
	if needsPlatform && paramMap["platformId"] == "" {
		ref := strings.TrimSpace(*platform)
		if ref != "" {
			id, err := resolvePlatform(ctx, client, ref)
			if err != nil {
				return err
			}
			paramMap["platformId"] = id
		} else {
			id, err := autoPlatform(ctx, client)
			if err != nil {
				return fmt.Errorf("%w (or pass --platform <code>)", err)
			}
			paramMap["platformId"] = id
		}
	}
	// --group/--user resolve human names to UUIDs so an agent avoids extra calls.
	if ref := strings.TrimSpace(*groupRef); ref != "" && paramMap["groupId"] == "" {
		if paramMap["platformId"] == "" {
			return fmt.Errorf("--group needs a platform context (--platform)")
		}
		id, err := resolveGroup(ctx, client, paramMap["platformId"], ref)
		if err != nil {
			return err
		}
		paramMap["groupId"] = id
	}
	if ref := strings.TrimSpace(*userRef); ref != "" && paramMap["userId"] == "" {
		if paramMap["platformId"] == "" {
			return fmt.Errorf("--user needs a platform context (--platform)")
		}
		id, err := resolveUser(ctx, client, paramMap["platformId"], ref)
		if err != nil {
			return err
		}
		paramMap["userId"] = id
	}

	if dryRun {
		path, err := iamctl.ResolvePath(cmd.Path, paramMap)
		if err != nil {
			return err
		}
		if len(queryMap) > 0 {
			qs := make([]string, 0, len(queryMap))
			for k, v := range queryMap {
				qs = append(qs, k+"="+v)
			}
			path += "?" + strings.Join(qs, "&")
		}
		body := any(cmd.Body)
		if rawBody != "" {
			body = json.RawMessage(rawBody)
		} else if merged, err := iamctl.ApplySets(cmd.Body, sets); err == nil {
			body = merged
		} else {
			return err
		}
		req := map[string]any{
			"method": cmd.Method, "url": strings.TrimRight(c.base, "/") + path,
			"body": body, "auth": "bearer", "destructive": iamctl.IsDestructive(cmd),
		}
		if c.jsonOut {
			return printJSON(req)
		}
		encoded, _ := json.MarshalIndent(body, "", "  ")
		fmt.Printf("%s %s%s\n%s\n", cmd.Method, c.base, path, encoded)
		return nil
	}

	result, err := client.ExecuteQuery(ctx, cmd, paramMap, sets, rawBody, allowPlaceholders, queryMap)

	var verifyResult map[string]any
	if err == nil && verify && cmd.Verify != "" {
		verifyCmd, verr := cat.Get(cmd.Verify)
		if verr != nil {
			return verr
		}
		var resultDoc map[string]any
		_ = json.Unmarshal(result.Body, &resultDoc)
		verifyParams := map[string]string{}
		for _, name := range iamctl.PathParams(verifyCmd.Path) {
			if v, ok := paramMap[name]; ok {
				verifyParams[name] = v
				continue
			}
			// Fall back to a top-level field of the just-created object.
			if v, ok := resultDoc[name]; ok {
				verifyParams[name] = fmt.Sprint(v)
			}
		}
		vres, verr := client.Execute(ctx, verifyCmd, verifyParams, nil, "", true)
		verifyResult = map[string]any{"command": cmd.Verify, "status": vres.Status, "body": vres.Body, "ok": verr == nil}
		if verr != nil {
			verifyResult["error"] = verr.Error()
		}
		if verr != nil && err == nil {
			err = fmt.Errorf("verify %s: %w", cmd.Verify, verr)
		}
	}

	if err == nil && (*dataOut || strings.TrimSpace(*selectKeys) != "") {
		printData(result.Body, splitKeys(*selectKeys))
		return nil
	}

	if c.jsonOut {
		out := map[string]any{"ok": err == nil, "command": cmd.ID, "result": result}
		if verifyResult != nil {
			out["verify"] = verifyResult
		}
		if err != nil {
			var statusErr *iamctl.StatusError
			if errors.As(err, &statusErr) {
				out["error"] = map[string]any{"status": statusErr.Status, "code": statusErr.Code, "message": statusErr.Message}
			} else {
				out["error"] = err.Error()
			}
		}
		_ = printJSON(out)
		return err
	}

	fmt.Printf("→ %s %s\n", result.Method, result.Path)
	if err == nil {
		fmt.Printf("✓ %d\n", result.Status)
		printBody(result.Body)
	}
	if verifyResult != nil {
		if ok, _ := verifyResult["ok"].(bool); ok {
			fmt.Printf("✓ verify %s → %v\n", cmd.Verify, verifyResult["status"])
		} else {
			fmt.Printf("✗ verify %s: %v\n", cmd.Verify, verifyResult["error"])
		}
	}
	return err
}

// resolvePlatform turns a platform code (or id) into the UUID the API expects.

// resolvePlatform turns a platform code (or id) into the UUID the API expects.
func resolvePlatform(ctx context.Context, client *iamctl.Client, ref string) (string, error) {
	var page struct {
		Items []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		} `json:"items"`
	}
	if err := client.GetJSON(ctx, "/api/v1/me/platforms", &page); err != nil {
		return "", fmt.Errorf("list your platforms: %w", err)
	}
	for _, p := range page.Items {
		if p.ID == ref || strings.EqualFold(p.Code, ref) {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("platform %q is not one you administer", ref)
}
