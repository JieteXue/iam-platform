package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

// batchOp is one step of a batch: the same inputs as a single `call`, plus
// name-based resolution so an agent can chain steps without intermediate reads.
type batchOp struct {
	ID       string            `json:"id"`
	Platform string            `json:"platform"`
	Group    string            `json:"group"`
	User     string            `json:"user"`
	Param    map[string]string `json:"param"`
	Set      map[string]string `json:"set"`
	Query    map[string]string `json:"query"`
	Body     any               `json:"body"`
	Yes      bool              `json:"yes"`
}

type batchResult struct {
	ID     string          `json:"id"`
	OK     bool            `json:"ok"`
	DryRun bool            `json:"dry_run,omitempty"`
	Status int             `json:"status,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func runBatch(args []string) error {
	// Batch reads a JSON array from --file, the first positional arg (a path or
	// '-'), or stdin. It is always machine output (a JSON array of results).
	var path string
	var cont, dryRun, yes bool
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--continue" || a == "-c":
			cont = true
		case a == "--dry-run":
			dryRun = true
		case a == "--yes" || a == "-y":
			yes = true
		case a == "--file" || a == "-f":
			i++
			if i >= len(args) {
				return fmt.Errorf("--file needs a path")
			}
			path = args[i]
		case strings.HasPrefix(a, "--file="):
			path = strings.TrimPrefix(a, "--file=")
		case strings.HasPrefix(a, "-"):
			// base/token/timeout etc. are read from env; ignore unknown flags.
			continue
		default:
			rest = append(rest, a)
		}
	}
	if path == "" && len(rest) > 0 {
		path = rest[0]
	}
	var raw []byte
	var err error
	if path == "" || path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return fmt.Errorf("read batch: %w", err)
	}
	var ops []batchOp
	if err := json.Unmarshal(raw, &ops); err != nil {
		return fmt.Errorf("parse batch (need a JSON array): %w", err)
	}

	cf := &commonFlags{
		base:     env("IAM_BASE", "http://localhost:8080"),
		token:    os.Getenv("IAM_TOKEN"),
		clientID: os.Getenv("IAM_OPS_CLIENT_ID"),
		secret:   os.Getenv("IAM_OPS_CLIENT_SECRET"),
		tokenURL: os.Getenv("IAM_TOKEN_URL"),
		timeout:  30 * time.Second,
	}
	client, err := cf.client(true)
	if err != nil {
		return err
	}
	cat, err := iamctl.Load("")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cf.timeout)
	defer cancel()

	results := make([]batchResult, 0, len(ops))
	var firstErr error
	for _, op := range ops {
		res := runBatchOp(ctx, cat, client, cf.base, op, dryRun, yes)
		results = append(results, res)
		if !res.OK && firstErr == nil {
			if res.Error != "" {
				firstErr = fmt.Errorf("%s: %s", res.ID, res.Error)
			} else {
				firstErr = fmt.Errorf("%s: HTTP %d", res.ID, res.Status)
			}
			if !cont {
				break
			}
		}
	}
	_ = printJSON(results)
	return firstErr
}

func runBatchOp(ctx context.Context, cat *iamctl.Catalog, client *iamctl.Client, base string, op batchOp, dryRun, yes bool) batchResult {
	out := batchResult{ID: op.ID}
	cmd, err := cat.Get(op.ID)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	params := map[string]string{}
	for k, v := range op.Param {
		params[k] = v
	}
	needs := map[string]bool{}
	for _, name := range iamctl.PathParams(cmd.Path) {
		needs[name] = true
	}
	if needs["platformId"] && params["platformId"] == "" {
		ref := strings.TrimSpace(op.Platform)
		if ref != "" {
			id, e := resolvePlatform(ctx, client, ref)
			if e != nil {
				out.Error = e.Error()
				return out
			}
			params["platformId"] = id
		} else {
			id, e := autoPlatform(ctx, client)
			if e != nil {
				out.Error = e.Error()
				return out
			}
			params["platformId"] = id
		}
	}
	if needs["groupId"] && params["groupId"] == "" && strings.TrimSpace(op.Group) != "" {
		id, e := resolveGroup(ctx, client, params["platformId"], op.Group)
		if e != nil {
			out.Error = e.Error()
			return out
		}
		params["groupId"] = id
	}
	if needs["userId"] && params["userId"] == "" && strings.TrimSpace(op.User) != "" {
		id, e := resolveUser(ctx, client, params["platformId"], op.User)
		if e != nil {
			out.Error = e.Error()
			return out
		}
		params["userId"] = id
	}

	if iamctl.IsDestructive(cmd) && !yes && !op.Yes && !dryRun {
		out.Error = "destructive command needs \"yes\": true (or run with --yes)"
		return out
	}

	var rawBody string
	if op.Body != nil {
		b, _ := json.Marshal(op.Body)
		rawBody = string(b)
	}
	sets := make([]string, 0, len(op.Set))
	for k, v := range op.Set {
		sets = append(sets, k+"="+v)
	}

	if dryRun {
		out.OK = true
		out.DryRun = true
		return out
	}
	res, err := client.ExecuteQuery(ctx, cmd, params, sets, rawBody, false, op.Query)
	out.Status = res.Status
	out.Body = res.Body
	if err != nil {
		out.OK = false
		if se, ok := err.(*iamctl.StatusError); ok {
			out.Error = fmt.Sprintf("%s: %s", se.Code, se.Message)
		} else {
			out.Error = err.Error()
		}
		return out
	}
	out.OK = true
	return out
}
