package keycloak

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExchangeUserToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/realms/main/protocol/openid-connect/token" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = r.ParseForm()
		switch r.Form.Get("grant_type") {
		case "client_credentials":
			_, _ = w.Write([]byte(`{"access_token":"svc-token","expires_in":300}`))
		case "urn:ietf:params:oauth:grant-type:token-exchange":
			if r.Form.Get("requested_subject") == "" || r.Form.Get("audience") != "calendar-web" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_request"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"user-token","expires_in":60}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	admin, err := New(Config{BaseURL: srv.URL, Realm: "main", ClientID: "iam-service", ClientSecret: "s3", HTTP: srv.Client()})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	tok, ttl, err := admin.ExchangeUserToken(context.Background(), "user-1", "calendar-web")
	if err != nil || tok != "user-token" || ttl <= 0 {
		t.Fatalf("exchange: tok=%q ttl=%v err=%v", tok, ttl, err)
	}
}
