// Package openfga is a small client for the OpenFGA HTTP API used by IAM's
// relation projection worker.
package openfga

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

type Tuple struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

type Client struct {
	baseURL    string
	storeID    string
	modelID    string
	httpClient *http.Client
}

func New(apiURL, storeID, modelID string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{
		baseURL:    strings.TrimRight(apiURL, "/"),
		storeID:    storeID,
		modelID:    modelID,
		httpClient: httpClient,
	}
}

// Write applies writes and deletes in one OpenFGA transaction (batched at 100).
func (c *Client) Write(ctx context.Context, writes, deletes []Tuple) error {
	for start := 0; start < len(writes) || start < len(deletes); start += 100 {
		batchWrites := slice(writes, start, start+100)
		batchDeletes := slice(deletes, start, start+100)
		if len(batchWrites) == 0 && len(batchDeletes) == 0 {
			continue
		}
		body := map[string]any{"authorization_model_id": c.modelID}
		if len(batchWrites) > 0 {
			body["writes"] = map[string]any{"tuple_keys": batchWrites}
		}
		if len(batchDeletes) > 0 {
			body["deletes"] = map[string]any{"tuple_keys": batchDeletes}
		}
		if err := c.post(ctx, fmt.Sprintf("/stores/%s/write", c.storeID), body, nil); err != nil {
			// Duplicate writes / missing deletes are benign in an at-least-once
			// projection pipeline.
			msg := strings.ToLower(err.Error())
			if strings.Contains(msg, "already exists") || strings.Contains(msg, "does not exist") {
				continue
			}
			return err
		}
	}
	return nil
}

func (c *Client) Check(ctx context.Context, user, relation, object string) (bool, error) {
	body := map[string]any{
		"authorization_model_id": c.modelID,
		"tuple_key": map[string]string{
			"user":     user,
			"relation": relation,
			"object":   object,
		},
	}
	var out struct {
		Allowed bool `json:"allowed"`
	}
	if err := c.post(ctx, fmt.Sprintf("/stores/%s/check", c.storeID), body, &out); err != nil {
		return false, err
	}
	return out.Allowed, nil
}

func (c *Client) post(ctx context.Context, path string, in, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("openfga: request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("openfga: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out != nil && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("openfga: decode response: %w", err)
		}
	}
	return nil
}

// CreateStore creates a store and returns its id. Used by deployment tooling.
func CreateStore(ctx context.Context, apiURL, name string, httpClient *http.Client) (string, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	raw, _ := json.Marshal(map[string]string{"name": name})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(apiURL, "/")+"/stores", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("openfga: create store HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// WriteModel writes an authorization model and returns its id.
func WriteModel(ctx context.Context, apiURL, storeID string, model json.RawMessage, httpClient *http.Client) (string, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/stores/%s/authorization-models", strings.TrimRight(apiURL, "/"), storeID),
		bytes.NewReader(model))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("openfga: write model HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		AuthorizationModelID string `json:"authorization_model_id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	return out.AuthorizationModelID, nil
}

func slice(in []Tuple, start, end int) []Tuple {
	if start >= len(in) {
		return nil
	}
	if end > len(in) {
		end = len(in)
	}
	return in[start:end]
}
