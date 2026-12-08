package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/keycloak"
)

// fakeKeycloak implements the tiny admin surface IAM uses.
func fakeKeycloak(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/main/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("client_id") != "iam-session-admin" || r.Form.Get("client_secret") != "s3cret" {
			t.Errorf("unexpected client credentials: %v", r.Form)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "kc-admin", "expires_in": 300})
	})
	mux.HandleFunc("/admin/realms/main/users/kc-alice/sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer kc-admin" {
			t.Errorf("missing admin token: %q", r.Header.Get("Authorization"))
		}
		calls = append(calls, "list-alice")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "sess-1", "username": "alice", "userId": "kc-alice", "ipAddress": "10.0.0.1",
				"start": 1795660000000, "lastAccess": 1795660100000, "clients": map[string]any{"iam-admin-web": map[string]any{}}},
			{"id": "sess-2", "username": "alice", "userId": "kc-alice", "ipAddress": "10.0.0.2",
				"start": 1795660200000, "lastAccess": 1795660300000},
		})
	})
	mux.HandleFunc("/admin/realms/main/users/kc-alice/logout", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "logout-alice")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/admin/realms/main/sessions/", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "delete-"+strings.TrimPrefix(r.URL.Path, "/admin/realms/main/sessions/"))
		if !strings.HasPrefix(r.URL.Path, "/admin/realms/main/sessions/sess-") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/admin/realms/main/users/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		calls = append(calls, "get-user")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "kc-newstaff", "username": "newstaff", "email": "newstaff@example.edu",
			"emailVerified": true, "firstName": "New", "lastName": "Staff",
			"attributes": map[string][]string{"employeeId": {"W-2002"}},
		})
	})
	mux.HandleFunc("/admin/realms/main/users", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		calls = append(calls, "find-"+q.Get("username"))
		if strings.EqualFold(q.Get("username"), "alice") {
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "kc-alice", "username": "alice"}})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestAdminSessionManagement(t *testing.T) {
	srv, calls := fakeKeycloak(t)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", ClientID: "iam-session-admin", ClientSecret: "s3cret", HTTP: srv.Client(),
	})
	if err != nil || admin == nil {
		t.Fatalf("keycloak admin: %v", err)
	}
	env := newEnvWithOptions(t, Options{Registration: devPolicy(), Keycloak: admin})

	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	rec := env.do(http.MethodGet, "/api/v1/users/"+alice.String()+"/sessions", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list sessions: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeInto[struct {
		Total int `json:"total"`
		Items []struct {
			ID        string   `json:"id"`
			IPAddress string   `json:"ip_address"`
			Clients   []string `json:"clients"`
		} `json:"items"`
	}](t, rec)
	if body.Total != 2 || body.Items[0].ID != "sess-1" || len(body.Items[0].Clients) != 1 {
		t.Fatalf("unexpected sessions: %+v", body)
	}

	// Single session logout verifies ownership first.
	if rec := env.do(http.MethodDelete, "/api/v1/users/"+alice.String()+"/sessions/sess-2", "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete session: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodDelete, "/api/v1/users/"+alice.String()+"/sessions/sess-9", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session: want 404, got %d", rec.Code)
	}

	// Logout-all.
	rec = env.do(http.MethodPost, "/api/v1/users/"+alice.String()+"/logout", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeInto[struct {
		LoggedOut int `json:"logged_out_sessions"`
	}](t, rec)
	if out.LoggedOut != 2 {
		t.Fatalf("unexpected logout response: %+v", out)
	}

	// Audit trail.
	rec = env.do(http.MethodGet, "/api/v1/audit-logs?q=USER_LOGGED_OUT", "", nil)
	logs := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec)
	if logs.Total == 0 {
		t.Fatalf("expected USER_LOGGED_OUT audit entries")
	}
	if len(*calls) == 0 {
		t.Fatalf("fake keycloak was never called")
	}
}

func TestSelfSessionManagement(t *testing.T) {
	srv, _ := fakeKeycloak(t)
	admin, _ := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", ClientID: "iam-session-admin", ClientSecret: "s3cret", HTTP: srv.Client(),
	})
	env := newEnvWithOptions(t, Options{Registration: devPolicy(), Keycloak: admin})

	rec := env.do(http.MethodGet, "/api/v1/me/sessions", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("my sessions: %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec).Total; got != 2 {
		t.Fatalf("expected 2 sessions, got %d", got)
	}

	if rec := env.do(http.MethodDelete, "/api/v1/me/sessions/sess-1", "alice", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("self delete: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodPost, "/api/v1/me/logout-all", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("self logout all: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSessionsNotConfigured(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	rec := env.do(http.MethodGet, "/api/v1/users/"+alice.String()+"/sessions", "", nil)
	if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "not_configured") {
		t.Fatalf("want 501 not_configured, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodGet, "/api/v1/me/sessions", "alice", nil); rec.Code != http.StatusNotImplemented {
		t.Fatalf("self sessions without keycloak: %d", rec.Code)
	}
}
