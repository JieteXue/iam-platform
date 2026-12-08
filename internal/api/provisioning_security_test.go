package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/store"
)

// TestUsernameLinkingDefaultIsOff proves the safe default: an unknown identity
// whose username matches a pre-created IAM account must NOT take it over.
func TestUsernameLinkingDefaultIsOff(t *testing.T) {
	env := newEnvWithPolicy(t, store.DefaultProvisionPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	res, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-attacker",
		Username: "alice", DisplayName: "Alice", Email: "attacker@example.com", EmailVerified: true,
	}, store.DefaultProvisionPolicy())
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if !res.Created || res.Linked {
		t.Fatalf("default policy must create a new account, got %+v", res)
	}
	if res.User.ID == alice {
		t.Fatalf("attacker identity was linked to the existing alice account")
	}
	if res.User.Username == "alice" {
		t.Fatalf("new account must not reuse the taken username: %+v", res.User)
	}
	if res.User.Status != "pending" {
		t.Fatalf("new self-registered account must be pending, got %s", res.User.Status)
	}
}

// TestLinkRefusedWhenAccountHasIdentity: once an IAM account is bound to one
// login identity, a second Keycloak user cannot attach itself via username.
func TestLinkRefusedWhenAccountHasIdentity(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	rec := env.do(http.MethodPost, "/api/v1/users/"+alice.String()+"/identities", "",
		map[string]any{"issuer": "https://kc.example/realms/main", "subject": "sub-alice"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("bind identity: %d %s", rec.Code, rec.Body.String())
	}

	// Dev identity (issuer=dev, subject=dev:alice) is a different identity with
	// the same username: linking must be refused, not merged.
	rec = env.do(http.MethodGet, "/api/v1/me/platforms", "alice", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "identity_conflict") {
		t.Fatalf("expected identity_conflict, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestEmailLinkRequiresVerification: an unverified email must never claim an account.
func TestEmailLinkRequiresVerification(t *testing.T) {
	env := newEnvWithPolicy(t, store.DefaultProvisionPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	policy := store.ProvisionPolicy{Mode: "invite", LinkByVerifiedEmail: true, LinkByUsername: false}
	unverified, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-x",
		Username: "alice2", Email: "alice@example.edu", EmailVerified: false,
	}, policy)
	if err != nil {
		t.Fatalf("provision unverified: %v", err)
	}
	if unverified.User.ID == alice || unverified.Linked {
		t.Fatalf("unverified email must not link to an existing account: %+v", unverified)
	}

	verified, err := env.st.ProvisionUser(t.Context(), store.OIDCClaims{
		Issuer: "https://kc.example/realms/main", Subject: "sub-y",
		Username: "alice3", Email: "alice@example.edu", EmailVerified: true,
	}, policy)
	if err != nil {
		t.Fatalf("provision verified: %v", err)
	}
	if verified.User.ID != alice || !verified.Linked {
		t.Fatalf("verified email should link to alice: %+v", verified)
	}
}
