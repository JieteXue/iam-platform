// Package github is a tiny GitHub OAuth + REST client for the star feature.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	AuthorizeURL = "https://github.com/login/oauth/authorize"
	TokenURL     = "https://github.com/login/oauth/access_token"
	APIBase      = "https://api.github.com"
	Scope        = "read:user public_repo"
)

// User is the subset of /user we keep.
type User struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
	HTMLURL   string `json:"html_url"`
}

// Token is an OAuth token exchange result.
type Token struct {
	AccessToken      string
	RefreshToken     string
	Scope            string
	ExpiresIn        int
	RefreshExpiresIn int
	TokenType        string
}

// APIError carries the GitHub status so callers can map it to IAM errors.
type APIError struct {
	Status  int
	Body    string
	Headers http.Header
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github: %d %s", e.Status, strings.TrimSpace(e.Body))
}

// RateLimited reports a 403/429 with the rate-limit budget exhausted.
func (e *APIError) RateLimited() bool {
	return (e.Status == 403 || e.Status == 429) && e.Headers.Get("X-RateLimit-Remaining") == "0"
}

// SSORequired reports a 403 about SAML SSO authorization.
func (e *APIError) SSORequired() bool {
	return e.Status == 403 && strings.Contains(strings.ToLower(e.Body), "saml")
}

// Client talks to GitHub with per-user tokens.
type Client struct {
	ClientID     string
	ClientSecret string
	HTTP         *http.Client
}

func New(clientID, clientSecret string) *Client {
	return &Client{ClientID: clientID, ClientSecret: clientSecret, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (c *Client) Configured() bool { return c != nil && c.ClientID != "" && c.ClientSecret != "" }

func (c *Client) AuthorizeURL(state, redirectURI string) string {
	q := url.Values{}
	q.Set("client_id", c.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", Scope)
	q.Set("state", state)
	q.Set("allow_signup", "false")
	return AuthorizeURL + "?" + q.Encode()
}

func (c *Client) tokenRequest(ctx context.Context, form url.Values) (Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Token{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return Token{}, fmt.Errorf("github token: %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var raw struct {
		AccessToken      string `json:"access_token"`
		RefreshToken     string `json:"refresh_token"`
		Scope            string `json:"scope"`
		ExpiresIn        int    `json:"expires_in"`
		RefreshExpiresIn int    `json:"refresh_expires_in"`
		TokenType        string `json:"token_type"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Token{}, err
	}
	if raw.Error != "" {
		return Token{}, fmt.Errorf("github token: %s %s", raw.Error, raw.ErrorDescription)
	}
	if raw.AccessToken == "" {
		return Token{}, errors.New("github token: empty access token")
	}
	return Token{
		AccessToken: raw.AccessToken, RefreshToken: raw.RefreshToken, Scope: raw.Scope,
		ExpiresIn: raw.ExpiresIn, RefreshExpiresIn: raw.RefreshExpiresIn, TokenType: raw.TokenType,
	}, nil
}

func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (Token, error) {
	form := url.Values{}
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	return c.tokenRequest(ctx, form)
}

func (c *Client) Refresh(ctx context.Context, refreshToken string) (Token, error) {
	form := url.Values{}
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	return c.tokenRequest(ctx, form)
}

func (c *Client) do(ctx context.Context, method, token, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, APIBase+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	return c.HTTP.Do(req)
}

func (c *Client) apiError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &APIError{Status: resp.StatusCode, Body: string(body), Headers: resp.Header}
}

func (c *Client) User(ctx context.Context, token string) (User, error) {
	resp, err := c.do(ctx, http.MethodGet, token, "/user")
	if err != nil {
		return User{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return User{}, c.apiError(resp)
	}
	var u User
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return User{}, err
	}
	return u, nil
}

func (c *Client) Star(ctx context.Context, token, owner, repo string) error {
	resp, err := c.do(ctx, http.MethodPut, token, "/user/starred/"+url.PathEscape(owner)+"/"+url.PathEscape(repo))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return c.apiError(resp)
	}
	return nil
}

func (c *Client) Unstar(ctx context.Context, token, owner, repo string) error {
	resp, err := c.do(ctx, http.MethodDelete, token, "/user/starred/"+url.PathEscape(owner)+"/"+url.PathEscape(repo))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return c.apiError(resp)
	}
	return nil
}

func (c *Client) IsStarred(ctx context.Context, token, owner, repo string) (bool, error) {
	resp, err := c.do(ctx, http.MethodGet, token, "/user/starred/"+url.PathEscape(owner)+"/"+url.PathEscape(repo))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, c.apiError(resp)
	}
}

// ParseRepo splits "owner/name"; it rejects empty halves.
func ParseRepo(raw string) (string, string, error) {
	parts := strings.SplitN(strings.TrimSpace(raw), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", errors.New("repo must be owner/name")
	}
	return parts[0], parts[1], nil
}

var _ = strconv.Itoa
