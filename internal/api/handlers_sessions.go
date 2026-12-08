package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
)

// requireKeycloakAdmin returns false (and writes 501) when the Keycloak admin
// client is not configured, so deployments without it keep working.
func (s *Server) requireKeycloakAdmin(w http.ResponseWriter) bool {
	if s.keycloak == nil {
		writeError(w, http.StatusNotImplemented, "not_configured",
			"session management is not configured (set KEYCLOAK_ADMIN_URL and credentials)")
		return false
	}
	return true
}

// keycloakUserID maps an IAM user to its Keycloak user id: via a bound identity
// first, then by username.
func (s *Server) keycloakUserID(ctx context.Context, user model.User) (string, error) {
	// Only an identity from the configured realm carries a Keycloak user id;
	// dev identities (issuer "dev") must not be used.
	if s.oidcIssuer != "" {
		identities, err := s.store.ListIdentities(ctx, user.ID)
		if err == nil {
			for _, id := range identities {
				if strings.TrimRight(id.Issuer, "/") == s.oidcIssuer && strings.TrimSpace(id.Subject) != "" {
					return id.Subject, nil
				}
			}
		}
	}
	return s.keycloak.FindUserID(ctx, user.Username)
}

func (s *Server) sessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, keycloak.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "keycloak user or session not found")
	case errors.Is(err, keycloak.ErrUnauthorized):
		writeError(w, http.StatusBadGateway, "keycloak_unauthorized",
			"keycloak rejected the admin credentials")
	default:
		writeError(w, http.StatusBadGateway, "keycloak_unavailable", err.Error())
	}
}

func (s *Server) listSessionsFor(w http.ResponseWriter, r *http.Request, user model.User) {
	rows, err := s.sessionRows(r, user, nil)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": user.ID, "username": user.Username, "realm": s.keycloak.Realm(),
		"items": rows, "total": len(rows),
	})
}

// --- self service ----------------------------------------------------------

func (s *Server) listMySessions(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	s.listSessionsFor(w, r, user)
}

func (s *Server) logoutMySessions(w http.ResponseWriter, r *http.Request) {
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
	sessions, _ := s.keycloak.Sessions(r.Context(), kcID)
	if err := s.keycloak.LogoutUser(r.Context(), kcID); err != nil {
		s.sessionError(w, err)
		return
	}
	_ = s.store.RecordAudit(r.Context(), authn.Actor(r.Context()), "USER_LOGGED_OUT_SELF", "USER", user.ID,
		map[string]any{"sessions": len(sessions)})
	writeJSON(w, http.StatusOK, map[string]any{"logged_out_sessions": len(sessions)})
}

func (s *Server) logoutMySession(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	sessionID := strings.TrimSpace(chi.URLParam(r, "sessionId"))
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "invalid_id", "sessionId is required")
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
	found := false
	for _, sess := range sessions {
		if sess.ID == sessionID {
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "session not found")
		return
	}
	if err := s.keycloak.LogoutSession(r.Context(), sessionID); err != nil {
		s.sessionError(w, err)
		return
	}
	_ = s.store.RecordAudit(r.Context(), authn.Actor(r.Context()), "USER_SESSION_LOGGED_OUT_SELF", "USER", user.ID,
		map[string]any{"session_id": sessionID})
	w.WriteHeader(http.StatusNoContent)
}

// recordSessionDevice remembers the browser behind the current Keycloak
// session. Keycloak sessions carry no User-Agent, so the portal sends
// X-Client-User-Agent on its API calls; the first call per session writes it
// once and later calls are skipped in memory. Failure is never fatal: the
// session list simply falls back to what Keycloak knows.
func (s *Server) recordSessionDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := authn.IdentityFrom(r.Context())
		ua := strings.TrimSpace(r.Header.Get("X-Client-User-Agent"))
		if id.SessionID != "" && ua != "" && id.Issuer != "" && id.Subject != "" {
			s.deviceMu.Lock()
			if s.deviceSeen == nil {
				s.deviceSeen = map[string]string{}
			}
			unchanged := s.deviceSeen[id.SessionID] == ua
			if !unchanged {
				s.deviceSeen[id.SessionID] = ua
			}
			s.deviceMu.Unlock()
			if !unchanged {
				if user, err := s.store.GetUserByIdentity(r.Context(), id.Issuer, id.Subject); err == nil {
					_ = s.store.RecordSessionDevice(r.Context(), user.ID, id.SessionID, ua)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sessionProbe caches "is this Keycloak session still there" for a short while.
type sessionProbe struct {
	until time.Time
	alive bool
}

// requireLiveSession makes "sign out this session" take effect for API calls
// too: a JWT stays cryptographically valid until it expires, so without this a
// device that was just signed out keeps working for the rest of the token's
// life. The check is cached per session id, so the cost is one admin call per
// session per 15 seconds. If Keycloak cannot be reached the token is allowed
// through — an IAM outage must not sign everybody out.
func (s *Server) requireLiveSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := authn.IdentityFrom(r.Context())
		if s.keycloak == nil || id.SessionID == "" || id.Subject == "" {
			next.ServeHTTP(w, r)
			return
		}
		now := time.Now()
		s.sessMu.Lock()
		probe, seen := s.sessProbes[id.SessionID]
		s.sessMu.Unlock()
		if !seen || now.After(probe.until) {
			alive, err := s.sessionAlive(r.Context(), id.Subject, id.SessionID)
			ttl := 15 * time.Second
			if err != nil {
				alive = true
				ttl = 5 * time.Second
			}
			probe = sessionProbe{until: now.Add(ttl), alive: alive}
			s.sessMu.Lock()
			if s.sessProbes == nil {
				s.sessProbes = map[string]sessionProbe{}
			}
			if len(s.sessProbes) > 5000 {
				for k, v := range s.sessProbes {
					if now.After(v.until) {
						delete(s.sessProbes, k)
					}
				}
			}
			s.sessProbes[id.SessionID] = probe
			s.sessMu.Unlock()
		}
		if !probe.alive {
			writeError(w, http.StatusUnauthorized, "session_ended", "this session has ended; sign in again")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sessionAlive(ctx context.Context, keycloakUserID, sessionID string) (bool, error) {
	sessions, err := s.keycloak.Sessions(ctx, keycloakUserID)
	if err != nil {
		return false, err
	}
	for _, sess := range sessions {
		if sess.ID == sessionID {
			return true, nil
		}
	}
	return false, nil
}
