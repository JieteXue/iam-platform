package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	gh "github.com/JieteXue/iam-platform/internal/github"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/secretbox"
	"github.com/JieteXue/iam-platform/internal/store"
)

// fakeOIDCKeycloak serves the client read used by platformOIDCOrigins.
func fakeOIDCKeycloak(t *testing.T, clientID string, webOrigins, redirects, logouts []string) *keycloak.Admin {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/main/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":300}`))
	})
	mux.HandleFunc("/admin/realms/main/clients", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("clientId") != clientID {
			_ = json.NewEncoder(w).Encode([]map[string]string{})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]string{{"id": "cid"}})
	})
	mux.HandleFunc("/admin/realms/main/clients/cid", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clientId": clientID, "redirectUris": redirects, "webOrigins": webOrigins,
			"attributes": map[string]string{"post.logout.redirect.uris": joinTest(logouts, "##")},
		})
	})
	mux.HandleFunc("/admin/realms/main/clients/cid/client-secret", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value":"secret"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", AdminRealm: "master",
		ClientID: "svc", ClientSecret: "s", HTTP: srv.Client(),
	})
	if err != nil {
		t.Fatalf("keycloak client: %v", err)
	}
	return admin
}

func joinTest(items []string, sep string) string {
	out := ""
	for i, v := range items {
		if i > 0 {
			out += sep
		}
		out += v
	}
	return out
}

// TestGitHubReturnToPlatformOrigins is the regression for IAM feedback:
// a platform that already registered OIDC web_origins must be able to start
// GitHub Connect without a GITHUB_RETURN_ORIGINS env change or a restart.
func TestGitHubReturnToPlatformOrigins(t *testing.T) {
	dbURL := testDatabaseURL(t)
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	suffix := uuid.NewString()[:8]
	owner, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "ghorig-" + suffix, DisplayName: "Origin Owner",
		Email: "ghorig-" + suffix + "@example.edu", EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	const issuer = "https://iam.test/auth/realms/main"
	subject := uuid.NewString()
	if _, err := st.CreateIdentity(ctx, owner.ID, issuer, subject, "keycloak", "test"); err != nil {
		t.Fatalf("create identity: %v", err)
	}
	code := "ghorig-" + suffix
	platform, err := st.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: code, Name: "Origin Test", OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	t.Cleanup(func() {
		_ = st.Exec(ctx, "DELETE FROM iam.iam_platform WHERE id='"+platform.ID.String()+"'")
		_ = st.Exec(ctx, "DELETE FROM iam.iam_user WHERE id='"+owner.ID.String()+"'")
	})

	const platformOrigin = "https://westlake-drawer.example.org"
	const redirectOrigin = "https://login.westlake-drawer.example.org"
	kc := fakeOIDCKeycloak(t, code+"-web",
		[]string{platformOrigin, "http://localhost:3010"},
		[]string{redirectOrigin + "/auth/callback"},
		[]string{platformOrigin + "/signed-out"},
	)
	key, err := secretbox.New(bytes.Repeat([]byte{5}, 32))
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}
	s := &Server{
		store: st, keycloak: kc, registration: store.ProvisionPolicy{Mode: "open"},
		publicBaseURL: "https://iam.test", publicLoginClientID: "iam-admin-web",
		githubReturnOrigins: []string{"https://env.example"},
		github:              gh.New("id", "secret"), githubTokenKey: key,
	}

	platformCtx := authn.WithIdentity(ctx, authn.Identity{
		Username: owner.Username, Email: owner.Email, EmailVerified: true,
		Issuer: issuer, Subject: subject,
		DisplayName: owner.DisplayName, TokenPlatforms: []string{platform.ID.String()},
	})
	cases := []struct {
		name string
		ctx  context.Context
		in   string
		want bool
	}{
		{"web origin", platformCtx, platformOrigin + "/account", true},
		{"web origin default port", platformCtx, platformOrigin + ":443/account", true},
		{"web origin root", platformCtx, platformOrigin + "/", true},
		{"localhost dev origin", platformCtx, "http://localhost:3010/account", true},
		{"redirect uri origin fallback", platformCtx, redirectOrigin + "/back", true},
		{"break-glass env origin", platformCtx, "https://env.example/x", true},
		{"other registered platform", authn.WithIdentity(ctx, authn.Identity{
			Username: owner.Username, Email: owner.Email, EmailVerified: true,
			Issuer: issuer, Subject: subject,
			TokenPlatforms: []string{uuid.NewString()},
		}), platformOrigin + "/account", false},
		{"plain http outside localhost", platformCtx, "http://westlake-drawer.example.org/account", false},
		{"unknown origin", platformCtx, "https://evil.example/cb", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ok := s.allowedReturnTo(tc.ctx, tc.in)
			if ok != tc.want {
				t.Fatalf("allowedReturnTo(%q) = %v want %v", tc.in, ok, tc.want)
			}
		})
	}

	// The browser session path resolves the platform from azp=<code>-web.
	azpCtx := authn.WithIdentity(ctx, authn.Identity{
		Username: owner.Username, Email: owner.Email, EmailVerified: true,
		Issuer: issuer, Subject: subject, Azp: code + "-web",
	})
	if _, ok := s.allowedReturnTo(azpCtx, platformOrigin+"/account"); !ok {
		t.Fatalf("azp platform origin was rejected")
	}

	// End to end: POST /github/connect accepts the platform origin.
	body, _ := json.Marshal(map[string]string{"return_to": platformOrigin + "/account"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/github/connect", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(platformCtx)
	rec := httptest.NewRecorder()
	s.githubConnect(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil || out.AuthorizeURL == "" {
		t.Fatalf("connect response: %v %q", err, rec.Body.String())
	}
}
