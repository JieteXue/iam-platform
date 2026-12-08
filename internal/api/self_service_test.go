package api

import (
	"net/http"
	"testing"
)

func TestSelfServiceViews(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())

	rec := env.do(http.MethodGet, "/api/v1/me/groups?limit=10", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("my groups: %d %s", rec.Code, rec.Body.String())
	}
	groups := decodeInto[struct {
		Total int `json:"total"`
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
	}](t, rec)
	if groups.Total == 0 || len(groups.Items) == 0 {
		t.Fatalf("alice should belong to seeded groups: %+v", groups)
	}

	rec = env.do(http.MethodGet, "/api/v1/me/memberships", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("memberships: %d %s", rec.Code, rec.Body.String())
	}
	memberships := decodeInto[struct {
		Platforms []struct {
			Code  string `json:"code"`
			Roles []struct {
				RoleCode string `json:"role_code"`
			} `json:"roles"`
		} `json:"platforms"`
	}](t, rec)
	found := false
	for _, p := range memberships.Platforms {
		if p.Code == "teaching" && len(p.Roles) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("alice should have a teaching role: %+v", memberships)
	}

	rec = env.do(http.MethodGet, "/api/v1/me/permissions?platform=teaching", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("my permissions: %d %s", rec.Code, rec.Body.String())
	}
	perms := decodeInto[struct {
		Items []struct {
			PermissionCode string `json:"permission_code"`
		} `json:"items"`
	}](t, rec)
	if len(perms.Items) == 0 {
		t.Fatalf("alice should have permissions on teaching: %+v", perms)
	}

	rec = env.do(http.MethodGet, "/api/v1/me/authorization-sources?platform=teaching&permission=user.manage", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("my sources: %d %s", rec.Code, rec.Body.String())
	}
	decision := decodeInto[struct {
		Allowed bool `json:"allowed"`
		Sources []struct {
			Type string `json:"type"`
		} `json:"sources"`
	}](t, rec)
	if !decision.Allowed || len(decision.Sources) == 0 {
		t.Fatalf("expected an explainable allow: %+v", decision)
	}

	// platform is required
	if rec := env.do(http.MethodGet, "/api/v1/me/permissions", "alice", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing platform: want 422, got %d", rec.Code)
	}
}
