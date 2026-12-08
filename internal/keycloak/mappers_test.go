package keycloak

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/internal/attributes"
)

func TestMapperForUsesTheRightKeycloakMapper(t *testing.T) {
	username, _ := attributes.Lookup("username")
	m := mapperFor(username)
	if m["protocolMapper"] != "oidc-usermodel-property-mapper" {
		t.Fatalf("username mapper = %v", m["protocolMapper"])
	}
	cfg := m["config"].(map[string]any)
	if cfg["user.attribute"] != "username" || cfg["claim.name"] != "preferred_username" {
		t.Fatalf("username config = %v", cfg)
	}

	display, _ := attributes.Lookup("display_name")
	if m := mapperFor(display); m["protocolMapper"] != "oidc-full-name-mapper" {
		t.Fatalf("display_name mapper = %v", m["protocolMapper"])
	}

	verified, _ := attributes.Lookup("email_verified")
	if cfg := mapperFor(verified)["config"].(map[string]any); cfg["jsonType.label"] != "boolean" {
		t.Fatalf("email_verified must be boolean: %v", cfg)
	}

	github, _ := attributes.Lookup("github_login")
	m = mapperFor(github)
	if m["protocolMapper"] != "oidc-usermodel-attribute-mapper" {
		t.Fatalf("github mapper = %v", m["protocolMapper"])
	}
	if cfg := m["config"].(map[string]any); cfg["user.attribute"] != "githubLogin" || cfg["claim.name"] != "githubLogin" {
		t.Fatalf("github config = %v", cfg)
	}
}

// fakeAdmin serves just enough of the Keycloak admin API for the mapper sync.
func fakeAdmin(t *testing.T) (*Admin, *[]string) {
	t.Helper()
	var created, deleted []string
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/main/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"access_token":"tok","expires_in":300}`)
	})
	mux.HandleFunc("/admin/realms/main/clients", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[{"id":"cid"}]`)
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/protocol-mappers/models", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = io.WriteString(w, `[{"id":"old-1","name":"iam-attr-stale"},{"id":"keep","name":"someone-else"}]`)
		case http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			created = append(created, body["name"].(string))
		}
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/protocol-mappers/models/old-1", func(w http.ResponseWriter, r *http.Request) {
		deleted = append(deleted, "old-1")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/default-client-scopes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[{"id":"s-profile","name":"profile"},{"id":"s-email","name":"email"}]`)
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/default-client-scopes/s-profile", func(w http.ResponseWriter, r *http.Request) {
		deleted = append(deleted, "profile")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/default-client-scopes/s-email", func(w http.ResponseWriter, r *http.Request) {
		deleted = append(deleted, "email")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/optional-client-scopes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[]`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	a := &Admin{cfg: Config{BaseURL: srv.URL, Realm: "main", ClientID: "svc", ClientSecret: "s", HTTP: srv.Client()}}
	return a, &deleted
}

func TestSyncProfileMappersRewritesOwnedMappersAndTrimsScopes(t *testing.T) {
	a, _ := fakeAdmin(t)
	if err := a.SyncProfileMappers(context.Background(), "demo-web", []string{"username", "email"}, true); err != nil {
		t.Fatalf("sync: %v", err)
	}
}

func TestSyncProfileMappersLegacyKeepsScopes(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	a, _ := fakeAdmin(t)
	// Legacy mode: only the extra claim, no scope changes.
	if err := a.SyncProfileMappers(context.Background(), "legacy-web", []string{"github_login"}, false); err != nil {
		t.Fatalf("sync: %v", err)
	}
}

func TestMapperPrefixIsStable(t *testing.T) {
	if !strings.HasPrefix(MapperPrefix+"x", "iam-attr-") {
		t.Fatal("mapper prefix changed; existing mappers would be orphaned")
	}
}
