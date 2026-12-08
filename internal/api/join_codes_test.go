package api

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestJoinCodeActivatesOnFirstLogin(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "join-platform", "name": "加入平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	base := "/api/v1/platform-admin/" + platform.ID.String()

	_, perm := apiCall(t, env, http.MethodPost, base+"/permissions", "alice",
		map[string]any{"code": "join.read", "name": "读"})
	_, role := apiCall(t, env, http.MethodPost, base+"/roles", "alice",
		map[string]any{"code": "joiner", "name": "加入者"})
	apiCall(t, env, http.MethodPut, "/api/v1/platform-admin/"+platform.ID.String()+"/roles/"+role["id"].(string)+"/permissions", "alice",
		map[string]any{"permission_ids": []string{perm["id"].(string)}})
	_, group := apiCall(t, env, http.MethodPost, base+"/groups", "alice",
		map[string]any{"code": "join-group", "name": "加入组"})

	rec = env.do(http.MethodPost, base+"/join-codes", "alice", map[string]any{
		"name": "公开招新", "default_role_ids": []string{role["id"].(string)},
		"group_ids": []string{group["id"].(string)}, "max_uses": 5, "require_approval": false,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create join code: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		JoinCode struct {
			ID   uuid.UUID `json:"id"`
			Code string    `json:"code"`
		} `json:"join_code"`
	}](t, rec)

	// Public lookup + registration (email-bound).
	rec = env.do(http.MethodGet, "/api/v1/public/join-codes/"+created.JoinCode.Code, "", nil)
	info := decodeInto[struct {
		Valid           bool   `json:"valid"`
		RegistrationURL string `json:"registration_url"`
		Platform        struct {
			Code string `json:"code"`
		} `json:"platform"`
	}](t, rec)
	if rec.Code != http.StatusOK || !info.Valid || info.Platform.Code != "join-platform" {
		t.Fatalf("public info: %d %+v", rec.Code, info)
	}

	rec = env.do(http.MethodPost, "/api/v1/public/join-codes/"+created.JoinCode.Code+"/registrations", "",
		map[string]any{"email": "newbie@dev.local", "display_name": "Newbie"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	reg := decodeInto[struct {
		Next string `json:"next"`
	}](t, rec)
	if reg.Next != "login" {
		t.Fatalf("unexpected next: %+v", reg)
	}

	// First login with the same verified email activates the account.
	rec = env.do(http.MethodGet, "/api/v1/me/memberships", "newbie", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("first login: %d %s", rec.Code, rec.Body.String())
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
		if p.Code == "join-platform" {
			for _, r := range p.Roles {
				if r.RoleCode == "joiner" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("join code did not grant the role: %+v", memberships)
	}

	// used_count incremented; the code is now visible to the platform admin.
	rec = env.do(http.MethodGet, base+"/join-codes", "alice", nil)
	codes := decodeInto[struct {
		Items []struct {
			UsedCount int `json:"used_count"`
		} `json:"items"`
	}](t, rec)
	if len(codes.Items) != 1 || codes.Items[0].UsedCount != 1 {
		t.Fatalf("unexpected code usage: %+v", codes)
	}

	// Disabling blocks further registrations.
	if rec := env.do(http.MethodPost, base+"/join-codes/"+created.JoinCode.ID.String()+"/disable", "alice", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodGet, "/api/v1/public/join-codes/"+created.JoinCode.Code, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("disabled code should 404, got %d", rec.Code)
	}
}

func TestJoinCodeApprovalFlow(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "approval-platform", "name": "审批平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	base := "/api/v1/platform-admin/" + platform.ID.String()
	_, role := apiCall(t, env, http.MethodPost, base+"/roles", "alice", map[string]any{"code": "waiter", "name": "等待者"})

	rec = env.do(http.MethodPost, base+"/join-codes", "alice", map[string]any{
		"name": "需审批", "default_role_ids": []string{role["id"].(string)}, "require_approval": true,
	})
	code := decodeInto[struct {
		JoinCode struct {
			Code string `json:"code"`
		} `json:"join_code"`
	}](t, rec).JoinCode.Code

	env.do(http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "",
		map[string]any{"email": "waiter@dev.local"})

	// First login keeps the account pending.
	rec = env.do(http.MethodGet, "/api/v1/me/platforms", "waiter", nil)
	first := decodeInto[struct {
		Pending bool `json:"pending"`
		User    struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		} `json:"user"`
	}](t, rec)
	if !first.Pending || first.User.Status != "pending" {
		t.Fatalf("expected pending account: %+v", first)
	}

	// Platform admin sees the pending registration with the linked user.
	rec = env.do(http.MethodGet, base+"/join-registrations?status=pending", "alice", nil)
	regs := decodeInto[struct {
		Items []struct {
			ID     uuid.UUID  `json:"id"`
			UserID *uuid.UUID `json:"user_id"`
		} `json:"items"`
	}](t, rec)
	if len(regs.Items) != 1 || regs.Items[0].UserID == nil || *regs.Items[0].UserID != first.User.ID {
		t.Fatalf("unexpected registrations: %+v", regs)
	}

	// Approve → roles granted, account active.
	if rec := env.do(http.MethodPost, base+"/join-registrations/"+regs.Items[0].ID.String()+"/approve", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/v1/me/memberships", "waiter", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("after approval: %d %s", rec.Code, rec.Body.String())
	}
}
