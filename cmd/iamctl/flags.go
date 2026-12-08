package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

type commonFlags struct {
	base     string
	token    string
	clientID string
	secret   string
	tokenURL string
	catalog  string
	jsonOut  bool
	timeout  time.Duration
	noAuth   bool
	headers  multiFlag
}

func addCommon(fs *flag.FlagSet) *commonFlags {
	c := &commonFlags{}
	fs.StringVar(&c.base, "base", env("IAM_BASE", "http://localhost:8080"), "IAM base URL")
	fs.StringVar(&c.token, "token", os.Getenv("IAM_TOKEN"), "static bearer token")
	fs.StringVar(&c.clientID, "client-id", os.Getenv("IAM_OPS_CLIENT_ID"), "OAuth client id")
	fs.StringVar(&c.secret, "client-secret", os.Getenv("IAM_OPS_CLIENT_SECRET"), "OAuth client secret")
	fs.StringVar(&c.tokenURL, "token-url", os.Getenv("IAM_TOKEN_URL"), "OAuth token endpoint")
	fs.StringVar(&c.catalog, "catalog", os.Getenv("IAMCTL_CATALOG"), "catalog file (default embedded)")
	fs.BoolVar(&c.jsonOut, "json", false, "machine-readable output")
	fs.DurationVar(&c.timeout, "timeout", 30*time.Second, "overall timeout")
	fs.BoolVar(&c.noAuth, "no-auth", false, "send no Authorization header (dev mode)")
	fs.Var(&c.headers, "header", "extra header name=value (repeatable)")
	return c
}

func (c *commonFlags) client(requireToken bool) (*iamctl.Client, error) {
	var token iamctl.TokenSource
	if c.noAuth {
		requireToken = false
	}
	switch {
	case c.noAuth:
		token = nil
	case strings.TrimSpace(c.token) != "":
		token = iamctl.StaticToken(c.token)
	case c.clientID != "" && c.secret != "" && c.tokenURL != "":
		token = &iamctl.ClientCredentials{TokenURL: c.tokenURL, ClientID: c.clientID, ClientSecret: c.secret}
	case requireToken:
		return nil, fmt.Errorf("no credentials: set IAM_TOKEN or IAM_OPS_CLIENT_ID/IAM_OPS_CLIENT_SECRET/IAM_TOKEN_URL")
	}
	client := iamctl.NewClient(c.base, token)
	if len(c.headers) > 0 {
		headers, err := c.headers.Map()
		if err != nil {
			return nil, err
		}
		client.Headers = headers
	}
	return client, nil
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func (m multiFlag) Map() (map[string]string, error) {
	out := map[string]string{}
	for _, raw := range m {
		key, value, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("invalid parameter %q, want name=value", raw)
		}
		out[strings.TrimSpace(key)] = value
	}
	return out, nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printBody(raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var out any
	if json.Unmarshal(raw, &out) == nil {
		encoded, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(encoded))
		return
	}
	fmt.Println(string(raw))
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
