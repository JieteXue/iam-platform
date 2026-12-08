package api

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

func TestSharedAttributesResolution(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()

	suffix := uuid.NewString()[:8]
	owner, err := st.CreateUser(ctx, model.CreateUserInput{
		Username: "share-" + suffix, DisplayName: "Share", Email: "share-" + suffix + "@example.edu",
		EmployeeID: "SHR" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	declared := []string{"username", "github_login"}
	declaredCode := "declared-" + suffix
	pDeclared, err := st.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: declaredCode, Name: declaredCode, OwnerUserIDs: []uuid.UUID{owner.ID}, RequestedAttributes: &declared,
	}, "test")
	if err != nil {
		t.Fatalf("create declared platform: %v", err)
	}
	legacyCode := "legacy-" + suffix
	legacyPlatform, err := st.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: legacyCode, Name: legacyCode, OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create legacy platform: %v", err)
	}
	t.Cleanup(func() {
		_ = st.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_platform WHERE id='%s'`, pDeclared.ID))
		_ = st.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_platform WHERE id='%s'`, legacyPlatform.ID))
		_ = st.Exec(ctx, fmt.Sprintf(`DELETE FROM iam.iam_user WHERE id='%s'`, owner.ID))
	})

	srv := &Server{store: st, publicLoginClientID: "iam-admin-web"}
	call := func(id authn.Identity) (map[string]bool, bool) {
		r := httptest.NewRequest("GET", "/api/v1/me/profile", nil)
		r = r.WithContext(authn.WithIdentity(r.Context(), id))
		return srv.sharedAttributes(r)
	}

	set, isDeclared := call(authn.Identity{Username: "u", Azp: declaredCode + "-web"})
	if !isDeclared || !set["username"] || !set["github_login"] || set["email"] {
		t.Fatalf("declared platform: declared=%v set=%v", isDeclared, set)
	}
	if _, isDeclared := call(authn.Identity{Username: "u", Azp: legacyCode + "-web"}); isDeclared {
		t.Fatal("legacy platform must not filter")
	}
	if _, isDeclared := call(authn.Identity{Username: "u", Azp: "iam-admin-web"}); isDeclared {
		t.Fatal("the portal client keeps the full profile")
	}
	if _, isDeclared := call(authn.Identity{Username: "u", Azp: "unknown-client"}); !isDeclared {
		t.Fatal("an unknown client must be treated as declared with no attributes")
	}
	if set, _ := call(authn.Identity{Username: "u", Azp: "unknown-client"}); len(set) != 0 {
		t.Fatalf("unknown client got %v", set)
	}
	if _, isDeclared := call(authn.Identity{Username: "u", Azp: declaredCode + "-web", GlobalAdmin: true}); isDeclared {
		t.Fatal("global administrators keep the full profile")
	}
	if _, isDeclared := call(authn.Identity{Username: "u", Azp: declaredCode + "-web", ServiceAccount: true}); isDeclared {
		t.Fatal("service accounts keep the full profile")
	}
}

func TestPayloadFilters(t *testing.T) {
	user := map[string]any{
		"id": "u1", "username": "jet", "display_name": "Jiete", "email": "j@x",
		"email_verified": true, "employee_id": "E1", "github_login": "jetgh", "status": "active",
	}
	shared := map[string]bool{"user_id": true, "username": true, "github_login": true}
	got := filterUserPayload(user, shared)
	if got["status"] != "active" || got["username"] != "jet" || got["github_login"] != "jetgh" {
		t.Fatalf("kept %v", got)
	}
	for _, gone := range []string{"email", "display_name", "employee_id", "email_verified"} {
		if _, ok := got[gone]; ok {
			t.Fatalf("%s should be omitted", gone)
		}
	}

	profile := map[string]any{"first_name": "J", "last_name": "X", "chinese_name": "测", "employee_id": "E1"}
	if p := filterProfilePayload(profile, map[string]bool{"chinese_name": true}); len(p) != 1 || p["chinese_name"] != "测" {
		t.Fatalf("profile filter = %v", p)
	}

	identity := map[string]any{"issuer": "iss", "subject": "sub", "username": "jet", "email": "j@x", "global_admin": false}
	out := filterIdentityPayload(identity, map[string]bool{"username": true})
	if out["subject"] != "sub" || out["username"] != "jet" {
		t.Fatalf("identity = %v", out)
	}
	if _, ok := out["email"]; ok {
		t.Fatal("email must be omitted")
	}
	if _, ok := out["global_admin"]; ok {
		t.Fatal("global_admin is not shared with platforms")
	}
}

func TestAttributeChangeNeedsApproval(t *testing.T) {
	current := []string{"user_id", "username", "email"}
	cases := []struct {
		name     string
		current  []string
		proposed []string
		want     bool
	}{
		{"legacy switch needs review", nil, []string{"user_id", "username"}, true},
		{"L1 addition is self-service", current, []string{"user_id", "username", "email", "display_name"}, false},
		{"removing L2 is self-service", current, []string{"user_id", "username"}, false},
		{"adding L2 needs review", current, []string{"user_id", "username", "email", "github_login"}, true},
		{"adding L3 needs review", current, []string{"user_id", "username", "email", "employee_id"}, true},
		{"unchanged L2 stays self-service", current, []string{"user_id", "username", "email"}, false},
	}
	for _, tc := range cases {
		if got := attributeChangeNeedsApproval(tc.current, tc.proposed); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}
