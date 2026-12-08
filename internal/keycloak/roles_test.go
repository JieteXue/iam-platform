package keycloak

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHasRealmRole(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/main/protocol/openid-connect/token":
			_, _ = w.Write([]byte(`{"access_token":"admin-token","expires_in":60}`))
		case "/admin/realms/main/users/u1/role-mappings/realm":
			if r.Header.Get("Authorization") != "Bearer admin-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`[{"id":"r1","name":"iam-admin"},{"id":"r2","name":"offline_access"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	admin, err := New(Config{BaseURL: srv.URL, Realm: "main", ClientID: "svc", ClientSecret: "s3cr3t", HTTP: srv.Client()})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	ok, err := admin.HasRealmRole(context.Background(), "u1", "iam-admin")
	if err != nil || !ok {
		t.Fatalf("expected admin role, got ok=%v err=%v", ok, err)
	}
	ok, err = admin.HasRealmRole(context.Background(), "u1", "nobody")
	if err != nil || ok {
		t.Fatalf("unexpected role, got ok=%v err=%v", ok, err)
	}
}
