package iamctl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TokenSource provides the bearer token for a request.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// StaticToken is a pre-issued token.
type StaticToken string

func (t StaticToken) Token(context.Context) (string, error) { return string(t), nil }

// ClientCredentials exchanges client_id/client_secret at the token endpoint and
// caches the token for the lifetime of the process.
type ClientCredentials struct {
	TokenURL     string
	ClientID     string
	ClientSecret string
	HTTP         *http.Client

	token   string
	expires time.Time
}

func (c *ClientCredentials) Token(ctx context.Context) (string, error) {
	if c.token != "" && time.Now().Before(c.expires.Add(-30*time.Second)) {
		return c.token, nil
	}
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {c.ClientID},
		"client_secret": {c.ClientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http().Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token endpoint returned %d: %s", resp.StatusCode, truncate(raw))
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.AccessToken == "" {
		return "", fmt.Errorf("token response has no access_token")
	}
	ttl := payload.ExpiresIn
	if ttl <= 0 {
		ttl = 60
	}
	c.token = payload.AccessToken
	c.expires = time.Now().Add(time.Duration(ttl) * time.Second)
	return c.token, nil
}

func (c *ClientCredentials) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// Client talks to the IAM HTTP API.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Token   TokenSource // nil for anonymous endpoints
	// Headers are applied to every request (e.g. X-IAM-Dev-User in dev mode).
	Headers map[string]string
}

func NewClient(baseURL string, token TokenSource) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		Token:   token,
	}
}

// GetJSON performs a GET and decodes the JSON body. It is used for lookups such
// as turning a platform code into its id.
func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	res, err := c.Execute(ctx, Command{Method: http.MethodGet, Path: path, Expect: []int{http.StatusOK}}, nil, nil, "", true)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(res.Body, out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

// Result is one executed request.
type Result struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body,omitempty"`
}

// StatusError is returned when the server answers with an unexpected status.
type StatusError struct {
	Status  int
	Code    string
	Message string
	Body    json.RawMessage
}

func (e *StatusError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("HTTP %d %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, truncate(e.Body))
}

// Execute resolves the catalog command and performs the request.
// rawBody overrides the catalog body entirely; sets are dot-path assignments.
func (c *Client) Execute(ctx context.Context, cmd Command, params map[string]string, sets []string, rawBody string, allowPlaceholders bool) (Result, error) {
	return c.ExecuteQuery(ctx, cmd, params, sets, rawBody, allowPlaceholders, nil)
}

// ExecuteQuery is Execute plus query-string parameters, so filtered and
// paginated reads (?q=…&limit=…) are usable from the command line.
func (c *Client) ExecuteQuery(ctx context.Context, cmd Command, params map[string]string, sets []string, rawBody string, allowPlaceholders bool, query map[string]string) (Result, error) {
	path, err := ResolvePath(cmd.Path, params)
	if err != nil {
		return Result{}, err
	}
	if len(query) > 0 {
		vals := url.Values{}
		for k, v := range query {
			vals.Set(k, v)
		}
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + vals.Encode()
	}

	var body any
	switch {
	case strings.TrimSpace(rawBody) != "":
		var parsed any
		if err := json.Unmarshal([]byte(rawBody), &parsed); err != nil {
			return Result{}, fmt.Errorf("--body must be valid JSON: %w", err)
		}
		body = parsed
	case cmd.Body != nil:
		merged, err := ApplySets(cmd.Body, sets)
		if err != nil {
			return Result{}, err
		}
		if left := UnresolvedPlaceholders(merged); len(left) > 0 && !allowPlaceholders {
			return Result{}, fmt.Errorf("body still has placeholders %v; pass --set or --body", left)
		}
		body = merged
	case len(sets) > 0:
		merged, err := ApplySets(nil, sets)
		if err != nil {
			return Result{}, err
		}
		body = merged
	}

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return Result{}, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, cmd.Method, c.BaseURL+path, reader)
	if err != nil {
		return Result{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	if c.Token != nil {
		token, err := c.Token.Token(ctx)
		if err != nil {
			return Result{}, err
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	result := Result{Method: cmd.Method, Path: path, Status: resp.StatusCode, Body: raw}

	expected := cmd.Expect
	if len(expected) == 0 {
		expected = []int{http.StatusOK}
	}
	for _, want := range expected {
		if resp.StatusCode == want {
			return result, nil
		}
	}
	statusErr := &StatusError{Status: resp.StatusCode, Body: raw}
	var apiErr struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &apiErr) == nil {
		statusErr.Code = apiErr.Error.Code
		statusErr.Message = apiErr.Error.Message
	}
	return result, statusErr
}

func truncate(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
