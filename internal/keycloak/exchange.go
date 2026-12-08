package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ExchangeUserToken mints a short-lived access token that represents `subject`
// (a Keycloak user id) for `audience` (a client id), using the admin service
// account's token-exchange (impersonation) permission. It is how IAM acts on a
// user's behalf against a platform's existing API.
func (a *Admin) ExchangeUserToken(ctx context.Context, subject, audience string) (string, time.Duration, error) {
	subject = strings.TrimSpace(subject)
	audience = strings.TrimSpace(audience)
	if subject == "" || audience == "" {
		return "", 0, fmt.Errorf("token exchange needs a subject and an audience")
	}
	self, err := a.accessToken(ctx)
	if err != nil {
		return "", 0, err
	}
	form := url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"client_id":          {a.cfg.ClientID},
		"client_secret":      {a.cfg.ClientSecret},
		"subject_token":      {self},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
		"requested_subject":  {subject},
		"audience":           {audience},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.cfg.HTTP.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("token exchange: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("token exchange: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.AccessToken == "" {
		return "", 0, fmt.Errorf("token exchange: invalid response")
	}
	ttl := payload.ExpiresIn
	if ttl <= 0 {
		ttl = 60
	}
	return payload.AccessToken, time.Duration(ttl) * time.Second, nil
}
