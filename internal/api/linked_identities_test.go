package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/store"
)

func fakeLinkedKeycloak(t *testing.T, idpAvailable bool) (*httptest.Server, *[]string) {
	t.Helper()
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/main/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "kc-admin", "expires_in": 300})
	})
	mux.HandleFunc("/admin/realms/main/users", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "find")
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "kc-1", "username": "dev-admin", "email": "dev-admin@dev.local", "emailVerified": true}})
	})
	mux.HandleFunc("/admin/realms/main/users/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/federated-identity") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "kc-1", "username": "dev-admin", "email": "dev-admin@dev.local", "emailVerified": true,
			"firstName": "Dev", "lastName": "Admin", "attributes": map[string][]string{"employeeId": {"DEV-1"}},
		})
	})
	mux.HandleFunc("/admin/realms/main/users/kc-1/federated-identity", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+"-list")
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"identityProvider": "github", "userId": "42", "userName": "octocat"},
		})
	})
	mux.HandleFunc("/admin/realms/main/users/kc-1/federated-identity/github", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "unlink-github")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/admin/realms/main/identity-provider/instances/github", func(w http.ResponseWriter, r *http.Request) {
		if !idpAvailable {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"alias": "github", "providerId": "github"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

func linkedTestEnv(t *testing.T, idpAvailable bool) (*platformAdminEnv, *[]string) {
	srv, calls := fakeLinkedKeycloak(t, idpAvailable)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", ClientID: "iam-session-admin", ClientSecret: "s3cret", HTTP: srv.Client(),
	})
	if err != nil || admin == nil {
		t.Fatalf("keycloak admin: %v", err)
	}
	return newEnvWithOptions(t, Options{Registration: store.ProvisionPolicy{Mode: "open", LinkByVerifiedEmail: true}, Keycloak: admin}), calls
}

func TestMyLinkedIdentitiesMapsGitHub(t *testing.T) {
	env, _ := linkedTestEnv(t, true)
	rec := env.do(http.MethodGet, "/api/v1/me/linked-identities", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeInto[struct {
		Items []struct {
			Provider   string `json:"provider"`
			Username   string `json:"username"`
			Subject    string `json:"subject"`
			ProfileURL string `json:"profile_url"`
			AvatarURL  string `json:"avatar_url"`
		} `json:"items"`
		Providers map[string]map[string]bool `json:"providers"`
	}](t, rec)
	if len(body.Items) != 1 || body.Items[0].Provider != "github" || body.Items[0].Username != "octocat" {
		t.Fatalf("unexpected items: %+v", body.Items)
	}
	if body.Items[0].ProfileURL != "https://github.com/octocat" || !strings.Contains(body.Items[0].AvatarURL, "octocat.png") {
		t.Fatalf("unexpected links: %+v", body.Items[0])
	}
	if !body.Providers["github"]["available"] {
		t.Fatalf("github should be available: %+v", body.Providers)
	}
}

func TestLinkedIdentitiesProviderUnavailable(t *testing.T) {
	env, _ := linkedTestEnv(t, false)
	rec := env.do(http.MethodGet, "/api/v1/me/linked-identities", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeInto[struct {
		Providers map[string]map[string]bool `json:"providers"`
	}](t, rec)
	if body.Providers["github"]["available"] {
		t.Fatalf("github should be unavailable: %+v", body.Providers)
	}
}

func TestUnlinkLinkedIdentityIsAllowlisted(t *testing.T) {
	env, calls := linkedTestEnv(t, true)
	if rec := env.do(http.MethodPost, "/api/v1/me/linked-identities/gitlab/unlink", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("gitlab should be rejected: %d %s", rec.Code, rec.Body.String())
	}
	for _, call := range *calls {
		if call == "unlink-github" {
			t.Fatalf("rejected provider must not reach Keycloak")
		}
	}
	if rec := env.do(http.MethodPost, "/api/v1/me/linked-identities/github/unlink", "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink github: %d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, call := range *calls {
		if call == "unlink-github" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a Keycloak unlink call, got %v", *calls)
	}
}

func TestAdminLinkedIdentities(t *testing.T) {
	env, _ := linkedTestEnv(t, true)
	rec := env.do(http.MethodGet, "/api/v1/me/profile", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body.String())
	}
	profile := decodeInto[struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}](t, rec)
	rec = env.do(http.MethodGet, "/api/v1/users/"+profile.User.ID+"/linked-identities", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin list: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeInto[struct {
		Items []struct {
			Provider string `json:"provider"`
		} `json:"items"`
	}](t, rec)
	if len(body.Items) != 1 || body.Items[0].Provider != "github" {
		t.Fatalf("unexpected admin items: %+v", body.Items)
	}
}
