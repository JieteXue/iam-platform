package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

// fakeKeycloakAdmin serves just enough of the admin API for the profile paths:
// one user's profile and its updates.
type fakeKeycloakAdmin struct {
	mu      sync.Mutex
	profile map[string]any
	puts    []map[string]any
}

func (f *fakeKeycloakAdmin) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/main/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":300}`))
	})
	mux.HandleFunc("/admin/realms/main/users/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(f.profile)
		case http.MethodPut:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.puts = append(f.puts, body)
			f.profile = body
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	return mux
}

func newFakeKeycloak(t *testing.T, profile map[string]any) (*keycloak.Admin, *fakeKeycloakAdmin) {
	t.Helper()
	fake := &fakeKeycloakAdmin{profile: profile}
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", AdminRealm: "master",
		ClientID: "svc", ClientSecret: "s", HTTP: srv.Client(),
	})
	if err != nil {
		t.Fatalf("keycloak client: %v", err)
	}
	return admin, fake
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	return url
}

func completionRequest(id authn.Identity) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me/profile/completion", nil)
	return r.WithContext(authn.WithIdentity(r.Context(), id))
}

// TestProvisionBackfillsKeycloakFromIAM: a bound IAM row already knows the real
// name and staff id, so a drifted (empty) Keycloak profile is repaired instead
// of asking the person to retype it.
func TestProvisionBackfillsKeycloakFromIAM(t *testing.T) {
	url := testDatabaseURL(t)
	st, err := store.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	suffix := uuid.NewString()[:8]
	user, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "heal-" + suffix, DisplayName: "测试用户", Email: "heal-" + suffix + "@example.edu",
		EmployeeID: "H" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	issuer := "https://iam.test/auth/realms/main"
	subject := uuid.NewString()
	if _, err := st.CreateIdentity(ctx, user.ID, issuer, subject, "keycloak", "test"); err != nil {
		t.Fatalf("create identity: %v", err)
	}
	t.Cleanup(func() {
		_ = st.Exec(ctx, "DELETE FROM iam.iam_user WHERE id='"+user.ID.String()+"'")
	})

	// Keycloak lost the custom attributes: only a username is left.
	admin, fake := newFakeKeycloak(t, map[string]any{
		"id": subject, "username": user.Username, "email": user.Email,
		"emailVerified": true, "enabled": true,
	})
	srv := &Server{store: st, keycloak: admin, registration: store.ProvisionPolicy{Mode: "open", RequireEmployeeID: true}}

	r := completionRequest(authn.Identity{
		Issuer: issuer, Subject: subject, Username: user.Username, Email: user.Email, EmailVerified: true,
	})
	res, err := srv.provisionCaller(r)
	if err != nil {
		t.Fatalf("provision with self-heal: %v", err)
	}
	if res.User.ID != user.ID {
		t.Fatalf("provisioned the wrong user: %v", res.User.ID)
	}
	if len(fake.puts) == 0 {
		t.Fatal("expected a Keycloak backfill write")
	}
	attrs, _ := fake.puts[0]["attributes"].(map[string]any)
	if attrs == nil || attrs["employeeId"] == nil {
		t.Fatalf("backfill must carry the staff id, got %v", fake.puts[0])
	}
	if chinese, _ := attrs["chineseName"].([]any); len(chinese) == 0 {
		t.Fatalf("backfill must carry the Chinese name, got %v", fake.puts[0])
	}
}

// TestProfileCompletionFlow: a fresh identity with no IAM row can report what
// is missing and complete it from the portal.
func TestProfileCompletionFlow(t *testing.T) {
	url := testDatabaseURL(t)
	st, err := store.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	suffix := uuid.NewString()[:8]
	subject := uuid.NewString()
	issuer := "https://iam.test/auth/realms/main"
	username := "fresh-" + suffix
	admin, _ := newFakeKeycloak(t, map[string]any{
		"id": subject, "username": username, "email": username + "@example.edu",
		"emailVerified": true, "enabled": true,
	})
	srv := &Server{store: st, keycloak: admin, registration: store.ProvisionPolicy{Mode: "open", RequireEmployeeID: true}}
	t.Cleanup(func() {
		_ = st.Exec(ctx, "DELETE FROM iam.iam_user WHERE username='"+username+"'")
	})

	id := authn.Identity{Issuer: issuer, Subject: subject, Username: username, Email: username + "@example.edu", EmailVerified: true}

	state, ok := srv.profileCompletionState(completionRequest(id))
	if !ok {
		t.Fatal("completion state should be readable")
	}
	if !state.Required || len(state.Missing) != 2 {
		t.Fatalf("both fields should be missing: %+v", state)
	}

	body := `{"first_name":"Jiete","last_name":"Xue","chinese_name":"测试用户","employee_id":"E` + suffix[:6] + `"}`
	r := httptest.NewRequest(http.MethodPut, "/api/v1/me/profile/completion", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r = r.WithContext(authn.WithIdentity(r.Context(), id))
	rec := httptest.NewRecorder()
	srv.putProfileCompletion(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete profile: %d %s", rec.Code, rec.Body.String())
	}
	u, err := st.FindUserByUsername(ctx, username)
	if err != nil {
		t.Fatalf("the completion must provision the account: %v", err)
	}
	if u.EmployeeID != "E"+suffix[:6] {
		t.Fatalf("staff id not stored: %q", u.EmployeeID)
	}
	if u.DisplayName != "测试用户" {
		t.Fatalf("display name should prefer the Chinese name, got %q", u.DisplayName)
	}

	// A validation error must not touch the provider.
	r = httptest.NewRequest(http.MethodPut, "/api/v1/me/profile/completion", strings.NewReader(`{"first_name":"","last_name":"","chinese_name":"","employee_id":""}`))
	r.Header.Set("Content-Type", "application/json")
	r = r.WithContext(authn.WithIdentity(r.Context(), id))
	rec = httptest.NewRecorder()
	srv.putProfileCompletion(rec, r)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty names should be rejected: %d %s", rec.Code, rec.Body.String())
	}
}
