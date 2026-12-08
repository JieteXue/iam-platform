package api

import (
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

// sessionRows renders one person's Keycloak sessions, scoped to what the
// calling token may see and to what keep (when given) accepts. Errors are
// returned so each caller can shape them.
func (s *Server) sessionRows(r *http.Request, user model.User, keep func(clientID string) bool) ([]map[string]any, error) {
	kcID, err := s.keycloakUserID(r.Context(), user)
	if err != nil {
		return nil, err
	}
	items, err := s.keycloak.Sessions(r.Context(), kcID)
	if err != nil {
		return nil, err
	}
	// Device names come from what the browser reported when it signed in
	// (Keycloak sessions carry no User-Agent), with login events as a fallback.
	agents := map[string]string{}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	if stored, err := s.store.SessionDevices(r.Context(), ids); err == nil {
		for id, ua := range stored {
			agents[id] = ua
		}
	}
	if events, err := s.keycloak.LoginEvents(r.Context(), kcID, 100); err == nil {
		for _, ev := range events {
			if ev.SessionID == "" {
				continue
			}
			if _, seen := agents[ev.SessionID]; seen {
				continue
			}
			if ua := ev.Details["user_agent"]; ua != "" {
				agents[ev.SessionID] = ua
			}
		}
	}
	devices := map[string]string{}
	for sid, ua := range agents {
		devices[sid] = userAgentDevice(ua)
	}
	current := authn.IdentityFrom(r.Context()).SessionID
	scoped := len(authn.IdentityFrom(r.Context()).TokenPlatforms) > 0
	// A session is kept only if the client filter (token scope and/or the
	// caller's own keep) leaves at least one app visible in it.
	filtered := scoped || keep != nil
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		// Session rows name the apps people know ("IAM console", the platform
		// name) rather than the raw client ids Keycloak stores.
		clientNames := make([]string, 0, len(item.Clients))
		for _, clientID := range item.Clients {
			// A platform-scoped token sees only the sessions that touch its own
			// platform; the apps are filtered too so no other client leaks.
			if scoped && !s.appVisibleToToken(r, clientID) {
				continue
			}
			if keep != nil && !keep(clientID) {
				continue
			}
			clientNames = append(clientNames, clientLabel(r, s, clientID))
		}
		if filtered && len(clientNames) == 0 {
			continue
		}
		out = append(out, map[string]any{
			"id": item.ID, "username": item.Username, "user_id": item.UserID,
			"ip_address": item.IPAddress, "start": item.Start, "last_access": item.LastAccess,
			"clients":    clientNames,
			"device":     devices[item.ID],
			"user_agent": agents[item.ID],
			"current":    current != "" && item.ID == current,
		})
	}
	return out, nil
}

// clientPlatformCode maps an OIDC client id to the platform code it belongs to
// ("<code>-web"), resolving Keycloak's internal client UUIDs first. It returns
// "" for clients that are not a platform sign-in app.
func (s *Server) clientPlatformCode(r *http.Request, clientID string) string {
	if isUUID(clientID) && s.keycloak != nil {
		if resolved, err := s.keycloak.ClientID(r.Context(), clientID); err == nil && resolved != "" {
			clientID = resolved
		}
	}
	code, ok := strings.CutSuffix(clientID, "-web")
	if !ok {
		return ""
	}
	return code
}

// platformMemberSessions is the platform super administrator's read-only view of
// one member's sign-ins. It is fenced to the platform: only sessions that touch
// this platform's own sign-in client are returned, and only for people who hold
// access in this platform. Nothing outside the platform is disclosed.
func (s *Server) platformMemberSessions(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "userId")
	if !ok {
		return
	}
	if !s.requireKeycloakAdmin(w) {
		return
	}
	platform, err := s.store.GetPlatform(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	user, err := s.store.GetUser(r.Context(), userID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	member, err := s.store.UserInPlatform(r.Context(), userID, platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !member {
		// Not a member of this platform: the same answer as an unknown user, so
		// the surface cannot be used to probe who exists elsewhere.
		writeError(w, http.StatusNotFound, "not_found", "user is not a member of this platform")
		return
	}
	rows, err := s.sessionRows(r, user, func(clientID string) bool {
		return s.clientPlatformCode(r, clientID) == platform.Code
	})
	if err != nil {
		s.sessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": user.ID, "username": user.Username, "platform_id": platform.ID,
		"items": rows, "total": len(rows),
	})
}
