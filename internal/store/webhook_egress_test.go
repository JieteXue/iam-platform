package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Outbound webhook targets are an SSRF surface: a platform administrator
// supplies the URL and the server POSTs from inside the network. Anything that
// is not publicly routable must be refused at creation, not only at send time.
func TestValidateWebhookRejectsNonPublicTargets(t *testing.T) {
	bad := []string{
		"https://127.0.0.1/hook",
		"https://127.0.0.2/hook",
		"https://localhost/hook",
		"https://LOCALHOST/hook",
		"https://localhost./hook",
		"https://10.0.0.5/hook",
		"https://172.16.0.9/hook",
		"https://192.168.1.10/hook",
		"https://169.254.169.254/latest/meta-data",
		"https://[fd00::1]/hook",
		"https://[::1]/hook",
		"https://0.0.0.0/hook",
		"https://[::]/hook",
		"https://224.0.0.1/hook",
		"https://[ff02::1]/hook",
		"https://0.1.2.3/hook",
		"https://100.64.0.1/hook",
		"https://255.255.255.255/hook",
	}
	for _, raw := range bad {
		if _, _, _, err := validateWebhook(model.CreateWebhookInput{URL: raw}); err == nil {
			t.Errorf("validateWebhook(%q) accepted a non-public target", raw)
		}
	}
}

func TestValidateWebhookAllowsPublicAndLocalTest(t *testing.T) {
	good := []string{
		"https://hooks.example.com/services/abc",
		"HTTPS://Hooks.Example.com/services/abc",
		"http://127.0.0.1:8080/hook",
		"http://127.0.0.2:8080/hook",
		"http://[::1]:8080/hook",
		"http://localhost:8080/hook",
	}
	for _, raw := range good {
		if _, _, _, err := validateWebhook(model.CreateWebhookInput{URL: raw}); err != nil {
			t.Errorf("validateWebhook(%q) rejected a valid target: %v", raw, err)
		}
	}
}

// The stored audit row (not just the pure helper) must drop the path/query:
// Slack-style endpoints carry their bearer secret there.
func TestCreateWebhookAuditMasksTarget(t *testing.T) {
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	owner, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "whaudit-" + suffix, DisplayName: "WH " + suffix, Email: "whaudit-" + suffix + "@example.edu",
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	code := "whaudit-" + suffix
	p, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: code, Name: code, OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	w, _, err := testStore.CreateWebhook(ctx, model.CreateWebhookInput{
		PlatformID: &p.ID,
		URL:        "https://hooks.example.com/services/T000/B000/SUPERSECRET?token=abc",
		Events:     []string{"USER_CREATED"},
	}, "test")
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_webhook WHERE platform_id=$1`, p.ID)
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_platform WHERE id=$1`, p.ID)
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_user WHERE id=$1`, owner.ID)
	})

	var raw []byte
	if err := testStore.pool.QueryRow(ctx,
		`SELECT detail FROM iam.iam_audit_log WHERE action='WEBHOOK_CREATED' AND subject_id=$1`, w.ID).Scan(&raw); err != nil {
		t.Fatalf("read audit: %v", err)
	}
	var detail map[string]any
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	hint, _ := detail["url"].(string)
	if hint == "" {
		t.Fatalf("audit detail has no url hint: %s", raw)
	}
	for _, leak := range []string{"SUPERSECRET", "token=", "/services/"} {
		if strings.Contains(hint, leak) {
			t.Fatalf("WEBHOOK_CREATED audit leaks %q: %q", leak, hint)
		}
	}
}

// The audit trail must not keep the full target: Slack-style endpoints carry
// their bearer secret in the path.
func TestWebhookAuditDetailMasksTarget(t *testing.T) {
	hint := webhookURLHint("https://hooks.slack.com/services/T000/B000/SUPERSECRET?token=abc")
	if strings.Contains(hint, "SUPERSECRET") || strings.Contains(hint, "token=") {
		t.Fatalf("webhook audit hint leaks the target secret: %q", hint)
	}
	if !strings.Contains(hint, "hooks.slack.com") {
		t.Fatalf("webhook audit hint should keep the host for operators: %q", hint)
	}
}
