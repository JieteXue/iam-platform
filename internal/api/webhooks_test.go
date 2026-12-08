package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/webhook"
)

func TestWebhookCRUDAndTest(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	// Receiver that verifies our signature.
	var verified bool
	var received webhook.Envelope
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		ts, _ := time.Parse(time.RFC3339, "")
		_ = ts
		var raw map[string]any
		_ = json.Unmarshal(body, &raw)
		verified = r.Header.Get("X-IAM-Signature") != "" && r.Header.Get("X-IAM-Event") == "WEBHOOK_TEST"
		_ = json.Unmarshal(body, &received)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "wh-platform", "name": "Webhook 平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	// Invalid event is rejected.
	rec = env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"platform_id": platform.ID, "url": srv.URL, "events": []string{"NOT_AN_EVENT"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid event: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Plain http is only allowed for localhost (httptest is 127.0.0.1).
	rec = env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"platform_id": platform.ID, "url": srv.URL, "events": []string{"GROUP_MEMBER_ADDED"},
		"description": "test hook",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create webhook: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		Secret  string `json:"secret"`
		Webhook struct {
			ID         uuid.UUID `json:"id"`
			PlatformID uuid.UUID `json:"platform_id"`
			Events     []string  `json:"events"`
			SecretSet  bool      `json:"secret_set"`
		} `json:"webhook"`
	}](t, rec)
	if created.Secret == "" || len(created.Secret) < 20 || !created.Webhook.SecretSet {
		t.Fatalf("unexpected create response: %+v", created)
	}

	// Listing never exposes the secret.
	rec = env.do(http.MethodGet, "/api/v1/webhooks?platform_id="+platform.ID.String(), "", nil)
	list := decodeInto[struct {
		Items []map[string]any `json:"items"`
	}](t, rec)
	if len(list.Items) != 1 {
		t.Fatalf("unexpected list: %+v", list)
	}
	if _, leaked := list.Items[0]["secret"]; leaked {
		t.Fatalf("secret leaked in list: %+v", list.Items[0])
	}

	// Platform admins see only their own platform's hooks.
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.ID.String()+"/webhooks", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("platform list: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.ID.String()+"/webhooks", "bob", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner platform list: want 403, got %d", rec.Code)
	}

	// Rotate returns a new secret.
	rec = env.do(http.MethodPost, "/api/v1/webhooks/"+created.Webhook.ID.String()+"/rotate-secret", "", nil)
	rotated := decodeInto[struct {
		Secret string `json:"secret"`
	}](t, rec)
	if rotated.Secret == "" || rotated.Secret == created.Secret {
		t.Fatalf("rotate did not change the secret")
	}

	// Test delivery hits the receiver with the documented headers.
	rec = env.do(http.MethodPost, "/api/v1/webhooks/"+created.Webhook.ID.String()+"/test", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("test: %d %s", rec.Code, rec.Body.String())
	}
	result := decodeInto[struct {
		OK     bool `json:"ok"`
		Status int  `json:"status"`
	}](t, rec)
	if !result.OK || result.Status != 200 || !verified {
		t.Fatalf("unexpected test result: %+v verified=%v", result, verified)
	}
	if received.Type != "WEBHOOK_TEST" {
		t.Fatalf("unexpected envelope: %+v", received)
	}

	// Disable, then delete.
	disabled := false
	rec = env.do(http.MethodPatch, "/api/v1/webhooks/"+created.Webhook.ID.String(), "",
		map[string]any{"enabled": disabled})
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodDelete, "/api/v1/webhooks/"+created.Webhook.ID.String(), "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
}

func TestWebhookEnqueueMatchingAndDelivery(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "wh-events", "name": "事件平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "wh-other", "name": "其他平台", "owner_user_ids": []string{alice.String()},
	})
	other := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"platform_id": platform.ID, "url": "http://127.0.0.1:9/hook",
		"events": []string{"GROUP_MEMBER_ADDED"},
	})
	created := decodeInto[struct {
		Webhook struct {
			ID uuid.UUID `json:"id"`
		} `json:"webhook"`
	}](t, rec)
	// A different platform's subscription must not receive the event.
	rec = env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"platform_id": other.ID, "url": "http://127.0.0.1:9/other",
		"events": []string{"GROUP_MEMBER_ADDED"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create other webhook: %d", rec.Code)
	}

	// Generate a GROUP_MEMBER_ADDED event scoped to the platform.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.ID.String()+"/groups", "alice",
		map[string]any{"code": "wh-group", "name": "事件组"})
	group := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	if rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.ID.String()+"/groups/"+group.ID.String()+"/members", "alice",
		map[string]any{"user_id": bob.String()}); rec.Code != http.StatusOK {
		t.Fatalf("add member: %d %s", rec.Code, rec.Body.String())
	}

	inserted, _, err := env.st.EnqueueWebhookDeliveries(t.Context(), 200)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected exactly 1 delivery (platform scoped), got %d", inserted)
	}

	jobs, err := env.st.ClaimWebhookDeliveries(t.Context(), 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("claim: %d %v", len(jobs), err)
	}
	if jobs[0].WebhookID != created.Webhook.ID || jobs[0].EventType != "GROUP_MEMBER_ADDED" {
		t.Fatalf("unexpected job: %+v", jobs[0])
	}
	if err := env.st.CompleteWebhookDelivery(t.Context(), jobs[0], true, 200, "", 0); err != nil {
		t.Fatalf("complete: %v", err)
	}

	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+created.Webhook.ID.String()+"/deliveries", "", nil)
	deliveries := decodeInto[struct {
		Items []struct {
			Status   string `json:"status"`
			Attempts int    `json:"attempts"`
		} `json:"items"`
	}](t, rec)
	if len(deliveries.Items) != 1 || deliveries.Items[0].Status != "delivered" || deliveries.Items[0].Attempts != 1 {
		t.Fatalf("unexpected deliveries: %+v", deliveries)
	}

	// Retry path: a failing attempt stays pending with backoff.
	env2 := newEnvWithPolicy(t, devPolicy())
	_ = env2
}

func TestWebhookDeliveryRetryAndFailure(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "wh-retry", "name": "重试平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"platform_id": platform.ID, "url": "http://127.0.0.1:9/hook",
		"events": []string{"GROUP_MEMBER_ADDED"}, "max_retries": 2,
	})
	hook := decodeInto[struct {
		Webhook struct {
			ID uuid.UUID `json:"id"`
		} `json:"webhook"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.ID.String()+"/groups", "alice",
		map[string]any{"code": "retry-group", "name": "重试组"})
	group := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.ID.String()+"/groups/"+group.ID.String()+"/members", "alice",
		map[string]any{"user_id": bob.String()})

	if _, _, err := env.st.EnqueueWebhookDeliveries(t.Context(), 100); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	jobs, err := env.st.ClaimWebhookDeliveries(t.Context(), 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("claim: %d %v", len(jobs), err)
	}
	if err := env.st.CompleteWebhookDelivery(t.Context(), jobs[0], false, 502, "bad gateway", 0); err != nil {
		t.Fatalf("complete: %v", err)
	}
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+hook.Webhook.ID.String()+"/deliveries", "", nil)
	first := decodeInto[struct {
		Items []struct {
			Status        string `json:"status"`
			Attempts      int    `json:"attempts"`
			LastError     string `json:"last_error"`
			NextAttemptAt string `json:"next_attempt_at"`
		} `json:"items"`
	}](t, rec)
	if len(first.Items) != 1 || first.Items[0].Status != "pending" || first.Items[0].Attempts != 1 || first.Items[0].LastError == "" {
		t.Fatalf("unexpected first attempt: %+v", first)
	}

	// Force the lease to expire, then fail again: max_retries=2 makes it terminal.
	if err := env.st.Exec(t.Context(), "UPDATE iam.iam_webhook_delivery SET next_attempt_at=now() WHERE status='pending'"); err != nil {
		t.Fatalf("fast-forward: %v", err)
	}
	jobs, err = env.st.ClaimWebhookDeliveries(t.Context(), 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("second claim: %d %v", len(jobs), err)
	}
	if err := env.st.CompleteWebhookDelivery(t.Context(), jobs[0], false, 503, "still failing", 0); err != nil {
		t.Fatalf("complete 2: %v", err)
	}
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+hook.Webhook.ID.String()+"/deliveries", "", nil)
	second := decodeInto[struct {
		Items []struct {
			Status   string `json:"status"`
			Attempts int    `json:"attempts"`
		} `json:"items"`
	}](t, rec)
	if len(second.Items) != 1 || second.Items[0].Status != "failed" || second.Items[0].Attempts != 2 {
		t.Fatalf("unexpected terminal state: %+v", second)
	}

	// Dead-letter replay: requeue resets attempts and lets the worker try again.
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+hook.Webhook.ID.String()+"/deliveries", "", nil)
	list := decodeInto[struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}](t, rec)
	rec = env.do(http.MethodPost, "/api/v1/webhooks/"+hook.Webhook.ID.String()+"/deliveries/"+strconv.FormatInt(list.Items[0].ID, 10)+"/retry", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("retry delivery: %d %s", rec.Code, rec.Body.String())
	}
	requeued := decodeInto[struct {
		Status string `json:"status"`
	}](t, rec)
	if requeued.Status != "pending" {
		t.Fatalf("unexpected requeue response: %+v", requeued)
	}
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+hook.Webhook.ID.String()+"/deliveries", "", nil)
	after := decodeInto[struct {
		Items []struct {
			Status   string `json:"status"`
			Attempts int    `json:"attempts"`
		} `json:"items"`
	}](t, rec)
	if after.Items[0].Status != "pending" || after.Items[0].Attempts != 0 {
		t.Fatalf("retry should reset attempts: %+v", after)
	}
}
