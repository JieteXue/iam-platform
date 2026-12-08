package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestGroupInclusionsAndFilters(t *testing.T) {
	env := newEnvWithOptions(t, Options{Registration: devPolicy()})
	pid := uuid.MustParse("22222222-2222-4222-8222-000000000001")
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	rec := env.do(http.MethodPost, "/api/v1/groups", "", map[string]any{
		"code": "global-template", "name": "Global template", "group_type": "GLOBAL",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create global: %d %s", rec.Code, rec.Body.String())
	}
	global := decodeInto[struct {
		ID string `json:"id"`
	}](t, rec)
	// A GLOBAL group is private until the IAM administrator publishes it; only
	// then is it offered to platform administrators as an inclusion source.
	if rec := env.do(http.MethodPatch, "/api/v1/groups/"+global.ID, "", map[string]any{"is_public": true}); rec.Code != http.StatusOK {
		t.Fatalf("publish global: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+pid.String()+"/groups", "", map[string]any{
		"code": "class-group", "name": "Class group", "is_public": false,
		"inclusions": []map[string]any{{"source_group_id": global.ID, "mode": "LIVE"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform group: %d %s", rec.Code, rec.Body.String())
	}
	group := decodeInto[struct {
		ID string `json:"id"`
	}](t, rec)

	if rec := env.do(http.MethodPost, "/api/v1/groups/"+global.ID+"/members", "", map[string]any{"user_id": alice.String()}); rec.Code != http.StatusOK {
		t.Fatalf("add source member: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+pid.String()+"/groups/"+group.ID+"/members", "", nil)
	body := decodeInto[struct {
		Items []struct {
			UserID  string `json:"user_id"`
			Direct  bool   `json:"direct"`
			Sources []struct {
				Name string `json:"name"`
				Mode string `json:"mode"`
			} `json:"sources"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || len(body.Items) != 1 || body.Items[0].UserID != alice.String() || body.Items[0].Direct || len(body.Items[0].Sources) != 1 {
		t.Fatalf("inherited members: %d %+v", rec.Code, body)
	}

	// Inherited members cannot be removed directly.
	if rec := env.do(http.MethodDelete, "/api/v1/platform-admin/"+pid.String()+"/groups/"+group.ID+"/members/"+alice.String(), "", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("inherited remove should be 422, got %d %s", rec.Code, rec.Body.String())
	}

	// A public group is a source; a private one is not.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+pid.String()+"/groups", "", map[string]any{
		"code": "public-group", "name": "Public group", "is_public": true,
	})
	public := decodeInto[struct {
		ID string `json:"id"`
	}](t, rec)
	_ = public
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+pid.String()+"/group-sources?limit=200", "", nil)
	sources := decodeInto[struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
	}](t, rec)
	seen := map[string]bool{}
	for _, s := range sources.Items {
		seen[s.Code] = true
	}
	if !seen["global-template"] || !seen["public-group"] || seen["class-group"] {
		t.Fatalf("unexpected sources: %+v", sources.Items)
	}

	// Filter preview only returns active users and honours the ID prefix.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+pid.String()+"/groups/member-filter/preview", "", map[string]any{
		"employee_id_prefix": "2025",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("filter preview: %d %s", rec.Code, rec.Body.String())
	}

	// A non-global caller cannot use the global group administration surface.
	if rec := env.do(http.MethodGet, "/api/v1/groups?group_type=GLOBAL", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin global list should be 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+pid.String()+"/group-sources", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner source list should be 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Freeze / resume the inclusion.
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+pid.String()+"/groups/"+group.ID+"/inclusions", "", nil)
	incs := decodeInto[struct {
		Items []struct {
			ID   string `json:"id"`
			Mode string `json:"mode"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || len(incs.Items) != 1 || incs.Items[0].Mode != "LIVE" {
		t.Fatalf("inclusions: %d %+v", rec.Code, incs)
	}
	incID := incs.Items[0].ID
	if rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+pid.String()+"/groups/"+group.ID+"/inclusions/"+incID+"/freeze", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("freeze: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+pid.String()+"/groups/"+group.ID+"/inclusions", "", nil)
	incs = decodeInto[struct {
		Items []struct {
			ID   string `json:"id"`
			Mode string `json:"mode"`
		} `json:"items"`
	}](t, rec)
	if len(incs.Items) != 1 || incs.Items[0].Mode != "FROZEN" {
		t.Fatalf("freeze mode: %+v", incs.Items)
	}
	if rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+pid.String()+"/groups/"+group.ID+"/inclusions/"+incID+"/resume", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body.String())
	}
}

var _ = json.Marshal
