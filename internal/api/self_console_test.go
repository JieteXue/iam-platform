package api

// The personal console surface (/me/applications, /me/activity, /me/api-tokens)
// is the one place a person sees their own sign-ins. These tests pin the
// ownership fence: everything here is scoped to the caller, and a
// platform-scoped personal access token cannot widen what the caller sees.

import (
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
)

// --- a fake Keycloak Admin API -------------------------------------------

type selfConsoleKCSession struct {
	ID         string
	Clients    []string
	IP         string
	LastAccess time.Time
}

type selfConsoleKC struct {
	mu       sync.Mutex
	users    map[string]string
	sessions map[string][]selfConsoleKCSession
	deleted  []string
}

func newSelfConsoleKC(t *testing.T) (*selfConsoleKC, *httptest.Server) {
	t.Helper()
	kc := &selfConsoleKC{users: map[string]string{}, sessions: map[string][]selfConsoleKCSession{}}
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
				for i, c := range s.Clients {
					clients["internal-"+c] = c
					_ = i
				}
				ip := s.IP
				rows = append(rows, map[string]any{
					"id": s.ID, "username": "kc-" + id, "userId": id, "ipAddress": ip,
					"start":      s.LastAccess.Add(-time.Hour).UnixMilli(),
					"lastAccess": s.LastAccess.UnixMilli(),
					"clients":    clients,
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rows)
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

func (kc *selfConsoleKC) setSessions(user, kcID string, sessions ...selfConsoleKCSession) {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	kc.users[strings.ToLower(user)] = kcID
	kc.sessions[kcID] = sessions
}

func (kc *selfConsoleKC) deleteLog() []string {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	return append([]string(nil), kc.deleted...)
}

func (kc *selfConsoleKC) sessionsOf(kcID string) []selfConsoleKCSession {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	return append([]selfConsoleKCSession(nil), kc.sessions[kcID]...)
}

// --- environment ---------------------------------------------------------

type selfConsoleEnv struct {
	*platformAdminEnv
	kc      *selfConsoleKC
	kcAdmin *keycloak.Admin
}

func newSelfConsoleEnv(t *testing.T) *selfConsoleEnv {
	t.Helper()
	base := newPlatformAdminEnv(t)
	kc, srv := newSelfConsoleKC(t)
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
	// The dev harness' handler is replaced with one that has session
	// management configured, so /me/applications and sign-out are reachable.
	base.handler = NewWithOptions(base.st, auth, Options{Registration: devPolicy(), Keycloak: admin})
	return &selfConsoleEnv{platformAdminEnv: base, kc: kc, kcAdmin: admin}
}

// bearerHandler serves PAT traffic (oidc-mode authenticator).
func (e *selfConsoleEnv) bearerHandler(t *testing.T) http.Handler {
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

func (e *selfConsoleEnv) mint(t *testing.T, actor, name string, platformIDs []uuid.UUID) string {
	t.Helper()
	body := map[string]any{"name": name}
	if platformIDs != nil {
		body["platform_ids"] = platformIDs
	}
	rec := e.do(http.MethodPost, "/api/v1/me/api-tokens", actor, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint token: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeInto[struct {
		Token  model.APIToken `json:"token"`
		Secret string         `json:"secret"`
	}](t, rec)
	return out.Secret
}

type selfConsoleApps struct {
	Items []myApplication `json:"items"`
	Total int             `json:"total"`
}

var (
	selfConsoleAlice = uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	selfConsoleBob   = uuid.MustParse("a2222222-2222-4222-8222-222222222222")
)

// --- tests ---------------------------------------------------------------

// TestSelfConsoleApplicationsOwnership: a person only ever sees the clients
// their own Keycloak sessions carried, and signing out of an app only ends
// that person's sessions.
func TestSelfConsoleApplicationsOwnership(t *testing.T) {
	e := newSelfConsoleEnv(t)
	now := time.Now().UTC()
	e.kc.setSessions("alice", "kc-alice",
		selfConsoleKCSession{ID: "sess-alice-1", Clients: []string{"alpha-web", "iam-admin-web"}, IP: "10.0.0.1", LastAccess: now.Add(-time.Hour)},
		selfConsoleKCSession{ID: "sess-alice-2", Clients: []string{"alpha-web"}, IP: "10.0.0.2", LastAccess: now},
	)
	e.kc.setSessions("bob", "kc-bob",
		selfConsoleKCSession{ID: "sess-bob-1", Clients: []string{"bravo-web"}, IP: "10.1.1.1", LastAccess: now},
	)

	rec := e.do(http.MethodGet, "/api/v1/me/applications", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice applications: %d %s", rec.Code, rec.Body.String())
	}
	apps := decodeInto[selfConsoleApps](t, rec)
	if apps.Total != 2 || len(apps.Items) != 2 {
		t.Fatalf("alice must see exactly her two clients, got %s", rec.Body.String())
	}
	seen := map[string]*myApplication{}
	for i := range apps.Items {
		seen[apps.Items[i].ClientID] = &apps.Items[i]
	}
	if _, ok := seen["bravo-web"]; ok {
		t.Fatalf("alice must not see bob's client: %s", rec.Body.String())
	}
	if app := seen["alpha-web"]; app == nil || app.Sessions != 2 {
		t.Fatalf("alpha-web should aggregate both sessions: %s", rec.Body.String())
	}
	if app := seen["alpha-web"]; len(app.IPs) != 2 {
		t.Fatalf("alpha-web should list both IPs: %+v", app)
	}

	// Bob sees only his own.
	rec = e.do(http.MethodGet, "/api/v1/me/applications", "bob", nil)
	if bobApps := decodeInto[selfConsoleApps](t, rec); bobApps.Total != 1 || bobApps.Items[0].ClientID != "bravo-web" {
		t.Fatalf("bob applications: %s", rec.Body.String())
	}

	// Signing out of alpha-web ends both of alice's alpha sessions only.
	rec = e.do(http.MethodDelete, "/api/v1/me/applications/alpha-web", "alice", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"signed_out":2`) {
		t.Fatalf("sign out alpha-web: %d %s", rec.Code, rec.Body.String())
	}
	if got := e.kc.deleteLog(); len(got) != 2 {
		t.Fatalf("expected two sessions deleted, got %v", got)
	}
	if got := e.kc.sessionsOf("kc-bob"); len(got) != 1 {
		t.Fatalf("bob's session must survive alice's sign-out, got %v", got)
	}

	// A client that is not the caller's is a no-op, not another person's session.
	before := len(e.kc.deleteLog())
	rec = e.do(http.MethodDelete, "/api/v1/me/applications/bravo-web", "alice", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"signed_out":0`) {
		t.Fatalf("cross-user sign out: %d %s", rec.Code, rec.Body.String())
	}
	if got := e.kc.deleteLog(); len(got) != before {
		t.Fatalf("alice's request deleted bob's session: %v", got)
	}
	if got := e.kc.sessionsOf("kc-bob"); len(got) != 1 {
		t.Fatalf("bob's session must survive a cross-user sign-out")
	}

	// The sign-out is audited against the caller, so the activity feed records
	// it and the audit row cannot name another subject.
	rec = e.do(http.MethodGet, "/api/v1/me/activity", "alice", nil)
	if !strings.Contains(rec.Body.String(), "USER_APP_SIGNED_OUT") {
		t.Fatalf("sign-out must be audited: %s", rec.Body.String())
	}

	// A request without credentials never gets a list (in dev mode the
	// harness' anonymous identity is an unprovisioned account, hence 403).
	rec = e.do(http.MethodGet, "/api/v1/me/applications", "", nil)
	if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("anonymous applications must be rejected: %d %s", rec.Code, rec.Body.String())
	}
}

// TestSelfConsoleActivityIsolation: the activity feed is built from audit rows
// that either name the caller as actor or as subject, never from other people.
func TestSelfConsoleActivityIsolation(t *testing.T) {
	e := newSelfConsoleEnv(t)
	ctx := context.Background()
	mustAudit := func(actor, action string, subject uuid.UUID) {
		t.Helper()
		if err := e.st.RecordAudit(ctx, actor, action, "USER", subject, map[string]any{"note": "self-console"}); err != nil {
			t.Fatalf("audit: %v", err)
		}
	}
	mustAudit("alice", "USER_LOGGED_IN", selfConsoleAlice)
	mustAudit("admin", "USER_UPDATED", selfConsoleAlice) // happened *to* alice
	mustAudit("bob", "USER_LOGGED_IN", selfConsoleBob)

	rec := e.do(http.MethodGet, "/api/v1/me/activity", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("activity: %d %s", rec.Code, rec.Body.String())
	}
	items := decodeInto[struct {
		Items []model.AuditLog `json:"items"`
		Total int              `json:"total"`
	}](t, rec)
	if len(items.Items) == 0 {
		t.Fatalf("alice should see her own events: %s", rec.Body.String())
	}
	actions := map[string]bool{}
	for _, it := range items.Items {
		actions[it.Action] = true
		if it.Actor == "bob" {
			t.Fatalf("alice's feed leaked bob's row: %+v", it)
		}
		if it.SubjectID != nil && *it.SubjectID == selfConsoleBob {
			t.Fatalf("alice's feed leaked a row about bob: %+v", it)
		}
	}
	if !actions["USER_LOGGED_IN"] || !actions["USER_UPDATED"] {
		t.Fatalf("alice's feed must include events where she acted and where she was the subject: %s", rec.Body.String())
	}

	// Bob's feed is symmetric.
	rec = e.do(http.MethodGet, "/api/v1/me/activity", "bob", nil)
	bobItems := decodeInto[struct {
		Items []model.AuditLog `json:"items"`
	}](t, rec)
	if len(bobItems.Items) == 0 {
		t.Fatalf("bob activity: %s", rec.Body.String())
	}
	foundLogin := false
	for _, it := range bobItems.Items {
		foundLogin = foundLogin || it.Action == "USER_LOGGED_IN"
		if it.Actor == "alice" || (it.SubjectID != nil && *it.SubjectID == selfConsoleAlice) {
			t.Fatalf("bob's feed leaked an alice row: %+v", it)
		}
	}
	if !foundLogin {
		t.Fatalf("bob must see his own sign-in: %s", rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/me/activity", "", nil)
	if rec.Code == http.StatusOK {
		t.Fatalf("anonymous activity must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestSelfConsoleAPITokenIsolation: the token list is the caller's tokens, and
// another person's token id is simply not found (no cross-account rename).
func TestSelfConsoleAPITokenIsolation(t *testing.T) {
	e := newSelfConsoleEnv(t)
	e.mint(t, "alice", "alice-cli", nil)

	rec := e.do(http.MethodPost, "/api/v1/me/api-tokens", "bob", map[string]any{"name": "bob-cli"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("bob mint: %d %s", rec.Code, rec.Body.String())
	}
	bobToken := decodeInto[struct {
		Token model.APIToken `json:"token"`
	}](t, rec)

	rec = e.do(http.MethodGet, "/api/v1/me/api-tokens", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice tokens: %d %s", rec.Code, rec.Body.String())
	}
	list := decodeInto[struct {
		Items []model.APIToken `json:"items"`
		Total int              `json:"total"`
	}](t, rec)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Name != "alice-cli" {
		t.Fatalf("alice must only list her own token: %s", rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/me/api-tokens", "bob", nil)
	bobList := decodeInto[struct {
		Items []model.APIToken `json:"items"`
	}](t, rec)
	if len(bobList.Items) != 1 || bobList.Items[0].Name != "bob-cli" {
		t.Fatalf("bob must only list his own token: %s", rec.Body.String())
	}

	// Renaming/deleting another account's token must not resolve.
	rec = e.do(http.MethodPatch, "/api/v1/me/api-tokens/"+bobToken.Token.ID.String(), "alice", map[string]any{"name": "pwned"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-account rename: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodDelete, "/api/v1/me/api-tokens/"+bobToken.Token.ID.String(), "alice", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-account delete: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodGet, "/api/v1/me/api-tokens", "bob", nil)
	if !strings.Contains(rec.Body.String(), "bob-cli") {
		t.Fatalf("bob's token disappeared after alice's attempts: %s", rec.Body.String())
	}

	rec = e.do(http.MethodGet, "/api/v1/me/api-tokens", "", nil)
	if rec.Code == http.StatusOK {
		t.Fatalf("anonymous tokens must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestSelfConsolePATScope: a platform-scoped PAT authenticates as its owner on
// the personal console. The console answers about the owner, not about the
// platform, so the question is whether the response is *narrowed* — today it
// is not, and this test records the exact behaviour rather than those of the
// platform-admin surface (which is fenced in api_tokens_http_test.go).
func TestSelfConsolePATScope(t *testing.T) {
	e := newSelfConsoleEnv(t)

	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "self-console-a", "name": "Self console A", "owner_user_ids": []string{selfConsoleAlice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	platformA := decodeInto[model.Platform](t, rec).ID

	now := time.Now().UTC()
	e.kc.setSessions("alice", "kc-alice",
		selfConsoleKCSession{ID: "sess-a", Clients: []string{"self-console-a-web"}, IP: "10.0.0.1", LastAccess: now},
		selfConsoleKCSession{ID: "sess-b", Clients: []string{"teaching-web"}, IP: "10.0.0.9", LastAccess: now.Add(-time.Minute)},
	)
	if err := e.st.RecordAudit(context.Background(), "alice", "USER_LOGGED_IN", "USER", selfConsoleAlice, map[string]any{"note": "pat"}); err != nil {
		t.Fatalf("audit: %v", err)
	}

	secret := e.mint(t, "alice", "scoped-cli", []uuid.UUID{platformA})
	h := e.bearerHandler(t)

	// The token is a bearer credential for the caller, so each endpoint is
	// reachable (200). Anything else would mean the console rejects its own
	// owner's CLI.
	for _, path := range []string{"/api/v1/me/applications", "/api/v1/me/activity", "/api/v1/me/api-tokens"} {
		rec := doBearer(t, h, http.MethodGet, path, secret, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s with scoped PAT: %d %s", path, rec.Code, rec.Body.String())
		}
	}

	rec = doBearer(t, h, http.MethodGet, "/api/v1/me/applications", secret, nil)
	apps := decodeInto[selfConsoleApps](t, rec)
	crossesPlatform := false
	for _, app := range apps.Items {
		if app.ClientID == "teaching-web" {
			crossesPlatform = true
		}
	}
	if crossesPlatform {
		t.Logf("FINDING[P3]: GET /api/v1/me/applications returns every platform's sign-ins to a PAT scoped to only self-console-a (items=%v). "+
			"Scope is not applied on the personal console; the data is the owner's own, so this is a least-privilege inconsistency, not an escalation. "+
			"Fix: filter listings by authn.IdentityFrom(ctx).TokenPlatforms (or document that console pages ignore token scope).", apps.Items)
	}

	// Same root cause, with a side effect: a token scoped to self-console-a can
	// end the owner's sessions on another platform's client.
	rec = doBearer(t, h, http.MethodDelete, "/api/v1/me/applications/teaching-web", secret, nil)
	if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), `"signed_out":1`) {
		t.Logf("FINDING[P3]: DELETE /api/v1/me/applications/{clientId} lets a PAT scoped to self-console-a end teaching-web sessions. " +
			"Sign-out is not narrowed by token scope; only the owner's own sessions are affected. " +
			"Fix together with the listing: filter by TokenPlatforms, or document that console sign-out ignores token scope.")
	}

	// Unlike the console, the platform admin surface must still refuse the
	// other platform — otherwise the token scope would be decorative.
	other := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "self-console-b", "name": "Self console B", "owner_user_ids": []string{selfConsoleAlice.String()},
	})
	if other.Code != http.StatusCreated {
		t.Fatalf("create second platform: %d %s", other.Code, other.Body.String())
	}
	otherID := decodeInto[model.Platform](t, other).ID
	rec = doBearer(t, h, http.MethodGet, "/api/v1/platform-admin/"+otherID.String()+"/summary", secret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("scoped PAT on another platform: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// A platform-scoped PAT must not reach the global admin API either.
	rec = doBearer(t, h, http.MethodGet, "/api/v1/users", secret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("scoped PAT on global admin: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}
