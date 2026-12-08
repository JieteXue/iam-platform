package api

// Session scope: what a platform-scoped personal access token may see on the
// personal session view, and the platform administrator's read-only view of a
// member's sign-ins. Both must stay inside the platform: the token sees only
// its own platform's sessions, and the administrator only the sessions of
// people who hold access in their platform, filtered to their own client.
//
// The Keycloak double, the dev/oidc harnesses and the response type come from
// session_visibility_test.go (same package).

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	sessScopeIn  = "sess-scope-in"
	sessScopeOut = "sess-scope-out"
)

func seedScopeSessions(t *testing.T, e *visEnv, code string) {
	t.Helper()
	now := time.Now().UTC()
	e.kc.setSessions("alice", "kc-alice",
		visKCSession{ID: sessScopeIn, Clients: []string{code + "-web", "iam-admin-web"}, IP: "10.2.0.1", LastAccess: now},
		visKCSession{ID: sessScopeOut, Clients: []string{"teaching-web"}, IP: "10.2.0.2", LastAccess: now.Add(-time.Minute)},
	)
	e.kc.setSessions("bob", "kc-bob",
		visKCSession{ID: "sess-scope-bob", Clients: []string{"project-web"}, IP: "10.2.0.3", LastAccess: now},
	)
}

// TestSessionScopeSelfViewTokenMatrix: a platform-scoped PAT lists only the
// sessions that touch its platform, and only those clients are named; a token
// without a scope still sees everything.
func TestSessionScopeSelfViewTokenMatrix(t *testing.T) {
	e := newVisEnv(t)
	platformID := e.createPlatform("sess-scope", visAlice)
	seedScopeSessions(t, e, "sess-scope")

	// Unscoped dev identity: the full self view (contract unchanged).
	rec := e.do(http.MethodGet, "/api/v1/me/sessions", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unscoped self view: %d %s", rec.Code, rec.Body.String())
	}
	full := decodeInto[sessionVisibilityList](t, rec)
	if full.Total != 2 {
		t.Fatalf("an unscoped caller keeps both sessions: %s", rec.Body.String())
	}

	secret := e.mint("alice", "sess-scope-pat", []uuid.UUID{platformID})
	h := e.bearerHandler(t)

	rec = doBearer(t, h, http.MethodGet, "/api/v1/me/sessions", secret, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped PAT self view: %d %s", rec.Code, rec.Body.String())
	}
	pat := decodeInto[sessionVisibilityList](t, rec)
	if pat.UserID != visAlice || pat.Total != 1 {
		t.Fatalf("scoped PAT must see exactly its platform's session: %s", rec.Body.String())
	}
	idx, ok := pat.byID(sessScopeIn)
	if !ok {
		t.Fatalf("in-scope session missing: %s", rec.Body.String())
	}
	if _, ok := pat.byID(sessScopeOut); ok {
		t.Fatalf("out-of-scope session leaked: %s", rec.Body.String())
	}
	for _, label := range pat.Items[idx].Clients {
		if label == "IAM console" {
			t.Fatalf("a scoped token must not see other clients of the same session: %+v", pat.Items[idx])
		}
	}
	if len(pat.Items[idx].Clients) != 1 || pat.Items[idx].Clients[0] != "sess-scope" {
		t.Fatalf("only the platform's own client should be named: %+v", pat.Items[idx])
	}
}

// TestSessionScopePlatformMemberSessions: the platform administrator's member
// session view is fenced to the platform and to its members.
func TestSessionScopePlatformMemberSessions(t *testing.T) {
	e := newVisEnv(t)
	platformID := e.createPlatform("sess-scope", visAlice)
	seedScopeSessions(t, e, "sess-scope")
	base := "/api/v1/platform-admin/" + platformID.String() + "/members/"

	// Another platform's super administrator is fenced out.
	other := e.createPlatform("sess-scope-other", visBob)
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+other.String()+"/members/"+visAlice.String()+"/sessions", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign platform admin reading members: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	// A plain person is not a platform administrator at all.
	if rec := e.do(http.MethodGet, base+visAlice.String()+"/sessions", "carol", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("plain user reading member sessions: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// bob holds no access in alice's platform: 404, the same shape as unknown.
	if rec := e.do(http.MethodGet, base+visBob.String()+"/sessions", "alice", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("non-member sessions: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, base+uuid.NewString()+"/sessions", "alice", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown user sessions: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// A member: exactly the session that touches this platform, nothing else.
	rec := e.do(http.MethodGet, base+visAlice.String()+"/sessions", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("member sessions: %d %s", rec.Code, rec.Body.String())
	}
	list := decodeInto[sessionVisibilityList](t, rec)
	if list.UserID != visAlice || list.Total != 1 {
		t.Fatalf("member view must hold only this platform's session: %s", rec.Body.String())
	}
	if _, ok := list.byID(sessScopeIn); !ok {
		t.Fatalf("in-platform session missing: %s", rec.Body.String())
	}
	if _, ok := list.byID(sessScopeOut); ok {
		t.Fatalf("session of another platform leaked: %s", rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "bob@example.edu") || strings.Contains(body, "@example.edu") {
		t.Fatalf("member sessions must not carry email addresses: %s", body)
	}
	if !strings.Contains(body, `"platform_id":"`+platformID.String()+`"`) {
		t.Fatalf("response should name the platform it is scoped to: %s", body)
	}

	// A group-inherited member is a member too: carol is in the seeded
	// teaching_ops group, so binding that group to a teaching role earns her
	// access in the teaching platform without a direct binding of her own.
	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+teachingPlatformID+"/bindings", "", map[string]any{
		"group_id": teachingOpsGroupID, "role_id": teachingTeacherRoleID, "scope_type": "GLOBAL",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("bind teaching_ops: %d %s", rec.Code, rec.Body.String())
	}
	member, err := e.st.UserInPlatform(t.Context(), carolID, uuid.MustParse(teachingPlatformID))
	if err != nil || !member {
		t.Fatalf("group-inherited membership should count: member=%v err=%v", member, err)
	}
}

const (
	teachingPlatformID    = "22222222-2222-4222-8222-000000000001"
	teachingOpsGroupID    = "b3333333-3333-4333-8333-333333333333"
	teachingTeacherRoleID = "c1010101-0000-4000-8000-000000000002"
)

var carolID = uuid.MustParse("a3333333-3333-4333-8333-333333333333")

// TestSessionScopePlatformMemberSessionsUnconfigured: without Keycloak the
// member session view answers 501, exactly like the other session endpoints.
func TestSessionScopePlatformMemberSessionsUnconfigured(t *testing.T) {
	e := newPlatformAdminEnv(t)
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "sess-scope-bare", "name": "sess-scope-bare",
		"owner_user_ids": []string{visAlice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	platformID := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
	rec = e.do(http.MethodGet, "/api/v1/platform-admin/"+platformID.String()+"/members/"+visAlice.String()+"/sessions", "alice", nil)
	if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "not_configured") {
		t.Fatalf("no keycloak: want 501 not_configured, got %d %s", rec.Code, rec.Body.String())
	}
}
