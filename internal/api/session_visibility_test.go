package api

// Session visibility: who may read or end somebody else's sign-in, what a
// platform-scoped personal access token can see on the personal console, where
// device names come from, and whether a platform administrator has any
// read-only entry to their own members' sessions.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

const (
	sessVisAliceA = "sess-vis-alice-a"
	sessVisAliceB = "sess-vis-alice-b"
	sessVisBob    = "sess-vis-bob"
)

const (
	uaVisChrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
	uaVisIPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"
)

// --- a Keycloak admin double that speaks the whole session surface ---------

type visKCSession struct {
	ID         string
	Clients    []string
	IP         string
	LastAccess time.Time
}

type visKC struct {
	mu          sync.Mutex
	users       map[string]string // lowercase username -> keycloak user id
	sessions    map[string][]visKCSession
	deleted     []string
	loggedOutOf []string
}

func newVisKC(t *testing.T) (*visKC, *httptest.Server) {
	t.Helper()
	kc := &visKC{users: map[string]string{}, sessions: map[string][]visKCSession{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kc.mu.Lock()
		defer kc.mu.Unlock()
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/protocol/openid-connect/token"):
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "kc-admin-token", "expires_in": 300})
		case path == "/admin/realms/main/users":
			username := r.URL.Query().Get("username")
			out := []map[string]any{}
			if id, ok := kc.users[strings.ToLower(username)]; ok {
				out = append(out, map[string]any{"id": id, "username": username})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		case strings.HasPrefix(path, "/admin/realms/main/users/") && strings.HasSuffix(path, "/sessions"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/admin/realms/main/users/"), "/sessions")
			rows := []map[string]any{}
			for _, s := range kc.sessions[id] {
				clients := map[string]string{}
				for _, c := range s.Clients {
					clients[c] = c
				}
				rows = append(rows, map[string]any{
					"id": s.ID, "username": "kc-" + id, "userId": id, "ipAddress": s.IP,
					"start":      s.LastAccess.Add(-time.Hour).UnixMilli(),
					"lastAccess": s.LastAccess.UnixMilli(),
					"clients":    clients,
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rows)
		case strings.HasPrefix(path, "/admin/realms/main/users/") && strings.HasSuffix(path, "/logout"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/admin/realms/main/users/"), "/logout")
			kc.loggedOutOf = append(kc.loggedOutOf, id)
			delete(kc.sessions, id)
			w.WriteHeader(http.StatusNoContent)
		case strings.HasPrefix(path, "/admin/realms/main/sessions/"):
			sid := strings.TrimPrefix(path, "/admin/realms/main/sessions/")
			kc.deleted = append(kc.deleted, sid)
			for uid, list := range kc.sessions {
				kept := list[:0]
				for _, s := range list {
					if s.ID != sid {
						kept = append(kept, s)
					}
				}
				kc.sessions[uid] = kept
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return kc, srv
}

func (kc *visKC) setSessions(user, kcID string, sessions ...visKCSession) {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	kc.users[strings.ToLower(user)] = kcID
	kc.sessions[kcID] = sessions
}

func (kc *visKC) deleteLog() []string {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	return append([]string(nil), kc.deleted...)
}

func (kc *visKC) sessionsOf(kcID string) []visKCSession {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	return append([]visKCSession(nil), kc.sessions[kcID]...)
}

// --- environment -----------------------------------------------------------

type visEnv struct {
	t       *testing.T
	handler http.Handler
	st      *store.Store
	kcAdmin *keycloak.Admin
	kc      *visKC
}

func newVisEnv(t *testing.T) *visEnv {
	t.Helper()
	base := newPlatformAdminEnv(t)
	kc, srv := newVisKC(t)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", ClientID: "iam-admin", ClientSecret: "s3cret",
	})
	if err != nil || admin == nil {
		t.Fatalf("keycloak admin: %v", err)
	}
	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	base.handler = NewWithOptions(base.st, auth, Options{Registration: devPolicy(), Keycloak: admin})
	return &visEnv{t: t, handler: base.handler, st: base.st, kcAdmin: admin, kc: kc}
}

func (e *visEnv) do(method, path, actor string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatalf("encode: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *visEnv) mint(actor, name string, platformIDs []uuid.UUID) string {
	e.t.Helper()
	body := map[string]any{"name": name}
	if platformIDs != nil {
		body["platform_ids"] = platformIDs
	}
	rec := e.do(http.MethodPost, "/api/v1/me/api-tokens", actor, body)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("mint token: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		Secret string `json:"secret"`
	}](e.t, rec).Secret
}

func (e *visEnv) bearerHandler(t *testing.T) http.Handler {
	t.Helper()
	auth, err := authn.New(context.Background(), config.Config{
		AuthMode: "oidc", OIDCIssuer: fakeOIDCProvider(t),
		OIDCClientID: "iam-service", OIDCAdminRole: "iam-admin", OIDCServiceRole: "iam-service",
		OIDCClientPlatforms: "platform-a-api=teaching",
	})
	if err != nil {
		t.Fatalf("oidc auth: %v", err)
	}
	return NewWithOptions(e.st, auth, Options{Registration: devPolicy(), Keycloak: e.kcAdmin})
}

type sessionVisibilityList struct {
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Realm    string    `json:"realm"`
	Total    int       `json:"total"`
	Items    []struct {
		ID        string   `json:"id"`
		Username  string   `json:"username"`
		UserID    string   `json:"user_id"`
		IPAddress string   `json:"ip_address"`
		Clients   []string `json:"clients"`
		Device    string   `json:"device"`
		UserAgent string   `json:"user_agent"`
		Current   bool     `json:"current"`
	} `json:"items"`
}

func (l sessionVisibilityList) byID(id string) (int, bool) {
	for i := range l.Items {
		if l.Items[i].ID == id {
			return i, true
		}
	}
	return -1, false
}

var (
	visAlice = uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	visBob   = uuid.MustParse("a2222222-2222-4222-8222-222222222222")
)

func seedVisibilitySessions(t *testing.T, e *visEnv) {
	t.Helper()
	now := time.Now().UTC()
	e.kc.setSessions("alice", "kc-alice",
		visKCSession{ID: sessVisAliceA, Clients: []string{"vis-web", "iam-admin-web"}, IP: "10.0.0.5", LastAccess: now},
		visKCSession{ID: sessVisAliceB, Clients: []string{"teaching-web"}, IP: "10.0.0.6", LastAccess: now.Add(-time.Minute)},
	)
	e.kc.setSessions("bob", "kc-bob",
		visKCSession{ID: sessVisBob, Clients: []string{"bravo-web"}, IP: "10.1.1.1", LastAccess: now},
	)
}

func recordVisibilityDevice(t *testing.T, e *visEnv, userID uuid.UUID, sessionID, ua string) {
	t.Helper()
	if err := e.st.RecordSessionDevice(context.Background(), userID, sessionID, ua); err != nil {
		t.Fatalf("record device %s: %v", sessionID, err)
	}
}

func (e *visEnv) createPlatform(code string, owners ...uuid.UUID) uuid.UUID {
	e.t.Helper()
	ids := make([]string, 0, len(owners))
	for _, o := range owners {
		ids = append(ids, o.String())
	}
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": code, "owner_user_ids": ids,
	})
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[model.Platform](e.t, rec).ID
}

// TestSessionVisibilityAdminSurface: the global user-session surface is for
// global administrators only. A platform super administrator is still not a
// global administrator, and an unknown user is 404 rather than an empty list.
func TestSessionVisibilityAdminSurface(t *testing.T) {
	e := newVisEnv(t)
	seedVisibilitySessions(t, e)

	// A plain person cannot read or end another account's sessions.
	if rec := e.do(http.MethodGet, "/api/v1/users/"+visBob.String()+"/sessions", "carol", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("carol reading bob's sessions: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/users/"+visBob.String()+"/logout", "carol", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("carol logging bob out: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// A platform super administrator is still fenced out of the global surface.
	platformID := e.createPlatform("session-vis", visAlice)
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+platformID.String()+"/summary", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("alice must be a platform super administrator: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, "/api/v1/users/"+visBob.String()+"/sessions", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("platform super admin reading global sessions: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/users/"+visBob.String()+"/logout", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("platform super admin logging a user out: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// The global administrator can read them, and the answer names the subject.
	rec := e.do(http.MethodGet, "/api/v1/users/"+visBob.String()+"/sessions", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("global admin list: %d %s", rec.Code, rec.Body.String())
	}
	list := decodeInto[sessionVisibilityList](t, rec)
	if list.UserID != visBob || list.Username != "bob" || list.Total != 1 {
		t.Fatalf("global admin list must be about bob and only bob: %s", rec.Body.String())
	}
	if _, ok := list.byID(sessVisBob); !ok {
		t.Fatalf("bob's own session missing: %s", rec.Body.String())
	}

	// Ending a user's sessions logs them out and reports how many ended.
	rec = e.do(http.MethodPost, "/api/v1/users/"+visBob.String()+"/logout", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"logged_out_sessions":1`) {
		t.Fatalf("global admin logout: %d %s", rec.Code, rec.Body.String())
	}
	if got := e.kc.sessionsOf("kc-bob"); len(got) != 0 {
		t.Fatalf("logout must end bob's sessions, still have %v", got)
	}

	// Unknown users are 404 on both verbs (no silent empty answer).
	unknown := uuid.New()
	if rec := e.do(http.MethodGet, "/api/v1/users/"+unknown.String()+"/sessions", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown user sessions: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/users/"+unknown.String()+"/logout", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown user logout: want 404, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestSessionVisibilitySelfAndTokenScope: /me/sessions describes the caller and
// only the caller; device names come from the recorded User-Agent; and a
// platform-scoped PAT must not widen what that person can see.
func TestSessionVisibilitySelfAndTokenScope(t *testing.T) {
	e := newVisEnv(t)
	seedVisibilitySessions(t, e)
	recordVisibilityDevice(t, e, visAlice, sessVisAliceA, uaVisChrome)
	recordVisibilityDevice(t, e, visAlice, sessVisAliceB, uaVisIPhone)

	rec := e.do(http.MethodGet, "/api/v1/me/sessions", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice sessions: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, sessVisBob) || strings.Contains(body, "bob@example.edu") {
		t.Fatalf("alice's self view leaked bob: %s", body)
	}
	list := decodeInto[sessionVisibilityList](t, rec)
	if list.UserID != visAlice || list.Username != "alice" || list.Total != 2 {
		t.Fatalf("alice must see exactly her two sessions: %s", body)
	}
	idx, ok := list.byID(sessVisAliceA)
	if !ok {
		t.Fatalf("alice's own session missing: %s", body)
	}
	if item := list.Items[idx]; item.Device != "Chrome on macOS" || item.UserAgent != uaVisChrome || item.IPAddress != "10.0.0.5" {
		t.Fatalf("device derivation wrong: %+v", item)
	}
	if idx, ok := list.byID(sessVisAliceB); ok {
		if item := list.Items[idx]; item.Device != "Safari on iPhone" {
			t.Fatalf("iPhone session must be named Safari on iPhone: %+v", item)
		}
	}

	// A platform-scoped PAT authenticates as its owner, and its self view is
	// narrowed to the sessions that touch that platform (and to that platform's
	// client), so no other platform's sign-in is disclosed.
	platformA := e.createPlatform("session-vis-a", visAlice)
	e.kc.setSessions("alice", "kc-alice",
		visKCSession{ID: "sess-scope-in", Clients: []string{"session-vis-a-web", "iam-admin-web"}, IP: "10.0.0.9", LastAccess: time.Now().UTC()},
		visKCSession{ID: "sess-scope-out", Clients: []string{"teaching-web"}, IP: "10.0.0.10", LastAccess: time.Now().UTC()},
	)
	secret := e.mint("alice", "sessions-scoped", []uuid.UUID{platformA})
	h := e.bearerHandler(t)

	rec = doBearer(t, h, http.MethodGet, "/api/v1/me/sessions", secret, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped PAT sessions: %d %s", rec.Code, rec.Body.String())
	}
	patList := decodeInto[sessionVisibilityList](t, rec)
	if patList.Total != 1 {
		t.Fatalf("scoped PAT must see only its platform's session: %s", rec.Body.String())
	}
	scopedIdx, ok := patList.byID("sess-scope-in")
	if !ok {
		t.Fatalf("in-scope session missing: %s", rec.Body.String())
	}
	for _, label := range patList.Items[scopedIdx].Clients {
		if label == "IAM console" {
			t.Fatalf("scoped token must not see other clients of the session: %+v", patList.Items[scopedIdx])
		}
	}
	if _, ok := patList.byID("sess-scope-out"); ok {
		t.Fatalf("out-of-scope session leaked: %s", rec.Body.String())
	}
}

// TestSessionVisibilitySelfLogoutOwnership: signing out one session only ever
// ends a session of the caller; another person's id is 404.
func TestSessionVisibilitySelfLogoutOwnership(t *testing.T) {
	e := newVisEnv(t)
	seedVisibilitySessions(t, e)

	rec := e.do(http.MethodDelete, "/api/v1/me/sessions/"+sessVisBob, "alice", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("alice ending bob's session: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	if got := e.kc.deleteLog(); len(got) != 0 {
		t.Fatalf("cross-user sign-out must not delete anything, got %v", got)
	}
	if got := e.kc.sessionsOf("kc-bob"); len(got) != 1 {
		t.Fatalf("bob's session must survive: %v", got)
	}

	if rec := e.do(http.MethodDelete, "/api/v1/me/sessions/does-not-exist", "alice", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(http.MethodDelete, "/api/v1/me/sessions/"+sessVisAliceA, "alice", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("alice ending her own session: %d %s", rec.Code, rec.Body.String())
	}
	if got := e.kc.deleteLog(); len(got) != 1 || got[0] != sessVisAliceA {
		t.Fatalf("expected exactly alice's session to end, got %v", got)
	}
	if got := e.kc.sessionsOf("kc-alice"); len(got) != 1 || got[0].ID != sessVisAliceB {
		t.Fatalf("alice's other session must survive: %v", got)
	}

	// An unauthenticated caller never reaches the handler.
	before := len(e.kc.deleteLog())
	rec = e.do(http.MethodDelete, "/api/v1/me/sessions/"+sessVisBob, "", nil)
	if rec.Code == http.StatusNoContent {
		t.Fatalf("anonymous sign-out must be rejected")
	}
	if got := e.kc.deleteLog(); len(got) != before {
		t.Fatalf("anonymous request deleted a session: %v", got)
	}
}

// TestSessionVisibilityPlatformAdminGap: a platform super administrator has no
// read-only way to see the sign-ins of their own platform's members, and the
// global surface stays closed to them.
func TestSessionVisibilityPlatformAdminGap(t *testing.T) {
	e := newVisEnv(t)
	seedVisibilitySessions(t, e)

	platformID := e.createPlatform("session-gap", visAlice)
	base := "/api/v1/platform-admin/" + platformID.String()

	// The platform admin surface is live (so a 404 below is a real gap).
	if rec := e.do(http.MethodGet, base+"/summary", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("platform admin summary: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, base+"/audit", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("platform admin audit: %d %s", rec.Code, rec.Body.String())
	}

	for _, path := range []string{
		base + "/users/" + visBob.String() + "/sessions",
		base + "/members/" + visBob.String() + "/sessions",
		base + "/users/" + visBob.String(),
	} {
		if rec := e.do(http.MethodGet, path, "alice", nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: want 404 (no such surface), got %d %s", path, rec.Code, rec.Body.String())
		}
	}

	// And the global list stays closed, so today the answer is "ask a global
	// administrator".
	if rec := e.do(http.MethodGet, "/api/v1/users/"+visBob.String()+"/sessions", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("platform admin on global sessions: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	t.Logf("FINDING[P2]: no read-only session entry for a platform super administrator — GET /platform-admin/{id}/users/{userId}/sessions is 404 and /api/v1/users/{id}/sessions is 403, so a platform admin cannot see when or from where their own members signed in. Suggest a members-scoped sessions route that enforces the platform check and never returns sessions of users outside the platform.")
}
