package keycloak

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// WebClientSpec is the OIDC client a platform signs users in with.
type WebClientSpec struct {
	ClientID       string
	RedirectURIs   []string
	WebOrigins     []string
	PostLogoutURIs []string
}

// EnsureWebClient creates (or updates) the confidential, Standard-Flow-only
// client with PKCE S256 that a platform uses for browser login, and returns its
// secret. Re-running with the same spec only refreshes the allowlists.
func (a *Admin) EnsureWebClient(ctx context.Context, spec WebClientSpec) (secret string, created bool, err error) {
	if strings.TrimSpace(spec.ClientID) == "" {
		return "", false, fmt.Errorf("keycloak admin: client id is required")
	}
	id, found, err := a.findClientID(ctx, spec.ClientID)
	if err != nil {
		return "", false, err
	}
	rep := map[string]any{
		"clientId":                  spec.ClientID,
		"enabled":                   true,
		"publicClient":              false,
		"standardFlowEnabled":       true,
		"implicitFlowEnabled":       false,
		"directAccessGrantsEnabled": false,
		"serviceAccountsEnabled":    false,
		"redirectUris":              spec.RedirectURIs,
		"webOrigins":                spec.WebOrigins,
		"attributes": map[string]string{
			"pkce.code.challenge.method": "S256",
			"post.logout.redirect.uris":  strings.Join(spec.PostLogoutURIs, "##"),
		},
	}
	if !found {
		if err := a.doJSON(ctx, http.MethodPost, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients", rep, nil); err != nil {
			return "", false, err
		}
		created = true
		id, found, err = a.findClientID(ctx, spec.ClientID)
		if err != nil {
			return "", true, err
		}
		if !found {
			return "", true, fmt.Errorf("keycloak admin: client %q missing after create", spec.ClientID)
		}
	} else if err := a.doJSON(ctx, http.MethodPut, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(id), rep, nil); err != nil {
		return "", false, err
	}
	var sec struct {
		Value string `json:"value"`
	}
	if err := a.do(ctx, http.MethodGet, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(id)+"/client-secret", &sec); err != nil {
		return "", created, err
	}
	return sec.Value, created, nil
}

func (a *Admin) findClientID(ctx context.Context, clientID string) (string, bool, error) {
	var found []struct {
		ID string `json:"id"`
	}
	if err := a.do(ctx, http.MethodGet, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients?clientId="+url.QueryEscape(clientID), &found); err != nil {
		return "", false, err
	}
	if len(found) == 0 {
		return "", false, nil
	}
	return found[0].ID, true, nil
}

// WebClient is what a platform's login client looks like on the Keycloak side.
type WebClient struct {
	ClientID       string
	RedirectURIs   []string
	WebOrigins     []string
	PostLogoutURIs []string
	Secret         string
}

// GetWebClient reads the platform's login client; found=false when it does not
// exist yet (a platform can be created before its app is configured).
func (a *Admin) GetWebClient(ctx context.Context, clientID string) (wc WebClient, found bool, err error) {
	id, found, err := a.findClientID(ctx, clientID)
	if err != nil || !found {
		return wc, found, err
	}
	var rep struct {
		ClientID     string            `json:"clientId"`
		RedirectURIs []string          `json:"redirectUris"`
		WebOrigins   []string          `json:"webOrigins"`
		Attributes   map[string]string `json:"attributes"`
	}
	if err := a.do(ctx, http.MethodGet, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(id), &rep); err != nil {
		return wc, false, err
	}
	var sec struct {
		Value string `json:"value"`
	}
	if err := a.do(ctx, http.MethodGet, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(id)+"/client-secret", &sec); err != nil {
		return wc, false, err
	}
	wc = WebClient{
		ClientID:       rep.ClientID,
		RedirectURIs:   rep.RedirectURIs,
		WebOrigins:     rep.WebOrigins,
		PostLogoutURIs: splitList(rep.Attributes["post.logout.redirect.uris"]),
		Secret:         sec.Value,
	}
	return wc, true, nil
}

func splitList(v string) []string {
	if strings.TrimSpace(v) == "" {
		return []string{}
	}
	parts := strings.Split(v, "##")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && p != "+" {
			out = append(out, p)
		}
	}
	return out
}

// RotateClientSecret issues a new secret for an existing client.
func (a *Admin) RotateClientSecret(ctx context.Context, clientID string) (string, error) {
	id, found, err := a.findClientID(ctx, clientID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNotFound
	}
	if err := a.doJSON(ctx, http.MethodPost, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(id)+"/client-secret", map[string]any{}, nil); err != nil {
		return "", err
	}
	var sec struct {
		Value string `json:"value"`
	}
	if err := a.do(ctx, http.MethodGet, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(id)+"/client-secret", &sec); err != nil {
		return "", err
	}
	return sec.Value, nil
}

// ClientID looks a client up by its internal id and returns the public clientId.
// Sessions occasionally carry the internal id, which is not human readable.
func (a *Admin) ClientID(ctx context.Context, internalID string) (string, error) {
	var rep struct {
		ClientID string `json:"clientId"`
	}
	if err := a.do(ctx, http.MethodGet, "/admin/realms/"+url.PathEscape(a.cfg.Realm)+"/clients/"+url.PathEscape(internalID), &rep); err != nil {
		return "", err
	}
	return rep.ClientID, nil
}
