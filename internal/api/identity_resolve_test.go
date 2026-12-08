package api

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestResolveIdentityAndCheckBySubject(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	issuer := "https://kc.example/realms/main"

	rec := env.do(http.MethodPost, "/api/v1/users/"+alice.String()+"/identities", "",
		map[string]any{"issuer": issuer, "subject": "sub-alice", "provider": "keycloak"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("bind identity: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodPost, "/api/v1/identity/resolve", "",
		map[string]any{"issuer": issuer, "subject": "sub-alice"})
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeInto[struct {
		UserID   uuid.UUID `json:"user_id"`
		Username string    `json:"username"`
		Status   string    `json:"status"`
	}](t, rec)
	if got.UserID != alice || got.Username != "alice" || got.Status != "active" {
		t.Fatalf("unexpected resolve result: %+v", got)
	}

	// Unknown identity is a 404, not a guess.
	if rec := env.do(http.MethodPost, "/api/v1/identity/resolve", "",
		map[string]any{"issuer": issuer, "subject": "nobody"}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown identity: want 404, got %d", rec.Code)
	}

	// A single check can carry issuer+subject instead of user_id.
	rec = env.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"issuer": issuer, "subject": "sub-alice", "platform": "teaching",
		"resource": map[string]any{"type": "", "id": ""}, "action": "user.manage",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("check by subject: %d %s", rec.Code, rec.Body.String())
	}
	decision := decodeInto[struct {
		Allowed bool      `json:"allowed"`
		UserID  uuid.UUID `json:"user_id"`
	}](t, rec)
	if !decision.Allowed || decision.UserID != alice {
		t.Fatalf("check by subject should resolve and allow: %+v", decision)
	}

	// Batch accepts the same shape and keeps order.
	rec = env.do(http.MethodPost, "/api/v1/authorization/check-batch", "", map[string]any{"checks": []any{
		map[string]any{"issuer": issuer, "subject": "sub-alice", "platform": "teaching",
			"resource": map[string]any{"type": "", "id": ""}, "action": "user.manage"},
		map[string]any{"issuer": issuer, "subject": "nobody", "platform": "teaching",
			"resource": map[string]any{"type": "", "id": ""}, "action": "user.manage"},
	}})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch by subject: %d %s", rec.Code, rec.Body.String())
	}
	batch := decodeInto[struct {
		Items []struct {
			Allowed bool `json:"allowed"`
		} `json:"items"`
	}](t, rec)
	if len(batch.Items) != 2 || !batch.Items[0].Allowed || batch.Items[1].Allowed {
		t.Fatalf("unexpected batch: %+v", batch)
	}

	// Neither user_id nor issuer+subject is a 422.
	if rec := env.do(http.MethodPost, "/api/v1/authorization/check", "", map[string]any{
		"platform": "teaching", "resource": map[string]any{"type": "", "id": ""}, "action": "user.manage",
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing identity: want 422, got %d", rec.Code)
	}
}
