package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Session is one active login session.
type Session struct {
	ID         string    `json:"id"`
	Username   string    `json:"username"`
	UserID     string    `json:"user_id"`
	IPAddress  string    `json:"ip_address,omitempty"`
	Start      time.Time `json:"start"`
	LastAccess time.Time `json:"last_access"`
	Clients    []string  `json:"clients,omitempty"`
}

type rawSession struct {
	ID         string                     `json:"id"`
	Username   string                     `json:"username"`
	UserID     string                     `json:"userId"`
	IPAddress  string                     `json:"ipAddress"`
	Start      int64                      `json:"start"`
	LastAccess int64                      `json:"lastAccess"`
	Clients    map[string]json.RawMessage `json:"clients"`
}

// Sessions lists active sessions of a Keycloak user id.
func (a *Admin) Sessions(ctx context.Context, userID string) ([]Session, error) {
	var raw []rawSession
	path := fmt.Sprintf("/admin/realms/%s/users/%s/sessions", a.cfg.Realm, url.PathEscape(userID))
	if err := a.do(ctx, http.MethodGet, path, &raw); err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(raw))
	for _, r := range raw {
		s := Session{
			ID:         r.ID,
			Username:   r.Username,
			UserID:     r.UserID,
			IPAddress:  r.IPAddress,
			Start:      time.UnixMilli(r.Start).UTC(),
			LastAccess: time.UnixMilli(r.LastAccess).UTC(),
		}
		// Keycloak sends {internal-client-id: public-clientId}. The public id is
		// what people and our own lookups speak, so prefer it and fall back to
		// the key when the value is empty.
		for key, raw := range r.Clients {
			var publicID string
			_ = json.Unmarshal(raw, &publicID)
			if publicID != "" {
				s.Clients = append(s.Clients, publicID)
			} else if key != "" {
				s.Clients = append(s.Clients, key)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// LogoutUser terminates all sessions of a user.
func (a *Admin) LogoutUser(ctx context.Context, userID string) error {
	return a.do(ctx, http.MethodPost, fmt.Sprintf("/admin/realms/%s/users/%s/logout", a.cfg.Realm, url.PathEscape(userID)), nil)
}

// LogoutSession terminates one session by its id.
func (a *Admin) LogoutSession(ctx context.Context, sessionID string) error {
	return a.do(ctx, http.MethodDelete, fmt.Sprintf("/admin/realms/%s/sessions/%s", a.cfg.Realm, url.PathEscape(sessionID)), nil)
}
