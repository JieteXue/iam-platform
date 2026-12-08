package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func TestNormalizeCapabilities(t *testing.T) {
	c, err := normalizeCapabilities(model.IntegrationCapabilities{
		Profile:   true,
		Resources: []model.IntegrationResource{{Type: "event", Verbs: []string{"list", "list", "get"}}},
	})
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if len(c.Resources) != 1 || len(c.Resources[0].Verbs) != 2 {
		t.Fatalf("dedupe failed: %+v", c)
	}
	if _, err := normalizeCapabilities(model.IntegrationCapabilities{Resources: []model.IntegrationResource{{Type: "event", Verbs: []string{"bogus"}}}}); err == nil {
		t.Fatal("bad verb should fail")
	}
	if _, err := normalizeCapabilities(model.IntegrationCapabilities{Resources: []model.IntegrationResource{{Type: "a/b", Verbs: []string{"get"}}}}); err == nil {
		t.Fatal("slash in type should fail")
	}
}

func TestUpstreamRequest(t *testing.T) {
	cases := []struct{ action, id, wantMethod, wantPath string }{
		{"profile.read", "", "GET", "/iam/v1/profile"},
		{"event.list", "", "GET", "/iam/v1/event"},
		{"event.get", "e1", "GET", "/iam/v1/event/e1"},
		{"event.create", "", "POST", "/iam/v1/event"},
		{"event.update", "e1", "PATCH", "/iam/v1/event/e1"},
		{"event.delete", "e1", "DELETE", "/iam/v1/event/e1"},
	}
	for _, c := range cases {
		m, u, _, err := upstreamRequest("https://p.example", c.action, c.id, nil, nil)
		if err != nil || m != c.wantMethod || u != "https://p.example"+c.wantPath {
			t.Fatalf("%s -> %s %s err=%v", c.action, m, u, err)
		}
	}
	if _, _, _, err := upstreamRequest("https://p.example", "event.get", "", nil, nil); err == nil {
		t.Fatal("get without id should fail")
	}
}

// Registering an integration makes it visible to the token picker and lets a
// token be minted with a per-platform grant; invoking without a PAT is refused.
func TestPlatformIntegrationAndTokenGrants(t *testing.T) {
	env := newPlatformAdminEnv(t)
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "agentcal", "name": "Agent Calendar", "owner_user_ids": []string{patHTTPAlice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	platform := decodeInto[model.Platform](t, rec)

	if _, err := env.st.UpsertPlatformIntegration(context.Background(), model.PlatformIntegration{
		PlatformID: platform.ID,
		BaseURL:    "https://calendar.example.org",
		Audience:   "agentcal-web",
		Status:     "active",
		Capabilities: model.IntegrationCapabilities{Resources: []model.IntegrationResource{
			{Type: "event", Verbs: []string{"list", "get", "create"}},
		}},
	}, "test"); err != nil {
		t.Fatalf("upsert integration: %v", err)
	}

	// the picker sees it with its action ids
	rec = env.do(http.MethodGet, "/api/v1/me/integrations", "alice", nil)
	integrations := decodeInto[struct {
		Items []struct {
			PlatformID string   `json:"platform_id"`
			Actions    []string `json:"actions"`
		} `json:"items"`
	}](t, rec)
	if len(integrations.Items) != 1 || len(integrations.Items[0].Actions) != 3 {
		t.Fatalf("picker: %d %s", rec.Code, rec.Body.String())
	}

	// mint a token granting only one action
	rec = env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", map[string]any{
		"name": "agent", "integration_grants": []map[string]any{
			{"platform_id": platform.ID.String(), "actions": []string{"event.list"}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		Token model.APIToken `json:"token"`
	}](t, rec)
	if len(created.Token.IntegrationGrants) != 1 || created.Token.IntegrationGrants[0].Actions[0] != "event.list" {
		t.Fatalf("grant not persisted: %+v", created.Token.IntegrationGrants)
	}

	// an unsupported action is refused
	rec = env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", map[string]any{
		"name": "bad", "integration_grants": []map[string]any{
			{"platform_id": platform.ID.String(), "actions": []string{"event.delete"}},
		},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unsupported action: %d %s", rec.Code, rec.Body.String())
	}

	// invoking without a personal token (browser/dev session) is refused
	rec = env.do(http.MethodPost, "/api/v1/integrations/agentcal/invoke", "alice", map[string]any{"action": "event.list"})
	if rec.Code != http.StatusForbidden || authzErr(t, rec).Error.Code != "pat_required" {
		t.Fatalf("invoke without PAT: %d %s", rec.Code, rec.Body.String())
	}
	_ = uuid.Nil
}
