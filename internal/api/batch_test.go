package api

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestBatchCheckKeepsOrder(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	carol := uuid.MustParse("a3333333-3333-4333-8333-333333333333")

	checks := []map[string]any{
		{"user_id": alice, "platform": "teaching", "resource": map[string]any{"type": "", "id": ""}, "action": "user.manage"},
		{"user_id": carol, "platform": "teaching", "resource": map[string]any{"type": "", "id": ""}, "action": "user.manage"},
		{"user_id": carol, "platform": "teaching", "resource": map[string]any{"type": "", "id": ""}, "action": "course.create"},
		{"user_id": alice, "platform": "project", "resource": map[string]any{"type": "", "id": ""}, "action": "member.manage"},
	}
	rec := env.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{"checks": checks})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeInto[struct {
		Items []struct {
			UserID  uuid.UUID `json:"user_id"`
			Action  string    `json:"action"`
			Allowed bool      `json:"allowed"`
		} `json:"items"`
	}](t, rec)
	if len(got.Items) != len(checks) {
		t.Fatalf("expected %d results, got %+v", len(checks), got)
	}
	want := []bool{true, false, true, false}
	for i, item := range got.Items {
		if item.Allowed != want[i] {
			t.Fatalf("result %d: want allowed=%v, got %+v", i, want[i], item)
		}
	}
	// Order must match the request.
	if got.Items[0].UserID != alice || got.Items[2].Action != "course.create" {
		t.Fatalf("results are out of order: %+v", got.Items)
	}

	// A malformed row fails the whole batch before any check runs.
	bad := append([]map[string]any{}, checks...)
	bad = append(bad, map[string]any{"platform": "teaching", "action": "user.manage"})
	if rec := env.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{"checks": bad}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad row: want 422, got %d %s", rec.Code, rec.Body.String())
	}
}
