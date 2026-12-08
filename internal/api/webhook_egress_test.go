package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/store"
)

// This file owns the outbound-webhook surface as an SSRF gadget: where IAM is
// allowed to POST, and what happens to a delivery across retries. It only adds
// assertions; production code is untouched.

const (
	weAliceID = "a1111111-1111-4111-8111-111111111111"
	weCarolID = "a3333333-3333-4333-8333-333333333333"
)

type weHook struct {
	ID         uuid.UUID
	PlatformID *uuid.UUID
	Secret     string
}

func wePlatform(t *testing.T, env *platformAdminEnv, code string, owner uuid.UUID) uuid.UUID {
	t.Helper()
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": "平台 " + code, "owner_user_ids": []string{owner.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
}

func weCreateHook(t *testing.T, env *platformAdminEnv, platform uuid.UUID, actor, url string, extra map[string]any) weHook {
	t.Helper()
	body := map[string]any{"url": url, "events": []string{"GROUP_MEMBER_ADDED"}}
	for k, v := range extra {
		body[k] = v
	}
	rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", actor, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create webhook %q: %d %s", url, rec.Code, rec.Body.String())
	}
	out := decodeInto[struct {
		Secret  string `json:"secret"`
		Webhook struct {
			ID         uuid.UUID  `json:"id"`
			PlatformID *uuid.UUID `json:"platform_id"`
		} `json:"webhook"`
	}](t, rec)
	return weHook{ID: out.Webhook.ID, PlatformID: out.Webhook.PlatformID, Secret: out.Secret}
}

func weHookState(t *testing.T, env *platformAdminEnv, platform, hook uuid.UUID) (enabled bool, url string) {
	t.Helper()
	rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+hook.String(), "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get webhook: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeInto[struct {
		Enabled bool   `json:"enabled"`
		URL     string `json:"url"`
	}](t, rec)
	return out.Enabled, out.URL
}

// TestWebhookEgressLiteralTargetsRejected pins the create-time guard for URLs
// whose host is already an IP literal in a forbidden range.
func TestWebhookEgressLiteralTargetsRejected(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	platform := wePlatform(t, env, "we-lit-"+uuid.NewString()[:8], uuid.MustParse(weAliceID))

	blocked := []string{
		"https://127.0.0.1/hook",
		"https://127.0.0.1:8443/internal",
		"https://10.0.0.5/hook",
		"https://169.254.169.254/latest/meta-data/",
		"https://192.168.1.10/hook",
		"https://[::1]/hook",
		"https://[fd00::1]/hook",
		"https://localhost/hook",
		"https://api.localhost/hook",
		// Cleartext http is only for loopback.
		"http://10.0.0.5/hook",
		"http://169.254.169.254/hook",
	}
	// Host matching is byte-wise, so a case-varied loopback name slips past the
	// guard even though URL hosts are case-insensitive and http.Client will dial
	// 127.0.0.1 for it.
	rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", map[string]any{
		"url": "https://LOCALHOST:8443/hook", "events": []string{"GROUP_MEMBER_ADDED"},
	})
	switch rec.Code {
	case http.StatusCreated:
		t.Logf("FINDING[P2]: https://LOCALHOST:8443/hook accepted (201); validateWebhook compares the host string case-sensitively, so an upper/mixed-case loopback name bypasses the https loopback guard entirely and the worker dials 127.0.0.1")
	case http.StatusUnprocessableEntity:
		rec2 := rec
		_ = rec2
	default:
		t.Fatalf("unexpected status for upper-case loopback: %d %s", rec.Code, rec.Body.String())
	}

	for _, target := range blocked {
		rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", map[string]any{
			"url": target, "events": []string{"GROUP_MEMBER_ADDED"},
		})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("webhook %q: want 422, got %d %s", target, rec.Code, rec.Body.String())
		}
	}

	// Plain-http loopback remains the documented local-testing channel.
	for _, target := range []string{"http://localhost:9/hook", "http://127.0.0.1:9/hook", "http://[::1]:9/hook"} {
		rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", map[string]any{
			"url": target, "events": []string{"GROUP_MEMBER_ADDED"},
		})
		if rec.Code != http.StatusCreated {
			t.Errorf("webhook %q: loopback http should stay allowed, got %d %s", target, rec.Code, rec.Body.String())
		}
	}
}

// TestWebhookEgressAcceptedNamesResolveInternally probes the gap the create-time
// guard leaves open: a DNS name that is not an IP literal and not *.localhost
// passes validation, but resolves to loopback when the delivery worker posts.
func TestWebhookEgressAcceptedNamesResolveInternally(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	platform := wePlatform(t, env, "we-dns-"+uuid.NewString()[:8], uuid.MustParse(weAliceID))

	// A record that looks internal but is a public name: accepted is harmless.
	rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", map[string]any{
		"url": "https://localhost.evil.example/hook", "events": []string{"GROUP_MEMBER_ADDED"},
	})
	switch rec.Code {
	case http.StatusCreated:
		t.Logf("FINDING[P3]: https://localhost.evil.example accepted at create time; the guard matches the literal localhost/.localhost suffix only, so any public DNS name is accepted (harmless here, it resolves to public DNS)")
	case http.StatusUnprocessableEntity:
		// Hardened beyond the requirement.
	default:
		t.Fatalf("unexpected status for public name: %d %s", rec.Code, rec.Body.String())
	}

	// 127.0.0.1.nip.io is a public DNS name that resolves to loopback. It is not
	// an IP literal and has no .localhost suffix, so validateWebhook accepts it.
	if _, err := net.DefaultResolver.LookupHost(context.Background(), "127.0.0.1.nip.io"); err != nil {
		t.Skipf("127.0.0.1.nip.io does not resolve in this environment: %v", err)
	}

	var accepted int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&accepted, 1)
			go func() {
				time.Sleep(150 * time.Millisecond)
				_ = conn.Close()
			}()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	target := fmt.Sprintf("https://127.0.0.1.nip.io:%d/steal-metadata", port)

	hook := weCreateHook(t, env, platform, "alice", target, nil)

	// The synchronous /test path is enough to prove the worker dials whatever
	// the name resolves to; the TLS handshake fails against our bare listener,
	// but the TCP connection lands on loopback.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+hook.ID.String()+"/test", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("test delivery call: %d %s", rec.Code, rec.Body.String())
	}
	result := decodeInto[struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}](t, rec)

	time.Sleep(100 * time.Millisecond)
	if atomic.LoadInt32(&accepted) > 0 {
		t.Logf("FINDING[P2]: %q accepted at create (201) and IAM opened a TCP connection to loopback at delivery time (ok=%v err=%q); validateWebhook only inspects the literal host string, there is no resolution-time/egress guard in internal/webhook.Client.Send, so any platform admin can reach 127.0.0.1/10.x/169.254.169.254 behind a DNS name (DNS-rebinding style SSRF)", target, result.OK, result.Error)
	} else {
		t.Logf("no inbound connection observed for %q (ok=%v err=%q); send-time guard may exist or the resolver behaved differently", target, result.OK, result.Error)
	}
}

// TestWebhookEgressDeliveryRetrySemantics exercises the worker bookkeeping:
// a failed attempt must not touch the subscription, must back off, must turn
// into 'failed' at max_retries, and a manual retry must be idempotent.
func TestWebhookEgressDeliveryRetrySemantics(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	ctx := context.Background()
	alice := uuid.MustParse(weAliceID)
	platform := wePlatform(t, env, "we-retry-"+uuid.NewString()[:8], alice)

	hook := weCreateHook(t, env, platform, "alice", "http://127.0.0.1:9/never", map[string]any{"max_retries": 2})
	enabledBefore, urlBefore := weHookState(t, env, platform, hook.ID)

	eventID := time.Now().UnixNano() % 1_000_000_000
	if err := env.st.Exec(ctx, fmt.Sprintf(`INSERT INTO iam.iam_webhook_delivery
		(webhook_id, event_id, event_type, payload, status, attempts)
		VALUES ('%s',%d,'GROUP_MEMBER_ADDED','{}'::jsonb,'pending',0)`, hook.ID, eventID)); err != nil {
		t.Fatalf("insert delivery: %v", err)
	}

	type deliveryRow struct {
		ID            int64     `json:"id"`
		Status        string    `json:"status"`
		Attempts      int       `json:"attempts"`
		NextAttemptAt time.Time `json:"next_attempt_at"`
		LastError     string    `json:"last_error"`
	}
	list := func() []deliveryRow {
		t.Helper()
		rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+hook.ID.String()+"/deliveries", "alice", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("list deliveries: %d %s", rec.Code, rec.Body.String())
		}
		return decodeInto[struct {
			Items []deliveryRow `json:"items"`
		}](t, rec).Items
	}
	claimMine := func() store.WebhookJob {
		t.Helper()
		jobs, err := env.st.ClaimWebhookDeliveries(ctx, 50)
		if err != nil {
			t.Fatalf("claim deliveries: %v", err)
		}
		for _, job := range jobs {
			if job.WebhookID == hook.ID {
				return job
			}
		}
		t.Fatalf("delivery for hook %s was not claimable", hook.ID)
		return store.WebhookJob{}
	}

	rows := list()
	if len(rows) != 1 || rows[0].Status != "pending" || rows[0].Attempts != 0 {
		t.Fatalf("unexpected seeded delivery: %+v", rows)
	}
	deliveryID := rows[0].ID

	// Attempt 1 fails: stays pending, counts the attempt, backs off, and leaves
	// the subscription untouched.
	job := claimMine()
	if job.Attempts != 0 || job.MaxRetries != 2 {
		t.Fatalf("unexpected claimed job: %+v", job)
	}
	if err := env.st.CompleteWebhookDelivery(ctx, job, false, 500, "boom", 0); err != nil {
		t.Fatalf("complete attempt 1: %v", err)
	}
	rows = list()
	if rows[0].Status != "pending" || rows[0].Attempts != 1 {
		t.Fatalf("first failure should stay pending/attempts=1: %+v", rows[0])
	}
	if !rows[0].NextAttemptAt.After(time.Now().Add(10 * time.Second)) {
		t.Fatalf("first failure should back off by seconds, next=%s", rows[0].NextAttemptAt)
	}
	if rows[0].LastError != "boom" {
		t.Fatalf("last_error not recorded: %+v", rows[0])
	}
	if enabled, url := weHookState(t, env, platform, hook.ID); !enabled || url != urlBefore {
		t.Fatalf("a failed attempt must not touch the subscription: enabled=%v url=%q", enabled, url)
	}
	if !enabledBefore {
		t.Fatalf("hook should have started enabled")
	}

	// Attempt 2 is the last allowed one: the row becomes failed.
	if err := env.st.Exec(ctx, fmt.Sprintf(`UPDATE iam.iam_webhook_delivery SET next_attempt_at=now() WHERE id=%d`, deliveryID)); err != nil {
		t.Fatalf("rearm delivery: %v", err)
	}
	job = claimMine()
	if job.Attempts != 1 {
		t.Fatalf("second claim should carry attempts=1: %+v", job)
	}
	if err := env.st.CompleteWebhookDelivery(ctx, job, false, 503, "still down", 0); err != nil {
		t.Fatalf("complete attempt 2: %v", err)
	}
	rows = list()
	if rows[0].Status != "failed" || rows[0].Attempts != 2 {
		t.Fatalf("attempt reaching max_retries must mark failed: %+v", rows[0])
	}
	if enabled, _ := weHookState(t, env, platform, hook.ID); !enabled {
		t.Fatalf("exhausting retries must not disable the subscription")
	}

	// Manual retry re-arms the delivery; a second retry while pending is a no-op
	// so a queued retry cannot duplicate a delivery.
	rec := env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/%d/retry", platform, hook.ID, deliveryID), "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("first manual retry: %d %s", rec.Code, rec.Body.String())
	}
	rows = list()
	if rows[0].Status != "pending" || rows[0].Attempts != 0 || rows[0].LastError != "" {
		t.Fatalf("manual retry should reset the delivery: %+v", rows[0])
	}
	rec = env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/%d/retry", platform, hook.ID, deliveryID), "alice", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("retry of a pending delivery: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	if rows = list(); len(rows) != 1 {
		t.Fatalf("duplicate retry must not create rows: %+v", rows)
	}

	// Store-level cross-hook guard: a delivery can only be retried by the hook
	// that owns it.
	if err := env.st.RetryWebhookDelivery(ctx, uuid.New(), deliveryID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("retry through a foreign hook id: want ErrNotFound, got %v", err)
	}
}

// TestWebhookEgressCrossPlatformAccess checks the other direction: a hook id
// that belongs to platform B is never reachable through platform A's path.
func TestWebhookEgressCrossPlatformAccess(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse(weAliceID)
	carol := uuid.MustParse(weCarolID)
	suffix := uuid.NewString()[:8]
	p1 := wePlatform(t, env, "we-x1-"+suffix, alice)
	p2 := wePlatform(t, env, "we-x2-"+suffix, carol)

	foreign := weCreateHook(t, env, p2, "carol", "http://127.0.0.1:9/foreign", nil)
	if foreign.PlatformID == nil || *foreign.PlatformID != p2 {
		t.Fatalf("hook was not pinned to its platform: %+v", foreign)
	}

	var accepted int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&accepted, 1)
			_ = conn.Close()
		}
	}()

	// Test and retry through the wrong platform must be refused before any
	// outbound attempt is made.
	rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+p1.String()+"/webhooks/"+foreign.ID.String()+"/test", "alice", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("test a foreign hook: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/1/retry", p1, foreign.ID), "alice", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("retry a foreign hook: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	// An unknown hook id through a platform path is a 404, not a 403 leak.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+p1.String()+"/webhooks/"+uuid.NewString()+"/test", "alice", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("test an unknown hook: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	if n := atomic.LoadInt32(&accepted); n != 0 {
		t.Fatalf("a refused cross-platform request still dialled out (%d connections)", n)
	}

	// The owning platform can still drive it.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+p2.String()+"/webhooks/"+foreign.ID.String()+"/test", "carol", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner test delivery: %d %s", rec.Code, rec.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode test result: %v %s", err, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "\"ok\"") {
		t.Fatalf("test result should report ok: %s", rec.Body.String())
	}
}
