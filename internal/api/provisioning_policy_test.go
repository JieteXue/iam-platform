package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/store"
)

func TestRegistrationEmailDomainPolicy(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{
		Mode: "invite", LinkByVerifiedEmail: true,
		AllowedEmailDomains: []string{"example.edu"},
	})

	allowed, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-1",
		Username: "staff1", DisplayName: "Staff One", Email: "staff1@example.edu", EmailVerified: true,
	}, store.ProvisionPolicy{Mode: "invite", AllowedEmailDomains: []string{"example.edu"}})
	if err != nil || !allowed.Created {
		t.Fatalf("allowed domain should be created: %+v %v", allowed, err)
	}

	_, err = env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-2",
		Username: "outsider", Email: "outsider@gmail.com", EmailVerified: true,
	}, store.ProvisionPolicy{Mode: "invite", AllowedEmailDomains: []string{"example.edu"}})
	if !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("outside domain should be rejected, got %v", err)
	}

	// Unverified example address cannot prove the domain.
	_, err = env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-3",
		Username: "unverified", Email: "unverified@example.edu", EmailVerified: false,
	}, store.ProvisionPolicy{Mode: "invite", AllowedEmailDomains: []string{"example.edu"}})
	if !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("unverified email should be rejected, got %v", err)
	}

	// Handler mapping.
	rec := env.do(http.MethodGet, "/api/v1/me/platforms", "outsider2", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "registration_not_allowed") {
		t.Fatalf("expected registration_not_allowed, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestJoinCodeExemptsDomainPolicy(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "invite", AllowedEmailDomains: []string{"example.edu"}})
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	// Global admin (no dev header) creates the platform, role and join code.
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "guest-platform", "name": "Guest", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	base := "/api/v1/platform-admin/" + platform.ID.String()
	_, role := apiCall(t, env, http.MethodPost, base+"/roles", "", map[string]any{"code": "guest", "name": "Guest"})
	rec = env.do(http.MethodPost, base+"/join-codes", "", map[string]any{
		"name": "guests", "default_role_ids": []string{role["id"].(string)}, "require_approval": false,
	})
	code := decodeInto[struct {
		JoinCode struct {
			Code string `json:"code"`
		} `json:"join_code"`
	}](t, rec).JoinCode.Code

	// A guest registers a gmail address through the join code.
	if rec := env.do(http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "",
		map[string]any{"email": "guest@gmail.com"}); rec.Code != http.StatusCreated {
		t.Fatalf("guest registration: %d %s", rec.Code, rec.Body.String())
	}

	// Provisioning that gmail identity is allowed because of the pending join code.
	res, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-guest",
		Username: "guest", DisplayName: "Guest", Email: "guest@gmail.com", EmailVerified: true,
	}, store.ProvisionPolicy{Mode: "invite", AllowedEmailDomains: []string{"example.edu"}})
	if err != nil || !res.Created {
		t.Fatalf("join-code guest should bypass the domain policy: %+v %v", res, err)
	}
}

func TestEmployeeIDRequirementAndStorage(t *testing.T) {
	policy := store.ProvisionPolicy{Mode: "invite", RequireEmployeeID: true}
	env := newEnvWithPolicy(t, policy)

	_, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-no-id",
		Username: "noid", Email: "noid@example.edu", EmailVerified: true,
	}, policy)
	if !errors.Is(err, store.ErrValidation) {
		t.Fatalf("missing employee id should be rejected, got %v", err)
	}

	res, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-with-id",
		Username: "withid", DisplayName: "With ID", Email: "withid@example.edu",
		EmailVerified: true, EmployeeID: "W-1001",
	}, policy)
	if err != nil {
		t.Fatalf("provision with employee id: %v", err)
	}
	if res.User.EmployeeID != "W-1001" {
		t.Fatalf("employee id not stored: %+v", res.User)
	}
}

func TestKeycloakProfileEnrichesProvisioning(t *testing.T) {
	srv, _ := fakeKeycloak(t)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", ClientID: "iam-session-admin", ClientSecret: "s3cret", HTTP: srv.Client(),
	})
	if err != nil || admin == nil {
		t.Fatalf("keycloak admin: %v", err)
	}
	env := newEnvWithOptions(t, Options{
		Registration: store.ProvisionPolicy{
			Mode: "invite", RequireEmployeeID: true, AllowedEmailDomains: []string{"example.edu"},
		},
		Keycloak: admin,
	})
	rec := env.do(http.MethodGet, "/api/v1/me/profile", "newstaff", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeInto[struct {
		User struct {
			DisplayName string `json:"display_name"`
			Email       string `json:"email"`
			EmployeeID  string `json:"employee_id"`
			Status      string `json:"status"`
		} `json:"user"`
	}](t, rec)
	if body.User.EmployeeID != "W-2002" || body.User.Email != "newstaff@example.edu" || body.User.Status != "pending" {
		t.Fatalf("profile enrichment failed: %+v", body.User)
	}
	if body.User.DisplayName != "New Staff" {
		t.Fatalf("display name from keycloak not applied: %+v", body.User)
	}
}

// A registration that reaches the API without the profile fields the policy
// requires must fail loudly instead of creating a half-populated IAM row.
func TestIncompleteRegistrationProfileIsRejected(t *testing.T) {
	policy := store.ProvisionPolicy{Mode: "invite", RequireEmployeeID: true}
	env := newEnvWithPolicy(t, policy)

	rec := env.do(http.MethodGet, "/api/v1/me/profile", "newcomer", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "profile_incomplete") {
		t.Fatalf("expected profile_incomplete, got %d %s", rec.Code, rec.Body.String())
	}
	if _, err := env.st.GetUserByIdentity(t.Context(), "dev", "dev:newcomer"); err == nil {
		t.Fatalf("no IAM row may exist before the profile is complete")
	} else if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("identity lookup: %v", err)
	}
}

func TestRegistrationProfileWithoutEmployeeIDIsIncomplete(t *testing.T) {
	policy := store.ProvisionPolicy{Mode: "invite", RequireEmployeeID: true}
	env := newEnvWithPolicy(t, policy)
	_, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-no-id",
		Username: "noid", DisplayName: "No Id", Email: "noid2@example.edu", EmailVerified: true,
	}, policy)
	if !errors.Is(err, store.ErrProfileIncomplete) {
		t.Fatalf("missing employee id should be profile_incomplete, got %v", err)
	}
}

// A Keycloak user that is deleted and registered again gets a new subject.
// The IAM account still points at the old, now-missing subject: the API must
// drop that stale binding instead of locking the person out forever.
func TestStaleIdentityIsRelinked(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/main/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "kc-admin", "expires_in": 300})
	})
	mux.HandleFunc("/admin/realms/main/users/kc-old", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/admin/realms/main/users/dev:alice", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "dev:alice", "username": "alice", "email": "alice@dev.local",
			"emailVerified": true, "firstName": "Alice", "lastName": "Zhang",
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	admin, err := keycloak.New(keycloak.Config{
		BaseURL: srv.URL, Realm: "main", ClientID: "iam-session-admin", ClientSecret: "s3cret", HTTP: srv.Client(),
	})
	if err != nil {
		t.Fatalf("keycloak admin: %v", err)
	}
	env := newEnvWithOptions(t, Options{
		Registration: store.ProvisionPolicy{Mode: "open", LinkByVerifiedEmail: true},
		Keycloak:     admin,
	})

	// Old account bound to a Keycloak user that no longer exists.
	old, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "dev", Subject: "kc-old", Username: "alice", DisplayName: "Alice Zhang",
		Email: "alice@dev.local", EmailVerified: true,
	}, store.ProvisionPolicy{Mode: "open"})
	if err != nil {
		t.Fatalf("seed old account: %v", err)
	}

	rec := env.do(http.MethodGet, "/api/v1/me/profile", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stale identity should be repaired: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeInto[struct {
		User struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"user"`
	}](t, rec)
	if body.User.ID != old.User.ID.String() {
		t.Fatalf("should relink the same account, got %s want %s", body.User.ID, old.User.ID)
	}
	identities, err := env.st.ListIdentities(t.Context(), old.User.ID)
	if err != nil {
		t.Fatalf("list identities: %v", err)
	}
	if len(identities) != 1 || identities[0].Subject != "dev:alice" {
		t.Fatalf("expected only the new identity, got %+v", identities)
	}
}

func TestSplitDisplayNameFallback(t *testing.T) {
	cases := []struct{ display, username, first, last, chinese string }{
		{"Jiete XUE", "jet", "Jiete", "XUE", ""},
		{"张三", "zhangsan", "", "", "张三"},
		{"Jiete", "jet", "Jiete", "", ""},
		{"jet", "jet", "", "", ""},
		{"a@b.com", "jet", "", "", ""},
	}
	for _, c := range cases {
		f, l, cn := splitDisplayName(c.display, c.username)
		if f != c.first || l != c.last || cn != c.chinese {
			t.Fatalf("splitDisplayName(%q) = %q/%q/%q, want %q/%q/%q", c.display, f, l, cn, c.first, c.last, c.chinese)
		}
	}
}
