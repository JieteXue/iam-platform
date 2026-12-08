package api

// Contract tests for the service (machine) surface: OIDC_CLIENT_PLATFORMS is
// the only thing standing between a platform's backend and the IAM-wide
// authorization data, so every service route must apply it — checks, batches,
// and the per-user views. Callers without iam-service/iam-admin are refused
// outright, and a machine token can never ask about a platform it was not
// granted.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

type svcSigner struct {
	key *rsa.PrivateKey
	kid string
}

func newSvcSigner(t *testing.T) *svcSigner {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return &svcSigner{key: key, kid: "svc-test-key"}
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (s *svcSigner) jwks() map[string]any {
	return map[string]any{"keys": []any{map[string]any{
		"kty": "RSA", "kid": s.kid, "use": "sig", "alg": "RS256",
		"n": b64url(s.key.N.Bytes()),
		"e": b64url(big.NewInt(int64(s.key.E)).Bytes()),
	}}}
}

// token mints an RS256 access token. exp is one hour out; issuer must match the
// fake provider's discovery document or go-oidc rejects it.
func (s *svcSigner) token(t *testing.T, issuer string, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"alg": "RS256", "typ": "JWT", "kid": s.kid}
	payload := map[string]any{"iss": issuer, "iat": 1700000000, "exp": 2000000000}
	for k, v := range claims {
		payload[k] = v
	}
	hj, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("header: %v", err)
	}
	pj, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	signing := b64url(hj) + "." + b64url(pj)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signing + "." + b64url(sig)
}

// svcOIDCProvider serves discovery + JWKS for the test signer, so authn.New can
// build a real oidc-mode authenticator with working signature verification.
func svcOIDCProvider(t *testing.T, s *svcSigner) string {
	t.Helper()
	var issuer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                issuer,
				"authorization_endpoint":                issuer + "/auth",
				"token_endpoint":                        issuer + "/token",
				"userinfo_endpoint":                     issuer + "/userinfo",
				"jwks_uri":                              issuer + "/jwks",
				"response_types_supported":              []string{"code"},
				"subject_types_supported":               []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(s.jwks())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	issuer = srv.URL
	return issuer
}

// newServiceScopeHandler builds an oidc-mode API where the machine client
// "platform-a-api" may only query the platforms in allowlist (semicolon-free,
// "+"-separated list), while iam-service/iam-admin tokens stay unrestricted.
func newServiceScopeHandler(t *testing.T, st *store.Store, allowlist string) (http.Handler, string) {
	t.Helper()
	signer := newSvcSigner(t)
	issuer := svcOIDCProvider(t, signer)
	svcSigners[issuer] = signer
	auth, err := authn.New(context.Background(), config.Config{
		AuthMode: "oidc", OIDCIssuer: issuer,
		OIDCClientID: "iam-service", OIDCAdminRole: "iam-admin", OIDCServiceRole: "iam-service",
		OIDCClientPlatforms: allowlist,
	})
	if err != nil {
		t.Fatalf("oidc authenticator: %v", err)
	}
	return NewWithOptions(st, auth, Options{Registration: devPolicy()}), issuer
}

func svcToken(t *testing.T, issuer string, claims map[string]any) string {
	t.Helper()
	// Reuse a signer bound to the same key the provider publishes: the handler
	// factory creates one signer per call, so tests mint through a package-level
	// helper keyed off the issuer instead.
	s, ok := svcSigners[issuer]
	if !ok {
		t.Fatalf("no signer registered for issuer %s", issuer)
	}
	return s.token(t, issuer, claims)
}

var svcSigners = map[string]*svcSigner{}

func serviceScopedToken(t *testing.T, issuer string) string {
	return svcToken(t, issuer, map[string]any{
		"sub": "svc-a-subject", "preferred_username": "service-account-platform-a-api",
		"azp": "platform-a-api", "email_verified": true,
	})
}

func serviceTrustedToken(t *testing.T, issuer string) string {
	return svcToken(t, issuer, map[string]any{
		"sub": "svc-cal-subject", "preferred_username": "service-account-calendar-api",
		"azp": "calendar-api", "email_verified": true,
		"realm_access": map[string]any{"roles": []string{"iam-service"}},
	})
}

func plainUserToken(t *testing.T, issuer string) string {
	return svcToken(t, issuer, map[string]any{
		"sub": "sub-user", "preferred_username": "somebody",
		"azp": "iam-admin-web", "email_verified": true,
		"realm_access": map[string]any{"roles": []string{}},
	})
}

// TestServiceScopeCheck enforces the per-client platform allowlist on the
// single check endpoint, and shows what a trusted service gets for a platform
// that does not exist.
func TestServiceScopeCheck(t *testing.T) {
	e := newPlatformAdminEnv(t)
	h, issuer := newServiceScopeHandler(t, e.st, "platform-a-api=teaching")
	scoped := serviceScopedToken(t, issuer)
	trusted := serviceTrustedToken(t, issuer)
	user := plainUserToken(t, issuer)

	check := func(platform string) map[string]any {
		return map[string]any{"user_id": authzAlice.String(), "platform": platform, "action": "user.manage"}
	}

	t.Run("allowlisted platform is served", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodPost, "/api/v1/authorization/check", scoped, check("teaching"))
		if rec.Code != http.StatusOK {
			t.Fatalf("teaching check: %d %s", rec.Code, rec.Body.String())
		}
		d := decodeInto[model.Decision](t, rec)
		if !d.Allowed || d.Platform != "teaching" {
			t.Fatalf("unexpected decision: %+v", d)
		}
	})

	t.Run("other platform is forbidden", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodPost, "/api/v1/authorization/check", scoped, check("research"))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("research check with scoped client: %d %s", rec.Code, rec.Body.String())
		}
		if msg := authzErr(t, rec).Error.Message; !strings.Contains(msg, "not allowed to query platform research") {
			t.Fatalf("unexpected message %q", msg)
		}
	})

	t.Run("trusted service token is unrestricted", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodPost, "/api/v1/authorization/check", trusted, check("research"))
		if rec.Code != http.StatusOK {
			t.Fatalf("trusted research check: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("plain user token is refused", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodPost, "/api/v1/authorization/check", user, check("teaching"))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("user token on service route: %d %s", rec.Code, rec.Body.String())
		}
		if msg := authzErr(t, rec).Error.Message; !strings.Contains(msg, "not allowed to query authorization") {
			t.Fatalf("unexpected message %q", msg)
		}
	})

	t.Run("unknown platform", func(t *testing.T) {
		// The allowlist is consulted before platform existence is known, so a
		// scoped client learns nothing about whether "ghost" exists.
		rec := doBearer(t, h, http.MethodPost, "/api/v1/authorization/check", scoped, check("ghost"))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("scoped ghost check: %d %s", rec.Code, rec.Body.String())
		}
		// A trusted service gets a normal deny decision, not a 404: identity and
		// platform resolution are "not found" reasons, not HTTP errors.
		rec = doBearer(t, h, http.MethodPost, "/api/v1/authorization/check", trusted, check("ghost"))
		if rec.Code != http.StatusOK {
			t.Fatalf("trusted ghost check: %d %s", rec.Code, rec.Body.String())
		}
		d := decodeInto[model.Decision](t, rec)
		if d.Allowed || d.Reason != "platform not found" {
			t.Fatalf("unknown platform must deny with 'platform not found': %+v", d)
		}
		t.Logf("FINDING[info]: unknown platforms on the service surface are 403 (scoped) / 200 deny (trusted); no 404 exists")
	})
}

// TestServiceScopeBatch pins all-or-nothing platform checking: a batch that
// touches a forbidden platform must fail whole, without leaking the decisions
// that were already computable.
func TestServiceScopeBatch(t *testing.T) {
	e := newPlatformAdminEnv(t)
	h, issuer := newServiceScopeHandler(t, e.st, "platform-a-api=teaching")
	scoped := serviceScopedToken(t, issuer)

	one := func(platform string) map[string]any {
		return map[string]any{"user_id": authzAlice.String(), "platform": platform, "action": "user.manage"}
	}

	rec := doBearer(t, h, http.MethodPost, "/api/v1/authorization/check-batch", scoped, map[string]any{
		"checks": []any{one("teaching"), one("research")},
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mixed batch: %d %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, "decision_id") || strings.Contains(body, `"items"`) {
		t.Fatalf("mixed batch must not return partial decisions: %s", body)
	}
	if n := len(decodeInto[map[string]any](t, rec)); n != 1 {
		t.Fatalf("forbidden batch body must be an error envelope only, got %d keys", n)
	}

	rec = doBearer(t, h, http.MethodPost, "/api/v1/authorization/check-batch", scoped, map[string]any{
		"checks": []any{one("teaching"), one("teaching")},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("in-scope batch: %d %s", rec.Code, rec.Body.String())
	}
	items := decodeInto[struct {
		Items []model.Decision `json:"items"`
		Total int              `json:"total"`
	}](t, rec)
	if items.Total != 2 || len(items.Items) != 2 {
		t.Fatalf("in-scope batch must answer every row: %+v", items)
	}
}

// TestServiceScopeUserViews covers the per-user read endpoints that platforms
// use to render "what can this person do here".
func TestServiceScopeUserViews(t *testing.T) {
	e := newPlatformAdminEnv(t)
	h, issuer := newServiceScopeHandler(t, e.st, "platform-a-api=teaching")
	scoped := serviceScopedToken(t, issuer)
	trusted := serviceTrustedToken(t, issuer)

	userPath := "/api/v1/users/" + authzAlice.String()

	for _, row := range []struct {
		name string
		path string
	}{
		{"effective-permissions", userPath + "/effective-permissions?platform=teaching"},
		{"effective-roles", userPath + "/effective-roles?platform=teaching"},
		{"authorization-sources", userPath + "/authorization-sources?platform=teaching&permission=user.manage"},
	} {
		path := row.path
		t.Run(row.name+" in scope", func(t *testing.T) {
			rec := doBearer(t, h, http.MethodGet, path, scoped, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
			}
		})
		crossed := strings.Replace(path, "platform=teaching", "platform=research", 1)
		t.Run(row.name+" out of scope", func(t *testing.T) {
			rec := doBearer(t, h, http.MethodGet, crossed, scoped, nil)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s: %d %s", crossed, rec.Code, rec.Body.String())
			}
			if !strings.Contains(authzErr(t, rec).Error.Message, "not allowed to query platform research") {
				t.Fatalf("%s: unexpected message %q", crossed, rec.Body.String())
			}
		})
	}

	// effective-roles is the one view where a missing platform is tolerated for
	// unrestricted callers but must never silently widen for a scoped client.
	t.Run("effective-roles without platform", func(t *testing.T) {
		rec := doBearer(t, h, http.MethodGet, userPath+"/effective-roles", scoped, nil)
		if rec.Code != http.StatusForbidden || !strings.Contains(authzErr(t, rec).Error.Message, "platform query parameter is required") {
			t.Fatalf("scoped client without platform: %d %s", rec.Code, rec.Body.String())
		}
		rec = doBearer(t, h, http.MethodGet, userPath+"/effective-roles", trusted, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("trusted client without platform: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Logf("FINDING[info]: serviceRoutes expose no /users/{id}/memberships; the membership list is admin-only (listUserMemberships)")
}

// TestServiceScopeNonServiceCaller makes sure the service surface is closed to
// ordinary browser tokens even when they belong to a real, verified user.
func TestServiceScopeNonServiceCaller(t *testing.T) {
	e := newPlatformAdminEnv(t)
	h, issuer := newServiceScopeHandler(t, e.st, "platform-a-api=teaching")
	user := plainUserToken(t, issuer)

	paths := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/authorization/check", map[string]any{"user_id": authzAlice.String(), "platform": "teaching", "action": "user.manage"}},
		{http.MethodPost, "/api/v1/authorization/check-batch", map[string]any{"checks": []any{}}},
		{http.MethodGet, "/api/v1/users/" + authzAlice.String() + "/effective-permissions?platform=teaching", nil},
		{http.MethodGet, "/api/v1/users/" + authzAlice.String() + "/effective-roles?platform=teaching", nil},
		{http.MethodGet, "/api/v1/users/" + authzAlice.String() + "/authorization-sources?platform=teaching&permission=user.manage", nil},
	}
	for _, p := range paths {
		rec := doBearer(t, h, p.method, p.path, user, p.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s with user token: %d %s", p.method, p.path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(authzErr(t, rec).Error.Message, "not allowed to query authorization") {
			t.Fatalf("%s %s: unexpected message %q", p.method, p.path, rec.Body.String())
		}
	}
}
