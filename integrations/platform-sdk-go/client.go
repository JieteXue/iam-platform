package iamclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	// BaseURL is the IAM origin, for example https://iam.example.com
	BaseURL string
	// TokenSource is optional if the IAM deployment runs in dev mode.
	TokenSource TokenSource
	HTTPClient  *http.Client
}

type Client struct {
	baseURL     string
	tokenSource TokenSource
	httpClient  *http.Client
}

func New(cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("iamclient: BaseURL is required")
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{baseURL: base, tokenSource: cfg.TokenSource, httpClient: httpClient}, nil
}

// Meta fetches /api/v1/meta (public) to verify connectivity and limits.
func (c *Client) Meta(ctx context.Context) (Meta, error) {
	var meta Meta
	if err := c.get(ctx, "/api/v1/meta", &meta); err != nil {
		return meta, err
	}
	return meta, nil
}

// ResolveIdentity maps a Keycloak (issuer, subject) pair to an IAM user.
func (c *Client) ResolveIdentity(ctx context.Context, issuer, subject string) (ResolvedUser, error) {
	var out ResolvedUser
	err := c.post(ctx, "/api/v1/identity/resolve", map[string]string{"issuer": issuer, "subject": subject}, &out)
	return out, err
}

// Check asks IAM whether a user may perform an action on a resource.
func (c *Client) Check(ctx context.Context, req CheckRequest) (Decision, error) {
	var decision Decision
	if err := c.post(ctx, "/api/v1/authorization/check", req, &decision); err != nil {
		return decision, err
	}
	decision.CheckedAt = time.Now().UTC()
	return decision, nil
}

// CheckBatch checks up to 100 requests in one round trip.
func (c *Client) CheckBatch(ctx context.Context, requests []CheckRequest) ([]Decision, error) {
	if len(requests) == 0 {
		return nil, fmt.Errorf("iamclient: at least one check is required")
	}
	if len(requests) > 100 {
		return nil, fmt.Errorf("iamclient: at most 100 checks per batch")
	}
	var payload struct {
		Items []Decision `json:"items"`
	}
	if err := c.post(ctx, "/api/v1/authorization/check-batch", map[string]any{"checks": requests}, &payload); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range payload.Items {
		payload.Items[i].CheckedAt = now
	}
	return payload.Items, nil
}

// APIError is returned for non-2xx IAM responses.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("iamclient: %s (%d): %s", e.Code, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("iamclient: HTTP %d: %s", e.StatusCode, e.Message)
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	if c.tokenSource != nil {
		token, err := c.tokenSource.Token(ctx)
		if err != nil {
			return err
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("iamclient: request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apiError(resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("iamclient: decode response: %w", err)
		}
	}
	return nil
}

func apiError(status int, raw []byte) error {
	var apiErr struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &apiErr)
	return &APIError{StatusCode: status, Code: apiErr.Error.Code, Message: apiErr.Error.Message}
}

func (c *Client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("iamclient: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.tokenSource != nil {
		token, err := c.tokenSource.Token(ctx)
		if err != nil {
			return err
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("iamclient: request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apiError(resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("iamclient: decode response: %w", err)
		}
	}
	return nil
}
