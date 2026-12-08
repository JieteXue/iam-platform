package authn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchDiscoveryRewritesJWKSHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"jwks_uri":"http://public.example.com/auth/realms/main/protocol/openid-connect/certs"}`))
	}))
	defer srv.Close()

	doc, err := fetchDiscovery(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if want := srv.URL + "/auth/realms/main/protocol/openid-connect/certs"; doc.JWKSURI != want {
		t.Fatalf("jwks = %q, want %q", doc.JWKSURI, want)
	}
}

func TestFetchDiscoveryRejectsMissingJWKS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	if _, err := fetchDiscovery(context.Background(), srv.URL); err == nil {
		t.Fatal("missing jwks_uri accepted")
	}
}
