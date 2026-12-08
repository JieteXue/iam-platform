package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
)

func (s *Server) listUserSessions(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.listSessionsFor(w, r, user)
}

// logoutUser terminates all Keycloak sessions of a user.
func (s *Server) logoutUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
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
	_ = s.store.RecordAudit(r.Context(), authn.Actor(r.Context()), "USER_LOGGED_OUT", "USER", user.ID,
		map[string]any{"username": user.Username, "sessions": len(sessions), "keycloak_user_id": kcID})
	writeJSON(w, http.StatusOK, map[string]any{"user_id": user.ID, "logged_out_sessions": len(sessions)})
}

// logoutUserSession terminates one session of a user (ownership verified).
func (s *Server) logoutUserSession(w http.ResponseWriter, r *http.Request) {
	if !s.requireKeycloakAdmin(w) {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	sessionID := strings.TrimSpace(chi.URLParam(r, "sessionId"))
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "invalid_id", "sessionId is required")
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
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
		writeError(w, http.StatusNotFound, "not_found", "session not found for this user")
		return
	}
	if err := s.keycloak.LogoutSession(r.Context(), sessionID); err != nil {
		s.sessionError(w, err)
		return
	}
	_ = s.store.RecordAudit(r.Context(), authn.Actor(r.Context()), "USER_SESSION_LOGGED_OUT", "USER", user.ID,
		map[string]any{"username": user.Username, "session_id": sessionID})
	w.WriteHeader(http.StatusNoContent)
}
