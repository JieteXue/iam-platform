package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// opsFixture builds an isolated user/platform/role/permission set so these
// regression tests never touch the seeded demo data other tests rely on.
type opsFixture struct {
	user     model.User
	other    model.User
	platform model.Platform
	role     model.Role
	perm     model.Permission
}

func newOpsFixture(t *testing.T) *opsFixture {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	mk := func(prefix string) model.User {
		u, err := testStore.CreateUser(ctx, model.CreateUserInput{
			Username:      prefix + "-" + suffix,
			DisplayName:   prefix + " ops",
			Email:         prefix + "-" + suffix + "@ops.example.edu",
			EmployeeID:    strings.ToUpper(prefix) + suffix,
			EmailVerified: true,
		}, "test")
		if err != nil {
			t.Fatalf("create user %s: %v", prefix, err)
		}
		return u
	}
	f := &opsFixture{user: mk("opsa"), other: mk("opsb")}
	platform, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "ops-" + suffix, Name: "Ops " + suffix, OwnerUserIDs: []uuid.UUID{f.other.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	f.platform = platform
	perm, err := testStore.CreatePermission(ctx, platform.ID, model.CreatePermissionInput{
		Code: "doc.read", Name: "Read", ResourceType: "DOC", Action: "read",
	}, "test")
	if err != nil {
		t.Fatalf("create permission: %v", err)
	}
	f.perm = perm
	role, err := testStore.CreateRole(ctx, platform.ID, model.CreateRoleInput{Code: "reader", Name: "Reader"}, "test")
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	f.role = role
	if _, err := testStore.SetRolePermissions(ctx, role.ID, []uuid.UUID{perm.ID}, "test"); err != nil {
		t.Fatalf("set role permissions: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_audit_log WHERE detail->>'platform_id' = $1`, platform.ID.String())
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_outbox_event WHERE platform_id = $1`, platform.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_platform WHERE id=$1`, platform.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_user WHERE id = ANY($1)`, []uuid.UUID{f.user.ID, f.other.ID})
	})
	return f
}

func (f *opsFixture) bind(t *testing.T, userID uuid.UUID) model.UserRoleBinding {
	t.Helper()
	b, err := testStore.CreateUserBinding(context.Background(), model.CreateUserBindingInput{
		UserID: userID, PlatformID: f.platform.ID, RoleID: f.role.ID,
		Scope: model.Scope{Type: "GLOBAL"},
	}, "test")
	if err != nil {
		t.Fatalf("create binding: %v", err)
	}
	return b
}

func (f *opsFixture) check(t *testing.T, userID uuid.UUID) model.Decision {
	t.Helper()
	d, err := testStore.Check(context.Background(), model.CheckRequest{
		UserID: userID, Platform: f.platform.Code, Action: "doc.read",
		Resource: model.CheckResource{Type: "", ID: ""},
	})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return d
}

// TestOpsRegressionUserDisable: a disabled person is denied on the next check
// (status is read live, not cached), cannot gain new bindings, and a personal
// access token issued before the disable is expected to stop working.
func TestOpsRegressionUserDisable(t *testing.T) {
	ctx := context.Background()
	f := newOpsFixture(t)
	f.bind(t, f.user.ID)

	if d := f.check(t, f.user.ID); !d.Allowed {
		t.Fatalf("baseline must allow: %+v", d)
	}

	_, secret, err := testStore.CreateAPIToken(ctx, f.user.ID, "ops", time.Hour, nil, []string{"*"}, nil, "test")
	if err != nil {
		t.Fatalf("create PAT: %v", err)
	}
	if _, _, err := testStore.ResolveAPIToken(ctx, secret); err != nil {
		t.Fatalf("fresh PAT must resolve: %v", err)
	}

	pvBefore, _ := testStore.PolicyVersion(ctx)
	avBefore, _ := testStore.AuthzVersion(ctx)
	if _, err := testStore.DisableUser(ctx, f.user.ID, "test"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	t.Cleanup(func() { _, _ = testStore.EnableUser(context.Background(), f.user.ID, "test") })

	d := f.check(t, f.user.ID)
	if d.Allowed || d.Reason != "user is disabled" {
		t.Fatalf("disabled user still allowed: %+v", d)
	}
	if got, _ := testStore.AuthzVersion(ctx); got <= avBefore {
		t.Fatalf("authz_version must advance on disable: %d -> %d", avBefore, got)
	}
	// Disabling changes the answers IAM will give, so the public fingerprint
	// must move as well (clients key their decision caches on it).
	if got, _ := testStore.PolicyVersion(ctx); got <= pvBefore {
		t.Fatalf("policy_version must advance on a status change: %d -> %d", pvBefore, got)
	}

	// A disabled account must not be granted new platform roles.
	if _, err := testStore.CreateUserBinding(ctx, model.CreateUserBindingInput{
		UserID: f.user.ID, PlatformID: f.platform.ID, RoleID: f.role.ID, Scope: model.Scope{Type: "GLOBAL"},
	}, "test"); !errors.Is(err, ErrValidation) {
		t.Fatalf("binding a disabled user: want ErrValidation, got %v", err)
	}

	// A PAT minted before the disable must stop resolving: otherwise disabling
	// an account leaves a working credential behind.
	if _, _, err := testStore.ResolveAPIToken(ctx, secret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("PAT of a disabled user must not resolve, got %v", err)
	}

	if _, err := testStore.EnableUser(ctx, f.user.ID, "test"); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if d := f.check(t, f.user.ID); !d.Allowed {
		t.Fatalf("re-enabled user must be allowed again: %+v", d)
	}
}

// TestOpsRegressionPolicyVersionFingerprint: policy_version is what
// /authorization/check echoes back to clients that cache decisions. It must move
// when the role→permission map changes; binding churn is covered by the
// authz_version cache generation.
func TestOpsRegressionPolicyVersionFingerprint(t *testing.T) {
	ctx := context.Background()
	f := newOpsFixture(t)

	pvStart, _ := testStore.PolicyVersion(ctx)
	avStart, _ := testStore.AuthzVersion(ctx)

	binding := f.bind(t, f.user.ID)
	pvAfterBind, _ := testStore.PolicyVersion(ctx)
	avAfterBind, _ := testStore.AuthzVersion(ctx)
	if avAfterBind <= avStart {
		t.Fatalf("authz_version must advance on binding create: %d -> %d", avStart, avAfterBind)
	}
	if pvAfterBind <= pvStart {
		t.Fatalf("policy_version must advance when a binding is created: %d -> %d", pvStart, pvAfterBind)
	}

	// Changing the role's permissions is the documented policy change.
	if _, err := testStore.SetRolePermissions(ctx, f.role.ID, []uuid.UUID{f.perm.ID}, "test"); err != nil {
		t.Fatalf("set role permissions: %v", err)
	}
	pvAfterPerms, _ := testStore.PolicyVersion(ctx)
	if pvAfterPerms <= pvAfterBind {
		t.Fatalf("policy_version must advance on a role permission change: %d -> %d", pvAfterBind, pvAfterPerms)
	}
	if d := f.check(t, f.user.ID); d.PolicyVersion != pvAfterPerms || !d.Allowed {
		t.Fatalf("check must echo the new policy version and stay allowed: %+v", d)
	}

	if _, err := testStore.RevokeUserBinding(ctx, binding.ID, "test"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if d := f.check(t, f.user.ID); d.Allowed {
		t.Fatalf("revoked binding must not allow: %+v", d)
	}
	if got, _ := testStore.AuthzVersion(ctx); got <= avAfterBind {
		t.Fatalf("authz_version must advance on revoke: %d -> %d", avAfterBind, got)
	}
}

// TestOpsRegressionAuditDetail checks that the operator-visible audit trail
// names the object and the action, and carries no personal data or secrets.
func TestOpsRegressionAuditDetail(t *testing.T) {
	ctx := context.Background()
	f := newOpsFixture(t)
	binding := f.bind(t, f.user.ID)
	if _, err := testStore.RevokeUserBinding(ctx, binding.ID, "test"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := testStore.DisableUser(ctx, f.user.ID, "test"); err != nil {
		t.Fatalf("disable: %v", err)
	}

	logs, _, err := testStore.ListAuditLogsPage(ctx, AuditFilter{}, 200, 0)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	byAction := map[string]model.AuditLog{}
	for _, l := range logs {
		if l.SubjectID != nil && *l.SubjectID == f.user.ID {
			byAction[l.Action] = l
		}
	}
	for _, action := range []string{"USER_ROLE_BOUND", "USER_ROLE_REVOKED", "USER_DISABLED"} {
		l, ok := byAction[action]
		if !ok {
			t.Fatalf("missing audit action %s for user (saw %v)", action, keys(byAction))
		}
		if l.SubjectType != "USER" {
			t.Fatalf("%s subject_type=%q, want USER", action, l.SubjectType)
		}
		if action == "USER_ROLE_BOUND" || action == "USER_ROLE_REVOKED" {
			if l.Detail["binding_id"] == nil || l.Detail["role_id"] == nil {
				t.Fatalf("%s detail must name the binding and role: %v", action, l.Detail)
			}
		}
		blob, _ := json.Marshal(l.Detail)
		for _, leak := range []string{f.user.Email, "secret", "token", "password"} {
			if leak != "" && containsFold(string(blob), leak) {
				t.Fatalf("%s detail leaks %q: %s", action, leak, blob)
			}
		}
	}
}

// TestOpsRegressionOutboxWebhook: a mutation produces exactly one outbox event
// and one delivery per subscription (even when the enqueuer runs twice), a
// delivery failure never rolls back the mutation, and a manual retry is
// idempotent once the row is already pending.
func TestOpsRegressionOutboxWebhook(t *testing.T) {
	ctx := context.Background()
	f := newOpsFixture(t)

	hook, _, err := testStore.CreateWebhook(ctx, model.CreateWebhookInput{
		URL: "https://hooks.invalid/ops-" + uuid.NewString()[:8], Description: "ops",
		Events: []string{"USER_DISABLED"}, MaxRetries: 2,
	}, "test")
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	t.Cleanup(func() { _ = testStore.DeleteWebhook(context.Background(), hook.ID, "test") })

	if _, err := testStore.DisableUser(ctx, f.user.ID, "test"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(context.Background(), `DELETE FROM iam.iam_webhook_delivery WHERE webhook_id=$1`, hook.ID)
		_, _ = testStore.pool.Exec(context.Background(), `DELETE FROM iam.iam_outbox_event WHERE aggregate_id=$1`, f.user.ID)
	})

	var eventID int64
	if err := testStore.pool.QueryRow(ctx, `SELECT id FROM iam.iam_outbox_event
		WHERE event_type='USER_DISABLED' AND aggregate_id=$1 ORDER BY id DESC LIMIT 1`, f.user.ID).Scan(&eventID); err != nil {
		t.Fatalf("outbox event missing: %v", err)
	}

	if _, _, err := testStore.EnqueueWebhookDeliveries(ctx, 500); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	inserted, _, err := testStore.EnqueueWebhookDeliveries(ctx, 500)
	if err != nil {
		t.Fatalf("enqueue again: %v", err)
	}
	if inserted != 0 {
		t.Fatalf("re-running the enqueuer duplicated %d deliveries", inserted)
	}
	var deliveries int
	if err := testStore.pool.QueryRow(ctx, `SELECT count(*) FROM iam.iam_webhook_delivery
		WHERE webhook_id=$1 AND event_id=$2`, hook.ID, eventID).Scan(&deliveries); err != nil {
		t.Fatalf("count deliveries: %v", err)
	}
	if deliveries != 1 {
		t.Fatalf("want exactly one delivery per event, got %d", deliveries)
	}

	// Delivery attempt 1 fails: the outbox retry only touches the event row and
	// the user stays disabled (a webhook outage must not undo the change).
	if err := testStore.MarkOutboxFailed(ctx, eventID, errors.New("hook refused")); err != nil {
		t.Fatalf("mark outbox failed: %v", err)
	}
	var status string
	var attempts int
	if err := testStore.pool.QueryRow(ctx, `SELECT status, attempts FROM iam.iam_outbox_event WHERE id=$1`, eventID).
		Scan(&status, &attempts); err != nil {
		t.Fatalf("outbox state: %v", err)
	}
	if status != "pending" || attempts != 1 {
		t.Fatalf("outbox retry state: status=%s attempts=%d", status, attempts)
	}
	if u, err := testStore.GetUser(ctx, f.user.ID); err != nil || u.Status != "disabled" {
		t.Fatalf("mutation must survive a webhook failure: status=%v err=%v", u.Status, err)
	}

	jobs, err := testStore.ClaimWebhookDeliveries(ctx, 200)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	var job *WebhookJob
	for i := range jobs {
		if jobs[i].WebhookID == hook.ID {
			job = &jobs[i]
		}
	}
	if job == nil {
		t.Fatalf("delivery was not claimable")
	}
	if err := testStore.CompleteWebhookDelivery(ctx, *job, false, 500, "boom", 0); err != nil {
		t.Fatalf("first failure: %v", err)
	}
	if _, err := testStore.pool.Exec(ctx, `UPDATE iam.iam_webhook_delivery SET next_attempt_at=now() WHERE id=$1`, job.DeliveryID); err != nil {
		t.Fatalf("reset next_attempt_at: %v", err)
	}
	jobs, err = testStore.ClaimWebhookDeliveries(ctx, 200)
	if err != nil {
		t.Fatalf("claim 2: %v", err)
	}
	job = nil
	for i := range jobs {
		if jobs[i].WebhookID == hook.ID {
			job = &jobs[i]
		}
	}
	if job == nil {
		t.Fatalf("second attempt was not claimable")
	}
	if err := testStore.CompleteWebhookDelivery(ctx, *job, false, 500, "boom", 0); err != nil {
		t.Fatalf("second failure: %v", err)
	}
	if err := testStore.pool.QueryRow(ctx, `SELECT status FROM iam.iam_webhook_delivery WHERE id=$1`, job.DeliveryID).Scan(&status); err != nil {
		t.Fatalf("delivery state: %v", err)
	}
	if status != "failed" {
		t.Fatalf("after max retries the delivery must be failed, got %s", status)
	}

	if err := testStore.RetryWebhookDelivery(ctx, hook.ID, job.DeliveryID); err != nil {
		t.Fatalf("manual retry: %v", err)
	}
	if err := testStore.RetryWebhookDelivery(ctx, hook.ID, job.DeliveryID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("retrying an already pending delivery must be a no-op error, got %v", err)
	}
	// Retry is scoped to its webhook: another id must not match.
	if err := testStore.RetryWebhookDelivery(ctx, uuid.New(), job.DeliveryID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("retry through a foreign webhook must be not found, got %v", err)
	}
}

func keys(m map[string]model.AuditLog) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}
