package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/JieteXue/iam-platform/internal/model"
)

// GitHub semantics: Jet and jet are the same account name, so they may never
// coexist, while the stored/displayed casing stays as typed.
func TestUsernameUniquenessIsCaseInsensitive(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	first, err := st.CreateUser(ctx, model.CreateUserInput{Username: "Jet", DisplayName: "Jet"}, "test")
	if err != nil {
		t.Fatalf("create Jet: %v", err)
	}
	if first.Username != "Jet" {
		t.Fatalf("casing not preserved: %q", first.Username)
	}
	for _, name := range []string{"jet", "JET", "Jet"} {
		if _, err := st.CreateUser(ctx, model.CreateUserInput{Username: name, DisplayName: name}, "test"); !errors.Is(err, ErrConflict) {
			t.Fatalf("creating %q should conflict, got %v", name, err)
		}
	}
	// The single row stays reachable through any casing and keeps its casing.
	for _, lookup := range []string{"jet", "JET", "Jet"} {
		got, err := st.FindUserByUsername(ctx, lookup)
		if err != nil {
			t.Fatalf("lookup %q: %v", lookup, err)
		}
		if got.ID != first.ID || got.Username != "Jet" {
			t.Fatalf("lookup %q returned %q (%s), want Jet (%s)", lookup, got.Username, got.ID, first.ID)
		}
	}
}

// Migration snapshots keep the old directory name; the person's own Keycloak
// username replaces it the first time they sign in (and never steals a name
// another account already holds).
func TestProvisionAdoptsIdPUsername(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	policy := DefaultProvisionPolicy()

	migrated, err := st.CreateUser(ctx, model.CreateUserInput{Username: "old-name", DisplayName: "Old Name", Email: "old@example.edu"}, "migration")
	if err != nil {
		t.Fatalf("create migrated user: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider) VALUES ($1,'https://idp','sub-1','keycloak')`, migrated.ID); err != nil {
		t.Fatalf("bind identity: %v", err)
	}

	res, err := st.ProvisionUser(ctx, OIDCClaims{
		Issuer: "https://idp", Subject: "sub-1", Username: "Toby",
		DisplayName: "Toby Liang", Email: "old@example.edu", EmailVerified: true,
	}, policy)
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if res.User.Username != "Toby" {
		t.Fatalf("username not synced from IdP: got %q want Toby", res.User.Username)
	}
	// A case-only difference on the next sign-in only refreshes the casing.
	res, err = st.ProvisionUser(ctx, OIDCClaims{Issuer: "https://idp", Subject: "sub-1", Username: "toby", Email: "old@example.edu", EmailVerified: true}, policy)
	if err != nil {
		t.Fatalf("provision case-only: %v", err)
	}
	if res.User.Username != "toby" {
		t.Fatalf("case-only sync failed: %q", res.User.Username)
	}

	// Somebody else answers to the name the IdP now reports: keep ours.
	if _, err := st.CreateUser(ctx, model.CreateUserInput{Username: "Marie", DisplayName: "Marie"}, "test"); err != nil {
		t.Fatalf("create other: %v", err)
	}
	second, err := st.CreateUser(ctx, model.CreateUserInput{Username: "snapshot", DisplayName: "Snapshot"}, "migration")
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider) VALUES ($1,'https://idp','sub-2','keycloak')`, second.ID); err != nil {
		t.Fatalf("bind identity 2: %v", err)
	}
	res, err = st.ProvisionUser(ctx, OIDCClaims{Issuer: "https://idp", Subject: "sub-2", Username: "marie", EmailVerified: true}, policy)
	if err != nil {
		t.Fatalf("provision conflict case: %v", err)
	}
	if res.User.Username != "snapshot" {
		t.Fatalf("conflicting username was taken over: %q", res.User.Username)
	}
}

// The rest of the migration snapshot is refreshed too: email and staff id come
// from the IdP, while a Chinese display name survives a Latin-only IdP name.
func TestProvisionRefreshesMigratedProfile(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	migrated, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "lianghaoran", DisplayName: "梁皓然", Email: "old@example.edu", EmployeeID: "migrated-7",
	}, "migration")
	if err != nil {
		t.Fatalf("create migrated user: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO iam.iam_identity(user_id, issuer, subject, provider) VALUES ($1,'https://idp','sub-9','keycloak')`, migrated.ID); err != nil {
		t.Fatalf("bind identity: %v", err)
	}

	got, err := st.ProvisionUser(ctx, OIDCClaims{
		Issuer: "https://idp", Subject: "sub-9", Username: "Toby", DisplayName: "Haoran Liang",
		Email: "lianghaoran@example.edu", EmailVerified: true, EmployeeID: "20263122004",
	}, DefaultProvisionPolicy())
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	u := got.User
	if u.Username != "Toby" || u.Email != "lianghaoran@example.edu" || u.EmployeeID != "20263122004" {
		t.Fatalf("migration snapshot not refreshed: %+v", u)
	}
	if u.DisplayName != "梁皓然" {
		t.Fatalf("Chinese display name lost: %q", u.DisplayName)
	}
}
