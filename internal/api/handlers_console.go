package api

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
)

// The personal console: what a signed-in person can see about their own
// sign-ins. It is built from Keycloak sessions (which carry the client list and
// the last access) plus the audit trail, and it never reads another account.

// myApplication is one client (web app) the person has signed into.
type myApplication struct {
	ClientID   string    `json:"client_id"`
	Name       string    `json:"name"`
	Platform   string    `json:"platform,omitempty"`
	LastAccess time.Time `json:"last_access"`
	Sessions   int       `json:"sessions"`
	IPs        []string  `json:"ips,omitempty"`
}

// listMyApplications aggregates the caller's sessions per client.
func (s *Server) listMyApplications(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	kcID, err := s.keycloakUserID(r.Context(), user)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	sessions, err := s.keycloak.Sessions(r.Context(), kcID)
	if err != nil {
		s.sessionError(w, err)
		return
	}

	byClient := map[string]*myApplication{}
	for _, sess := range sessions {
		for _, clientID := range sess.Clients {
			if clientID == "" {
				continue
			}
			if !s.appVisibleToToken(r, clientID) {
				continue
			}
			app, exists := byClient[clientID]
			if !exists {
				app = &myApplication{ClientID: clientID, Name: clientLabel(r, s, clientID)}
				byClient[clientID] = app
			}
			app.Sessions++
			if sess.LastAccess.After(app.LastAccess) {
				app.LastAccess = sess.LastAccess
			}
			if ip := strings.TrimSpace(sess.IPAddress); ip != "" && !containsString(app.IPs, ip) {
				app.IPs = append(app.IPs, ip)
			}
		}
	}

	items := make([]*myApplication, 0, len(byClient))
	for _, app := range byClient {
		items = append(items, app)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].LastAccess.After(items[j].LastAccess) })
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

// listMyActivity returns the audit entries about the caller: things they did
// (actor) or things that happened to their account (subject).
func (s *Server) listMyActivity(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	items, err := s.store.ListAuditForUser(r.Context(), user.ID, user.Username, 20)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// signOutMyApplication ends every session that holds a given client, which is
// what "sign out of this app" means to a person.
func (s *Server) signOutMyApplication(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	clientID := strings.TrimSpace(chi.URLParam(r, "clientId"))
	if clientID == "" {
		writeError(w, http.StatusBadRequest, "invalid_id", "clientId is required")
		return
	}
	if !s.appVisibleToToken(r, clientID) {
		writeError(w, http.StatusForbidden, "forbidden", "this token is limited to other platforms")
		return
	}
	kcID, err := s.keycloakUserID(r.Context(), user)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	sessions, err := s.keycloak.Sessions(r.Context(), kcID)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	signedOut := 0
	for _, sess := range sessions {
		if !containsString(sess.Clients, clientID) {
			continue
		}
		if err := s.keycloak.LogoutSession(r.Context(), sess.ID); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
			s.sessionError(w, err)
			return
		}
		signedOut++
	}
	_ = s.store.RecordAudit(r.Context(), authn.Actor(r.Context()), "USER_APP_SIGNED_OUT", "USER", user.ID,
		map[string]any{"client_id": clientID, "sessions": signedOut})
	writeJSON(w, http.StatusOK, map[string]any{"client_id": clientID, "signed_out": signedOut})
}
