// Package keycloak wraps the small part of the Keycloak Admin API that IAM needs
// for session visibility and forced logout.
package keycloak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrNotFound is returned when the user or session does not exist.
	ErrNotFound = errors.New("keycloak: not found")
	// ErrUnauthorized is returned when the admin credentials are rejected.
	ErrUnauthorized = errors.New("keycloak: unauthorized")
)

// Config holds the admin credentials and target realm.
type Config struct {
	BaseURL      string // e.g. http://127.0.0.1:18081/auth
	Realm        string // realm whose sessions are managed, e.g. main
	AdminRealm   string // realm used for the password grant, usually master
	ClientID     string // service account client (preferred)
	ClientSecret string
	Username     string // fallback: admin user in AdminRealm
	Password     string
	HTTP         *http.Client
}

// Admin talks to the Keycloak Admin API.
type Admin struct {
	cfg   Config
	token string
	exp   time.Time
}

// New validates the configuration. It returns (nil, nil) when the admin API is
// not configured, so callers can degrade gracefully.
func New(cfg Config) (*Admin, error) {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.BaseURL == "" {
		return nil, nil
	}
	if cfg.Realm == "" {
		cfg.Realm = "main"
	}
	if cfg.AdminRealm == "" {
		cfg.AdminRealm = "master"
	}
	hasClient := cfg.ClientID != "" && cfg.ClientSecret != ""
	hasUser := cfg.Username != "" && cfg.Password != ""
	if !hasClient && !hasUser {
		return nil, fmt.Errorf("keycloak admin: either client credentials or username/password are required")
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	return &Admin{cfg: cfg}, nil
}

func (a *Admin) Realm() string { return a.cfg.Realm }

func (a *Admin) tokenURL() string {
	realm := a.cfg.AdminRealm
	if a.cfg.ClientID != "" && a.cfg.ClientSecret != "" {
		// A confidential client lives in the target realm (where it was created).
		realm = a.cfg.Realm
	}
	return a.cfg.BaseURL + "/realms/" + realm + "/protocol/openid-connect/token"
}

// accessToken returns a cached admin token, refreshing when needed.
func (a *Admin) accessToken(ctx context.Context) (string, error) {
	if a.token != "" && time.Now().Before(a.exp.Add(-30*time.Second)) {
		return a.token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	if a.cfg.ClientID != "" && a.cfg.ClientSecret != "" {
		form.Set("client_id", a.cfg.ClientID)
		form.Set("client_secret", a.cfg.ClientSecret)
	} else {
		form.Set("grant_type", "password")
		form.Set("client_id", "admin-cli")
		form.Set("username", a.cfg.Username)
		form.Set("password", a.cfg.Password)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.cfg.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("keycloak token: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("keycloak token: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.AccessToken == "" {
		return "", fmt.Errorf("keycloak token: invalid response")
	}
	ttl := payload.ExpiresIn
	if ttl <= 0 {
		ttl = 60
	}
	a.token = payload.AccessToken
	a.exp = time.Now().Add(time.Duration(ttl) * time.Second)
	return a.token, nil
}

func (a *Admin) do(ctx context.Context, method, path string, out any) error {
	token, err := a.accessToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, a.cfg.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.cfg.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("keycloak admin: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrUnauthorized
	case resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated:
		if out != nil && len(raw) > 0 {
			if err := json.Unmarshal(raw, out); err != nil {
				return fmt.Errorf("keycloak admin: decode: %w", err)
			}
		}
		return nil
	default:
		return fmt.Errorf("keycloak admin %s %s: HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
}

func (a *Admin) doJSON(ctx context.Context, method, path string, body any, out any) error {
	token, err := a.accessToken(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, a.cfg.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.cfg.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("keycloak admin: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrUnauthorized
	case resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated:
		if out != nil && len(respBody) > 0 {
			return json.Unmarshal(respBody, out)
		}
		return nil
	default:
		return fmt.Errorf("keycloak admin %s %s: HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
}
