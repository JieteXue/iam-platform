package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/store"
)

// An applicant asks for a platform; a global administrator only approves or
// rejects. Approval creates the platform and makes the applicant its owner.
func TestPlatformRequestApproval(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "open"})

	rec := env.do(http.MethodPost, "/api/v1/me/platform-requests", "alice", map[string]any{
		"code":          "rcams2",
		"name":          "RCAMS 平台",
		"reason":        "科研数据平台",
		"redirect_uris": []string{"https://rcams.example.org/oidc/callback"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create request: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	}](t, rec)
	if created.Status != "pending" {
		t.Fatalf("request should start pending: %+v", created)
	}

	// A second pending request from the same person is refused.
	rec = env.do(http.MethodPost, "/api/v1/me/platform-requests", "alice", map[string]any{
		"code": "other", "name": "Other", "redirect_uris": []string{"https://other.example.org/cb"},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate pending request: %d %s", rec.Code, rec.Body.String())
	}

	// The applicant sees their own request; the reviewer queue lists it too.
	rec = env.do(http.MethodGet, "/api/v1/me/platform-requests", "alice", nil)
	if page := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec); page.Total != 1 {
		t.Fatalf("my requests: %+v", page)
	}
	rec = env.do(http.MethodGet, "/api/v1/platform-requests", "", nil)
	if page := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec); page.Total != 1 {
		t.Fatalf("reviewer queue: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodPost, "/api/v1/platform-requests/"+created.ID.String()+"/approve", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	approved := decodeInto[struct {
		Platform struct {
			ID   uuid.UUID `json:"id"`
			Code string    `json:"code"`
		} `json:"platform"`
		OIDCClientID string `json:"oidc_client_id"`
	}](t, rec)
	if approved.Platform.Code != "rcams2" || approved.OIDCClientID != "rcams2-web" {
		t.Fatalf("approval result: %+v", approved)
	}

	// The applicant is the owner of the new platform.
	rec = env.do(http.MethodGet, "/api/v1/platforms/"+approved.Platform.ID.String()+"/owners", "", nil)
	owners := decodeInto[struct {
		Items []struct {
			Username string `json:"username"`
		} `json:"items"`
	}](t, rec)
	if len(owners.Items) != 1 || !strings.HasPrefix(owners.Items[0].Username, "alice") {
		t.Fatalf("applicant should own the platform: %+v", owners.Items)
	}

	// Deciding twice is a conflict, not a second platform.
	if rec := env.do(http.MethodPost, "/api/v1/platform-requests/"+created.ID.String()+"/approve", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("second approval: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformRequestValidationAndRejection(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "open"})

	for _, body := range []map[string]any{
		{"code": "Bad Code", "name": "X", "redirect_uris": []string{"https://x.example.org/cb"}},
		{"code": "ok", "name": "", "redirect_uris": []string{"https://x.example.org/cb"}},
		{"code": "ok", "name": "X"},
		{"code": "ok", "name": "X", "redirect_uris": []string{"not a url"}},
	} {
		if rec := env.do(http.MethodPost, "/api/v1/me/platform-requests", "bob", body); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid request %v: %d %s", body, rec.Code, rec.Body.String())
		}
	}

	rec := env.do(http.MethodPost, "/api/v1/me/platform-requests", "bob", map[string]any{
		"code": "later", "name": "Later", "redirect_uris": []string{"https://later.example.org/cb"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct{ ID uuid.UUID }](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/platform-requests/"+created.ID.String()+"/reject", "", map[string]any{"note": "先走现有平台"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reject: %d %s", rec.Code, rec.Body.String())
	}
	rejected := decodeInto[struct {
		Status     string `json:"status"`
		ReviewNote string `json:"review_note"`
	}](t, rec)
	if rejected.Status != "rejected" || rejected.ReviewNote != "先走现有平台" {
		t.Fatalf("rejection result: %+v", rejected)
	}
	if rec := env.do(http.MethodPost, "/api/v1/platform-requests/"+created.ID.String()+"/approve", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("approving a rejected request: %d %s", rec.Code, rec.Body.String())
	}
	// Nothing was created for a rejected request.
	rec = env.do(http.MethodGet, "/api/v1/platforms", "", nil)
	if page := decodeInto[struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
	}](t, rec); func() bool {
		for _, p := range page.Items {
			if p.Code == "later" {
				return true
			}
		}
		return false
	}() {
		t.Fatalf("rejected request must not create a platform: %+v", page.Items)
	}
}

// "Let me administer <platform>" is decided by that platform's primary owner,
// not by a global administrator, and only the primary owner can appoint or hand
// over administrators.
func TestPlatformAdminRequestAndPrimaryOwner(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "open"})

	// alice asks for a platform; global admin approves, so alice owns it.
	rec := env.do(http.MethodPost, "/api/v1/me/platform-requests", "alice", map[string]any{
		"code": "own-1", "name": "Owned", "redirect_uris": []string{"https://own.example.org/cb"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct{ ID uuid.UUID }](t, rec)
	rec = env.do(http.MethodPost, "/api/v1/platform-requests/"+created.ID.String()+"/approve", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	platform := decodeInto[struct {
		Platform struct {
			ID             uuid.UUID  `json:"id"`
			PrimaryOwnerID *uuid.UUID `json:"primary_owner_id"`
		} `json:"platform"`
	}](t, rec)
	if platform.Platform.PrimaryOwnerID == nil {
		t.Fatal("the applicant should be the primary owner")
	}
	base := "/api/v1/platform-admin/" + platform.Platform.ID.String()

	// bob asks to administer it.
	rec = env.do(http.MethodPost, "/api/v1/me/platform-requests", "bob", map[string]any{
		"kind": "platform_admin", "platform_code": "own-1", "reason": "维护数据",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin request: %d %s", rec.Code, rec.Body.String())
	}
	adminReq := decodeInto[struct {
		ID   uuid.UUID `json:"id"`
		Kind string    `json:"kind"`
	}](t, rec)
	if adminReq.Kind != "platform_admin" {
		t.Fatalf("kind: %+v", adminReq)
	}
	// It is not in the global queue.
	rec = env.do(http.MethodGet, "/api/v1/platform-requests", "", nil)
	if page := decodeInto[struct {
		Items []struct {
			Kind string `json:"kind"`
		} `json:"items"`
	}](t, rec); len(page.Items) != 0 {
		t.Fatalf("admin requests must not reach the global queue: %+v", page.Items)
	}
	// bob is not an admin yet, and only the primary owner decides.
	if rec := env.do(http.MethodGet, base+"/requests", "bob", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("bob is not an admin yet: %d", rec.Code)
	}
	rec = env.do(http.MethodGet, "/api/v1/me/admin-requests", "alice", nil)
	if page := decodeInto[struct {
		Total int `json:"total"`
	}](t, rec); page.Total != 1 {
		t.Fatalf("primary owner inbox: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodPost, base+"/requests/"+adminReq.ID.String()+"/approve", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve admin request: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodGet, base+"/summary", "bob", nil); rec.Code != http.StatusOK {
		t.Fatalf("bob should administer the platform now: %d %s", rec.Code, rec.Body.String())
	}

	// bob is an ordinary administrator: he cannot appoint anyone or hand over.
	var bobID struct {
		ID uuid.UUID `json:"id"`
	}
	rec = env.do(http.MethodGet, "/api/v1/me/profile", "bob", nil)
	bobID.ID = decodeInto[struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}](t, rec).User.ID
	if rec := env.do(http.MethodPost, base+"/admins", "bob", map[string]any{"user_id": bobID.ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary admin must not appoint: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPut, base+"/primary-owner", "bob", map[string]any{"user_id": bobID.ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary admin must not take over: %d %s", rec.Code, rec.Body.String())
	}

	// The primary owner hands the role to bob; alice is demoted to admin.
	rec = env.do(http.MethodPut, base+"/primary-owner", "alice", map[string]any{"user_id": bobID.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("hand over: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPost, base+"/admins", "alice", map[string]any{"user_id": bobID.ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("previous primary owner must lose the power: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodGet, base+"/summary", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("previous primary owner stays an administrator: %d %s", rec.Code, rec.Body.String())
	}
}

// Choosing the one optional field (GitHub info) must not drop the always-shared
// basics: the stored request has to reflect exactly what the platform will get.
func TestPlatformRequestUnionsDefaultBundle(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "open"})
	rec := env.do(http.MethodPost, "/api/v1/me/platform-requests", "alice", map[string]any{
		"code":                 "ghonly",
		"name":                 "GitHub only",
		"redirect_uris":        []string{"https://gh.example.org/cb"},
		"requested_attributes": []string{"github_login"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/v1/me/platform-requests", "alice", nil)
	page := decodeInto[struct {
		Items []struct {
			RequestedAttributes []string `json:"requested_attributes"`
		} `json:"items"`
	}](t, rec)
	if len(page.Items) != 1 {
		t.Fatalf("want one request, got %+v", page)
	}
	have := map[string]bool{}
	for _, a := range page.Items[0].RequestedAttributes {
		have[a] = true
	}
	for _, want := range []string{"user_id", "username", "display_name", "email", "github_login"} {
		if !have[want] {
			t.Fatalf("stored attributes %v missing %q", page.Items[0].RequestedAttributes, want)
		}
	}
}
