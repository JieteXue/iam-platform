package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/webhook"
)

// This file owns the ownership/secret boundaries of the two "outbound"
// administration surfaces: SMTP notification providers and webhooks.
// It deliberately only adds assertions; production code is untouched.

const (
	nwAliceID = "a1111111-1111-4111-8111-111111111111"
	nwBobID   = "a2222222-2222-4222-8222-222222222222"
	nwCarolID = "a3333333-3333-4333-8333-333333333333"
)

func nwPlatform(t *testing.T, env *platformAdminEnv, code string, owner uuid.UUID) uuid.UUID {
	t.Helper()
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": "平台 " + code, "owner_user_ids": []string{owner.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	var out struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID == uuid.Nil {
		t.Fatalf("decode platform %s: %v %s", code, err, rec.Body.String())
	}
	return out.ID
}

type nwHook struct {
	ID         uuid.UUID
	PlatformID *uuid.UUID
	Secret     string
	SecretSet  bool
}

func nwCreatePlatformHook(t *testing.T, env *platformAdminEnv, platformID uuid.UUID, actor, url string, extra map[string]any) nwHook {
	t.Helper()
	body := map[string]any{"url": url, "events": []string{"GROUP_MEMBER_ADDED"}}
	for k, v := range extra {
		body[k] = v
	}
	rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platformID.String()+"/webhooks", actor, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform webhook: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Secret  string `json:"secret"`
		Webhook struct {
			ID         uuid.UUID  `json:"id"`
			PlatformID *uuid.UUID `json:"platform_id"`
			SecretSet  bool       `json:"secret_set"`
		} `json:"webhook"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode webhook: %v %s", err, rec.Body.String())
	}
	return nwHook{ID: out.Webhook.ID, PlatformID: out.Webhook.PlatformID, Secret: out.Secret, SecretSet: out.Webhook.SecretSet}
}

// nwHasKey reports whether the decoded JSON contains the given key anywhere.
func nwHasKey(v any, key string) bool {
	switch typed := v.(type) {
	case map[string]any:
		for k, inner := range typed {
			if k == key || nwHasKey(inner, key) {
				return true
			}
		}
	case []any:
		for _, inner := range typed {
			if nwHasKey(inner, key) {
				return true
			}
		}
	}
	return false
}

func nwAssertRedacted(t *testing.T, label, body, secret string) {
	t.Helper()
	var decoded any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("%s: response is not JSON: %v %s", label, err, body)
	}
	if nwHasKey(decoded, "password") {
		t.Fatalf("%s: response carries a password field: %s", label, body)
	}
	if nwHasKey(decoded, "secret") {
		t.Fatalf("%s: response carries a secret field: %s", label, body)
	}
	if secret != "" && strings.Contains(body, secret) {
		t.Fatalf("%s: response echoes the credential: %s", label, body)
	}
}

func nwWantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, label string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: want %d, got %d %s", label, want, rec.Code, rec.Body.String())
	}
}

func TestNotifyWebhookScopeProviderSurfaceIsGlobalAdminOnly(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse(nwAliceID)
	platform := nwPlatform(t, env, "nw-prov-"+uuid.NewString()[:8], alice)

	// The global administrator (no dev-user header) is the only caller allowed.
	rec := env.do(http.MethodGet, "/api/v1/notify-providers", "", nil)
	nwWantStatus(t, rec, http.StatusOK, "global admin list providers")

	unknown := uuid.NewString()
	blocked := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/notify-providers", nil},
		{http.MethodPost, "/api/v1/notify-providers", map[string]any{
			"name": "nope", "config": map[string]any{"host": "127.0.0.1", "port": 2525, "from": "a@b.test", "tls": "none"},
		}},
		{http.MethodGet, "/api/v1/notify-providers/" + unknown, nil},
		{http.MethodPatch, "/api/v1/notify-providers/" + unknown, map[string]any{"name": "x"}},
		{http.MethodDelete, "/api/v1/notify-providers/" + unknown, nil},
		{http.MethodPost, "/api/v1/notify-providers/" + unknown + "/test", map[string]any{"to": "a@b.test"}},
	}
	for _, tc := range blocked {
		rec := env.do(tc.method, tc.path, "alice", tc.body)
		nwWantStatus(t, rec, http.StatusForbidden, "platform admin "+tc.method+" "+tc.path)
	}

	// A platform-scoped provider surface exists: the platform owner manages the
	// SMTP credentials used for her own platform's mail, while the global
	// surface above stays closed to her.
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/notify-providers", "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "platform-scoped notify-providers")
	if rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/notify-providers", "bob", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin on platform notify-providers: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestNotifyWebhookScopeProviderCredentialRedaction(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	suffix := uuid.NewString()[:8]
	password := "pw-" + suffix + "-S3cret"
	host, port := nwAuthRejectingSMTP(t)

	rec := env.do(http.MethodPost, "/api/v1/notify-providers", "", map[string]any{
		"name": "nw-smtp-" + suffix,
		"config": map[string]any{
			"host": host, "port": port, "from": "IAM <iam@example.test>", "tls": "none",
			"username": "svc-" + suffix, "password": password,
		},
	})
	nwWantStatus(t, rec, http.StatusCreated, "create provider")
	created := decodeInto[struct {
		ID          uuid.UUID `json:"id"`
		PasswordSet bool      `json:"password_set"`
	}](t, rec)
	nwAssertRedacted(t, "create provider", rec.Body.String(), password)
	if !created.PasswordSet {
		t.Fatalf("create provider: password_set should be true")
	}

	rec = env.do(http.MethodGet, "/api/v1/notify-providers/"+created.ID.String(), "", nil)
	nwWantStatus(t, rec, http.StatusOK, "get provider")
	nwAssertRedacted(t, "get provider", rec.Body.String(), password)

	rec = env.do(http.MethodGet, "/api/v1/notify-providers", "", nil)
	nwWantStatus(t, rec, http.StatusOK, "list providers")
	if !strings.Contains(rec.Body.String(), created.ID.String()) {
		t.Fatalf("list providers: created provider missing: %s", rec.Body.String())
	}
	nwAssertRedacted(t, "list providers", rec.Body.String(), password)

	// Omitting the password on PATCH keeps the stored credential; the response
	// still must not disclose it.
	rec = env.do(http.MethodPatch, "/api/v1/notify-providers/"+created.ID.String(), "", map[string]any{
		"config": map[string]any{
			"host": host, "port": port, "from": "IAM <iam@example.test>", "tls": "none",
			"username": "svc-" + suffix,
		},
	})
	nwWantStatus(t, rec, http.StatusOK, "patch provider")
	nwAssertRedacted(t, "patch provider", rec.Body.String(), password)
	if got := decodeInto[struct {
		PasswordSet bool `json:"password_set"`
	}](t, rec); !got.PasswordSet {
		t.Fatalf("patch provider: empty password must preserve the stored one")
	}

	// Audit trail must not carry the credential either.
	rec = env.do(http.MethodGet, "/api/v1/audit-logs?action=NOTIFY_PROVIDER_CREATED&limit=50", "", nil)
	nwWantStatus(t, rec, http.StatusOK, "audit log")
	if strings.Contains(rec.Body.String(), password) {
		t.Fatalf("audit log leaked the provider password: %s", rec.Body.String())
	}

	// A failing test send reports the SMTP error in-band; it must not echo the
	// stored credential.
	rec = env.do(http.MethodPost, "/api/v1/notify-providers/"+created.ID.String()+"/test", "", map[string]any{
		"to": "receiver@example.test",
	})
	nwWantStatus(t, rec, http.StatusOK, "provider test send")
	failed := decodeInto[struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}](t, rec)
	if failed.OK || failed.Error == "" {
		t.Fatalf("auth-rejecting SMTP should report ok=false: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), password) {
		t.Fatalf("provider test error leaked the password: %s", rec.Body.String())
	}

	if rec := env.do(http.MethodDelete, "/api/v1/notify-providers/"+created.ID.String(), "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete provider: %d %s", rec.Code, rec.Body.String())
	}
}

// nwAuthRejectingSMTP accepts a session, advertises AUTH, and always answers
// 535 so the test-send path surfaces a real authentication failure.
func nwAuthRejectingSMTP(t *testing.T) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = fmt.Fprint(c, "220 nw.test ESMTP\r\n")
				buf := make([]byte, 4096)
				for {
					n, err := c.Read(buf)
					if err != nil || n == 0 {
						return
					}
					line := strings.ToUpper(string(buf[:n]))
					switch {
					case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
						_, _ = fmt.Fprint(c, "250-nw.test\r\n250 AUTH PLAIN LOGIN\r\n")
					case strings.HasPrefix(line, "AUTH"):
						_, _ = fmt.Fprint(c, "535 5.7.8 authentication failed\r\n")
					case strings.HasPrefix(line, "QUIT"):
						_, _ = fmt.Fprint(c, "221 Bye\r\n")
						return
					default:
						_, _ = fmt.Fprint(c, "250 OK\r\n")
					}
				}
			}(conn)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return addr.IP.String(), addr.Port
}

func TestNotifyWebhookScopeWebhookPlatformOwnership(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse(nwAliceID)
	carol := uuid.MustParse(nwCarolID)
	suffix := uuid.NewString()[:8]

	p1 := nwPlatform(t, env, "nw-wh1-"+suffix, alice)
	p2 := nwPlatform(t, env, "nw-wh2-"+suffix, carol)

	// W2 belongs to p2, created through the global admin surface.
	rec := env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"platform_id": p2, "url": "http://127.0.0.1:9/nw-p2", "events": []string{"GROUP_MEMBER_ADDED"},
	})
	nwWantStatus(t, rec, http.StatusCreated, "create p2 webhook")
	w2 := decodeInto[struct {
		Webhook struct {
			ID uuid.UUID `json:"id"`
		} `json:"webhook"`
	}](t, rec)

	// A global webhook has no platform and must never be reachable through a
	// platform-scoped path.
	rec = env.do(http.MethodPost, "/api/v1/webhooks", "", map[string]any{
		"url": "http://127.0.0.1:9/nw-global", "events": []string{"GROUP_MEMBER_ADDED"},
	})
	nwWantStatus(t, rec, http.StatusCreated, "create global webhook")
	globalHook := decodeInto[struct {
		Webhook struct {
			ID         uuid.UUID  `json:"id"`
			PlatformID *uuid.UUID `json:"platform_id"`
		} `json:"webhook"`
	}](t, rec)
	if globalHook.Webhook.PlatformID != nil {
		t.Fatalf("global webhook should have no platform_id: %+v", globalHook)
	}

	// Creating through the platform path forces the path platform, ignoring any
	// platform_id smuggled in the body.
	created := nwCreatePlatformHook(t, env, p1, "alice", "http://127.0.0.1:9/nw-p1", map[string]any{"platform_id": p2})
	if created.PlatformID == nil || *created.PlatformID != p1 {
		t.Fatalf("platform webhook must be pinned to the path platform: %+v", created)
	}
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+p2.String()+"/webhooks", "carol", nil)
	nwWantStatus(t, rec, http.StatusOK, "list p2 webhooks")
	if strings.Contains(rec.Body.String(), created.ID.String()) {
		t.Fatalf("hook created for p1 leaked into p2 listing: %s", rec.Body.String())
	}

	// Every p2 / global hook operation through the p1 path must be refused.
	for _, tc := range []struct {
		method, target string
		body           any
	}{
		{http.MethodGet, w2.Webhook.ID.String(), nil},
		{http.MethodPatch, w2.Webhook.ID.String(), map[string]any{"description": "hijack"}},
		{http.MethodDelete, w2.Webhook.ID.String(), nil},
		{http.MethodPost, w2.Webhook.ID.String() + "/rotate-secret", nil},
		{http.MethodPost, w2.Webhook.ID.String() + "/test", nil},
		{http.MethodGet, w2.Webhook.ID.String() + "/deliveries", nil},
		{http.MethodPost, w2.Webhook.ID.String() + "/deliveries/1/retry", nil},
		{http.MethodGet, globalHook.Webhook.ID.String(), nil},
		{http.MethodPost, globalHook.Webhook.ID.String() + "/rotate-secret", nil},
	} {
		rec := env.do(tc.method, "/api/v1/platform-admin/"+p1.String()+"/webhooks/"+tc.target, "alice", tc.body)
		nwWantStatus(t, rec, http.StatusForbidden, "p1 path "+tc.method+" "+tc.target)
		if !strings.Contains(rec.Body.String(), "does not belong") {
			t.Fatalf("ownership rejection should explain itself: %s", rec.Body.String())
		}
	}

	// Non-admins never reach the p1 surface, and p2's admin cannot drive p1.
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+p1.String()+"/webhooks", "bob", nil)
	nwWantStatus(t, rec, http.StatusForbidden, "non-admin p1 list")
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+p1.String()+"/webhooks/"+created.ID.String(), "carol", nil)
	nwWantStatus(t, rec, http.StatusForbidden, "p2 admin reading p1 hook")

	// A global administrator may manage both platforms' hooks.
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+w2.Webhook.ID.String(), "", nil)
	nwWantStatus(t, rec, http.StatusOK, "global admin get p2 hook")
}

func TestNotifyWebhookScopeWebhookSecretLifecycle(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse(nwAliceID)
	suffix := uuid.NewString()[:8]
	platform := nwPlatform(t, env, "nw-whs-"+suffix, alice)

	type capture struct {
		signature string
		timestamp int64
		body      []byte
		platform  string
	}
	captured := make(chan capture, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var raw map[string]any
		_ = json.Unmarshal(body, &raw)
		ts, _ := strconv.ParseInt(r.Header.Get("X-IAM-Timestamp"), 10, 64)
		pid, _ := raw["platform_id"].(string)
		captured <- capture{signature: r.Header.Get("X-IAM-Signature"), timestamp: ts, body: body, platform: pid}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	first := nwCreatePlatformHook(t, env, platform, "alice", srv.URL, nil)
	if first.Secret == "" || len(first.Secret) < 20 || !first.SecretSet {
		t.Fatalf("create should return the secret once: %+v", first)
	}

	// The secret is returned exactly once: reads never carry it.
	rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+first.ID.String(), "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "get hook")
	nwAssertRedacted(t, "get hook", rec.Body.String(), first.Secret)
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "list hooks")
	nwAssertRedacted(t, "list hooks", rec.Body.String(), first.Secret)
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+first.ID.String(), "", nil)
	nwWantStatus(t, rec, http.StatusOK, "global get hook")
	nwAssertRedacted(t, "global get hook", rec.Body.String(), first.Secret)

	// A test delivery is signed with the current secret and names the platform.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+first.ID.String()+"/test", "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "test delivery")
	if got := decodeInto[struct {
		OK     bool `json:"ok"`
		Status int  `json:"status"`
	}](t, rec); !got.OK || got.Status != 200 {
		t.Fatalf("test delivery failed: %s", rec.Body.String())
	}
	nwAssertRedacted(t, "test delivery result", rec.Body.String(), first.Secret)
	before := <-captured
	if !webhook.Verify(first.Secret, time.Unix(before.timestamp, 0), before.body, before.signature) {
		t.Fatalf("test delivery was not signed with the created secret")
	}
	if before.platform != platform.String() {
		t.Fatalf("test envelope should carry the platform id, got %q", before.platform)
	}

	// Rotate through the platform path: new secret, old one no longer signs.
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+first.ID.String()+"/rotate-secret", "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "rotate secret")
	rotated := decodeInto[struct {
		Secret string `json:"secret"`
	}](t, rec)
	if rotated.Secret == "" || rotated.Secret == first.Secret {
		t.Fatalf("rotate did not produce a new secret: %+v", rotated)
	}

	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+first.ID.String()+"/test", "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "test delivery after rotate")
	after := <-captured
	if !webhook.Verify(rotated.Secret, time.Unix(after.timestamp, 0), after.body, after.signature) {
		t.Fatalf("delivery after rotate is not signed with the new secret")
	}
	if webhook.Verify(first.Secret, time.Unix(after.timestamp, 0), after.body, after.signature) {
		t.Fatalf("delivery after rotate is still signed with the revoked secret")
	}

	// Rotated secret is not readable afterwards either.
	rec = env.do(http.MethodGet, "/api/v1/webhooks/"+first.ID.String(), "", nil)
	nwWantStatus(t, rec, http.StatusOK, "get hook after rotate")
	nwAssertRedacted(t, "get hook after rotate", rec.Body.String(), rotated.Secret)
	if !strings.Contains(rec.Body.String(), `"secret_set":true`) {
		t.Fatalf("secret_set should stay true after rotation: %s", rec.Body.String())
	}

	// A platform administrator cannot rotate a hook of another platform even
	// when only the secret is at stake.
	other := nwPlatform(t, env, "nw-whs2-"+suffix, uuid.MustParse(nwCarolID))
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+other.String()+"/webhooks/"+first.ID.String()+"/rotate-secret", "carol", nil)
	nwWantStatus(t, rec, http.StatusForbidden, "rotate foreign hook")
}

func TestNotifyWebhookScopeWebhookDeliveryRetry(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse(nwAliceID)
	suffix := uuid.NewString()[:8]
	platform := nwPlatform(t, env, "nw-whd-"+suffix, alice)
	other := nwPlatform(t, env, "nw-whd2-"+suffix, uuid.MustParse(nwCarolID))

	hook := nwCreatePlatformHook(t, env, platform, "alice", "http://127.0.0.1:9/nw-retry", nil)
	sibling := nwCreatePlatformHook(t, env, platform, "alice", "http://127.0.0.1:9/nw-retry2", nil)
	base := time.Now().UnixNano() % 1_000_000_000

	ctx := context.Background()
	for _, row := range []struct {
		hook     uuid.UUID
		eventID  int64
		status   string
		attempts int
	}{
		{hook.ID, base + 1, "delivered", 3},
		{sibling.ID, base + 2, "failed", 5},
	} {
		stmt := fmt.Sprintf(`INSERT INTO iam.iam_webhook_delivery
			(webhook_id, event_id, event_type, payload, status, attempts, last_error)
			VALUES ('%s',%d,'GROUP_MEMBER_ADDED','{}'::jsonb,'%s',%d,'boom')`,
			row.hook, row.eventID, row.status, row.attempts)
		if err := env.st.Exec(ctx, stmt); err != nil {
			t.Fatalf("insert delivery: %v", err)
		}
	}

	listDeliveries := func(platformID, hookID uuid.UUID, actor string) []struct {
		ID       int64  `json:"id"`
		Status   string `json:"status"`
		Attempts int    `json:"attempts"`
	} {
		t.Helper()
		rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+platformID.String()+"/webhooks/"+hookID.String()+"/deliveries", actor, nil)
		nwWantStatus(t, rec, http.StatusOK, "list deliveries")
		return decodeInto[struct {
			Items []struct {
				ID       int64  `json:"id"`
				Status   string `json:"status"`
				Attempts int    `json:"attempts"`
			} `json:"items"`
		}](t, rec).Items
	}

	items := listDeliveries(platform, hook.ID, "alice")
	if len(items) != 1 || items[0].Status != "delivered" {
		t.Fatalf("unexpected deliveries for hook: %+v", items)
	}
	deliveryID := items[0].ID

	// Retry flips the row back to pending and re-arms attempts; a second retry
	// is a no-op (404) so queued retries cannot duplicate a delivery.
	rec := env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/%d/retry", platform, hook.ID, deliveryID), "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "first retry")
	items = listDeliveries(platform, hook.ID, "alice")
	if len(items) != 1 || items[0].Status != "pending" || items[0].Attempts != 0 {
		t.Fatalf("retry should reset the delivery: %+v", items)
	}
	rec = env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/%d/retry", platform, hook.ID, deliveryID), "alice", nil)
	nwWantStatus(t, rec, http.StatusNotFound, "second retry while pending")
	if items = listDeliveries(platform, hook.ID, "alice"); len(items) != 1 {
		t.Fatalf("duplicate retry created rows: %+v", items)
	}

	// A delivery of a sibling hook cannot be retried through this hook's path.
	siblingItems := listDeliveries(platform, sibling.ID, "alice")
	if len(siblingItems) != 1 {
		t.Fatalf("unexpected sibling deliveries: %+v", siblingItems)
	}
	rec = env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/%d/retry", platform, hook.ID, siblingItems[0].ID), "alice", nil)
	nwWantStatus(t, rec, http.StatusNotFound, "retry delivery of another hook")

	// Another platform's administrator cannot reach the hook at all.
	rec = env.do(http.MethodPost, fmt.Sprintf("/api/v1/platform-admin/%s/webhooks/%s/deliveries/%d/retry", other, hook.ID, deliveryID), "carol", nil)
	nwWantStatus(t, rec, http.StatusForbidden, "retry through foreign platform")

	// Failed attempts in the past do not corrupt the subscription itself.
	rec = env.do(http.MethodGet, "/api/v1/platform-admin/"+platform.String()+"/webhooks/"+hook.ID.String(), "alice", nil)
	nwWantStatus(t, rec, http.StatusOK, "get hook after retries")
	hookState := decodeInto[struct {
		Enabled bool `json:"enabled"`
	}](t, rec)
	if !hookState.Enabled {
		t.Fatalf("delivery retries must not disable the subscription")
	}
}

func TestNotifyWebhookScopeWebhookURLValidation(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse(nwAliceID)
	platform := nwPlatform(t, env, "nw-whu-"+uuid.NewString()[:8], alice)

	// Plain http is only for loopback; a platform administrator cannot point a
	// hook at an arbitrary cleartext host.
	rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", map[string]any{
		"url": "http://10.0.0.5/hook", "events": []string{"GROUP_MEMBER_ADDED"},
	})
	nwWantStatus(t, rec, http.StatusUnprocessableEntity, "plain http to a private host")

	// https is accepted for any host, including link-local metadata and RFC1918
	// addresses. A platform administrator can therefore make IAM issue a
	// server-side POST to internal endpoints (via create + /test or a real
	// event), i.e. the subscription URL is an SSRF primitive.
	// https must not become a bypass: link-local metadata, RFC1918, loopback,
	// the unspecified address and multicast groups are all refused up front.
	for _, target := range []string{
		"https://169.254.169.254/latest/meta-data/",
		"https://10.255.255.1/hook",
		"https://127.0.0.1:8443/internal",
		"https://0.0.0.0/hook",
		"https://224.0.0.1/hook",
		"https://LOCALHOST./hook",
	} {
		rec := env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.String()+"/webhooks", "alice", map[string]any{
			"url": target, "events": []string{"GROUP_MEMBER_ADDED"},
		})
		nwWantStatus(t, rec, http.StatusUnprocessableEntity, "https to an internal address: "+target)
	}
}
