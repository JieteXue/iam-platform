package authn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A personal access token authenticates as its owner without touching Keycloak,
// which is what lets a platform administrator run iamctl from their laptop.
func TestPersonalAccessTokenAuthenticates(t *testing.T) {
	a := &Authenticator{mode: "oidc", adminRole: "iam-admin", serviceRole: "iam-service", clientID: "iam-service"}
	a.SetTokenResolver(func(ctx context.Context, secret string) (Identity, bool) {
		if secret != "iam_pat_good" {
			return Identity{}, false
		}
		return Identity{
			Username: "toby", Email: "toby@example.edu", EmailVerified: true,
			Issuer: "https://idp", Subject: "sub-1", DisplayName: "梁皓然",
		}, true
	})

	var got Identity
	h := a.RequireAuthenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = IdentityFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/platforms", nil)
	req.Header.Set("Authorization", "Bearer iam_pat_good")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("valid token: %d %s", rec.Code, rec.Body.String())
	}
	if got.Username != "toby" || got.Subject != "sub-1" || !got.EmailVerified {
		t.Fatalf("wrong identity: %+v", got)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/platforms", nil)
	req.Header.Set("Authorization", "Bearer iam_pat_revoked")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token should be 401: %d %s", rec.Code, rec.Body.String())
	}

	// The global admin surface refuses tokens so a leaked CLI token cannot
	// reach /api/v1/users.
	admin := a.RequireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	req.Header.Set("Authorization", "Bearer iam_pat_good")
	admin.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin surface should forbid PATs: %d %s", rec.Code, rec.Body.String())
	}
}

// An admin's personal token may drive the global admin API, but only when the
// resolver marked it as admin (owner holds the role, token not platform-scoped).
func TestPersonalAccessTokenAdminSurface(t *testing.T) {
	a := &Authenticator{mode: "oidc", adminRole: "iam-admin", serviceRole: "iam-service", clientID: "iam-service"}
	a.SetTokenResolver(func(ctx context.Context, secret string) (Identity, bool) {
		switch secret {
		case "iam_pat_admin":
			return Identity{Username: "root", Subject: "s1", GlobalAdmin: true}, true
		case "iam_pat_plain":
			return Identity{Username: "toby", Subject: "s2", GlobalAdmin: false}, true
		default:
			return Identity{}, false
		}
	})
	h := a.RequireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IdentityFrom(r.Context()).GlobalAdmin {
			t.Fatal("identity must keep GlobalAdmin on the admin surface")
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	req.Header.Set("Authorization", "Bearer iam_pat_admin")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("admin PAT should pass: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	req.Header.Set("Authorization", "Bearer iam_pat_plain")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin PAT should be forbidden: %d %s", rec.Code, rec.Body.String())
	}
}
