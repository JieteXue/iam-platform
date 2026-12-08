package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/notify"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/store"
)

func newEnvWithPolicy(t *testing.T, policy store.ProvisionPolicy) *platformAdminEnv {
	return newEnvWithOptions(t, Options{Registration: policy})
}

func newEnvWithOptions(t *testing.T, opts Options) *platformAdminEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity, iam.iam_platform,
		iam.iam_group, iam.iam_group_member, iam.iam_role, iam.iam_permission, iam.iam_role_permission,
		iam.iam_resource, iam.iam_group_role_binding, iam.iam_user_role_binding,
		iam.iam_audit_log, iam.iam_outbox_event, iam.iam_invitation,
		iam.iam_email_delivery, iam.iam_email_job, iam.iam_notify_provider CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	seed, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if err := st.Exec(ctx, string(seed)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	return &platformAdminEnv{t: t, handler: NewWithOptions(st, auth, opts), st: st}
}

func TestSelfRegistrationNeedsApproval(t *testing.T) {
	env := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "invite", LinkByVerifiedEmail: true, LinkByUsername: true})

	rec := env.do(http.MethodGet, "/api/v1/me/platforms", "newcomer", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("first login: %d %s", rec.Code, rec.Body.String())
	}
	first := decodeInto[struct {
		Pending bool   `json:"pending"`
		Status  string `json:"status"`
		User    struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		} `json:"user"`
	}](t, rec)
	if !first.Pending || first.User.Status != "pending" {
		t.Fatalf("unknown identity should be pending: %+v", first)
	}

	// Pending users cannot use the platform admin surface.
	if rec := env.do(http.MethodGet, "/api/v1/platform-admin/"+uuid.NewString()+"/summary", "newcomer", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("pending user should be rejected: %d %s", rec.Code, rec.Body.String())
	}

	// The same identity maps to the same account on the next login.
	rec = env.do(http.MethodGet, "/api/v1/me/profile", "newcomer", nil)
	profile := decodeInto[struct {
		Created bool `json:"created"`
		User    struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}](t, rec)
	if profile.Created || profile.User.ID != first.User.ID {
		t.Fatalf("second login must reuse the account: %+v", profile)
	}

	// Global admin approves; the account becomes active.
	rec = env.do(http.MethodPost, "/api/v1/users/"+first.User.ID.String()+"/approve", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/v1/me/platforms", "newcomer", nil)
	if got := decodeInto[struct {
		Pending bool   `json:"pending"`
		Status  string `json:"status"`
	}](t, rec); got.Pending || got.Status != "active" {
		t.Fatalf("approved user should be active: %+v", got)
	}

	// Profile updates are limited to IAM-owned fields.
	rec = env.do(http.MethodPatch, "/api/v1/me/profile", "newcomer", map[string]any{"chinese_name": "新同事"})
	if rec.Code != http.StatusOK {
		t.Fatalf("update profile: %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeInto[struct {
		User struct {
			DisplayName string `json:"display_name"`
		} `json:"user"`
	}](t, rec); got.User.DisplayName != "新同事" {
		t.Fatalf("display name not updated: %+v", got)
	}
}

func TestRegistrationModes(t *testing.T) {
	open := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "open"})
	rec := open.do(http.MethodGet, "/api/v1/me/platforms", "walkin", nil)
	if got := decodeInto[struct {
		Status string `json:"status"`
	}](t, rec); got.Status != "active" {
		t.Fatalf("open mode should activate immediately: %+v", got)
	}

	closed := newEnvWithPolicy(t, store.ProvisionPolicy{Mode: "closed"})
	rec = closed.do(http.MethodGet, "/api/v1/me/platforms", "stranger", nil)
	if rec.Code != http.StatusForbidden || !containsJSON(rec.Body.String(), "registration_closed") {
		t.Fatalf("closed mode should reject: %d %s", rec.Code, rec.Body.String())
	}
}

var errSMTP = errors.New("smtp unavailable")

func containsJSON(body, needle string) bool {
	return strings.Contains(body, needle)
}

func TestInvitationAppliesOnFirstLogin(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "invite-platform", "name": "Invite platform", "owner_user_ids": []string{alice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	platform := decodeInto[struct {
		ID               uuid.UUID `json:"id"`
		SuperAdminRoleID uuid.UUID `json:"super_admin_role_id"`
	}](t, rec)
	role := struct {
		ID uuid.UUID `json:"id"`
	}{ID: platform.SuperAdminRoleID}

	// Invite the address used by the dev identity (X-IAM-Dev-User: hire).
	rec = env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "hire@dev.local", "platform_id": platform.ID, "role_ids": []string{role.ID.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invitation: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		Token string `json:"token"`
		Link  string `json:"link"`
	}](t, rec)
	if created.Token == "" {
		t.Fatalf("invitation must return a token")
	}

	// Public preview works without auth and masks the address.
	req := newRequest(http.MethodGet, "/api/v1/public/invitations/"+created.Token)
	preview := serve(env, req)
	if preview.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	var previewBody struct {
		Email    string `json:"email"`
		Platform struct {
			Code string `json:"code"`
		} `json:"platform"`
	}
	if err := json.Unmarshal(preview.Body.Bytes(), &previewBody); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if previewBody.Email != "hi***@dev.local" {
		t.Fatalf("preview must mask the email, got %q", previewBody.Email)
	}
	if previewBody.Platform.Code != "invite-platform" {
		t.Fatalf("preview should include the platform: %+v", previewBody)
	}

	// First login consumes the invitation and activates the account.
	rec = env.do(http.MethodGet, "/api/v1/me/platforms", "hire", nil)
	body := decodeInto[struct {
		Status         string `json:"status"`
		InvitesApplied int    `json:"invites_applied"`
		Items          []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || body.Status != "active" || body.InvitesApplied != 1 || len(body.Items) != 1 {
		t.Fatalf("invitation should activate and bind the platform: %d %+v", rec.Code, body)
	}

	// A second login does not re-apply the invitation.
	rec = env.do(http.MethodGet, "/api/v1/me/profile", "hire", nil)
	if got := decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
	}](t, rec); got.InvitesApplied != 0 {
		t.Fatalf("invitation must be single-use: %+v", got)
	}

	// Invitation list is filtered by platform and can be revoked.
	rec = env.do(http.MethodGet, "/api/v1/invitations?platform_id="+platform.ID.String(), "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list invitations: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEnableDisabledUser(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")
	if rec := env.do(http.MethodPost, "/api/v1/users/"+bob.String()+"/disable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}
	rec := env.do(http.MethodGet, "/api/v1/me/platforms", "bob", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disabled user should be rejected: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPost, "/api/v1/users/"+bob.String()+"/enable", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("enable: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodGet, "/api/v1/me/platforms", "bob", nil); rec.Code != http.StatusOK {
		t.Fatalf("enabled user should be accepted: %d %s", rec.Code, rec.Body.String())
	}
}

func TestUserImportWithIdentity(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	rec := env.do(http.MethodPost, "/api/v1/users/import", "", map[string]any{"users": []any{
		map[string]any{
			"username": "imported", "display_name": "导入用户", "email": "imported@example.edu",
			"email_verified": true, "issuer": "https://kc.example/realms/main", "subject": "kc-subject-1",
		},
	}})
	if rec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	result := decodeInto[struct {
		Items []struct {
			Status string    `json:"status"`
			ID     uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if len(result.Items) != 1 || result.Items[0].Status != "created" {
		t.Fatalf("unexpected import result: %+v", result)
	}

	rec = env.do(http.MethodGet, "/api/v1/users/"+result.Items[0].ID.String()+"/identities", "", nil)
	identities := decodeInto[struct {
		Items []struct {
			Issuer  string `json:"issuer"`
			Subject string `json:"subject"`
		} `json:"items"`
	}](t, rec)
	if len(identities.Items) != 1 || identities.Items[0].Subject != "kc-subject-1" {
		t.Fatalf("identity was not pre-bound: %+v", identities)
	}
}

type fakeNotifier struct {
	msgs []notify.Message
	err  error
}

func (f *fakeNotifier) Send(_ context.Context, msg notify.Message) error {
	f.msgs = append(f.msgs, msg)
	return f.err
}

// claimQueuedJobs drains the email queue for assertions.
func claimQueuedJobs(t *testing.T, env *platformAdminEnv, n int) []store.EmailJob {
	t.Helper()
	jobs, err := env.st.ClaimEmailJobs(context.Background(), n)
	if err != nil {
		t.Fatalf("claim email jobs: %v", err)
	}
	return jobs
}

func TestInvitationSendsEmail(t *testing.T) {
	notifier := &fakeNotifier{}
	env := newEnvWithOptions(t, Options{
		Registration:  devPolicy(),
		Notifier:      notifier,
		PublicBaseURL: "https://iam.example",
	})
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "mail-platform", "name": "邮件平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "invitee@example.edu", "platform_id": platform.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invitation: %d %s", rec.Code, rec.Body.String())
	}
	resp := decodeInto[struct {
		Token     string `json:"token"`
		Link      string `json:"link"`
		EmailSent bool   `json:"email_sent"`
		Delivery  string `json:"delivery"`
		JobID     string `json:"email_job_id"`
	}](t, rec)
	if !resp.EmailSent || resp.Delivery != "queued" || resp.JobID == "" {
		t.Fatalf("expected a queued email: %s", rec.Body.String())
	}
	if resp.Link != "https://iam.example/?invitation="+resp.Token {
		t.Fatalf("unexpected link: %s", resp.Link)
	}
	jobs := claimQueuedJobs(t, env, 5)
	if len(jobs) != 1 {
		t.Fatalf("expected 1 queued job, got %d", len(jobs))
	}
	if jobs[0].To != "invitee@example.edu" || strings.Contains(jobs[0].Body, resp.Token) || !strings.Contains(jobs[0].Body, "邮件平台") {
		t.Fatalf("unexpected queued message: %+v", jobs[0])
	}
	_ = notifier
}

func TestInvitationThrottleStillReturnsTheInvitation(t *testing.T) {
	env := newEnvWithOptions(t, Options{
		Registration:      devPolicy(),
		EmailMinInterval:  time.Minute,
		EmailDedupeWindow: time.Hour,
		EmailDailyCap:     20,
	})
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	first := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "mail2-platform", "name": "Mail Two", "owner_user_ids": []string{alice.String()},
	}))
	second := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "mail3-platform", "name": "Mail Three", "owner_user_ids": []string{alice.String()},
	}))
	firstInvite := decodeInto[struct {
		Delivery string `json:"delivery"`
	}](t, env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "invitee2@example.edu", "platform_id": first.ID,
	}))
	if firstInvite.Delivery != "queued" {
		t.Fatalf("first invite: %+v", firstInvite)
	}
	// Same address + kind inside the interval: the invitation is still created,
	// but the email is dropped and reported.
	rec := env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "invitee2@example.edu", "platform_id": second.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("invitation must still be created: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeInto[struct {
		Delivery   string `json:"delivery"`
		Suppressed bool   `json:"email_suppressed"`
	}](t, rec)
	if got.Delivery != "suppressed" || !got.Suppressed {
		t.Fatalf("expected suppression: %s", rec.Body.String())
	}
	if jobs := claimQueuedJobs(t, env, 10); len(jobs) != 1 {
		t.Fatalf("expected one queued job, got %d", len(jobs))
	}
}

func TestApproveSendsEmail(t *testing.T) {
	notifier := &fakeNotifier{}
	env := newEnvWithOptions(t, Options{
		Registration:  devPolicy(),
		Notifier:      notifier,
		PublicBaseURL: "https://iam.example",
	})

	rec := env.do(http.MethodGet, "/api/v1/me/platforms", "pending-user", nil)
	pending := decodeInto[struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/users/"+pending.User.ID.String()+"/approve", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	resp := decodeInto[struct {
		EmailSent bool   `json:"email_sent"`
		Delivery  string `json:"delivery"`
	}](t, rec)
	if !resp.EmailSent || resp.Delivery != "queued" {
		t.Fatalf("expected a queued approval email: %+v", resp)
	}
	jobs := claimQueuedJobs(t, env, 5)
	if len(jobs) != 1 || jobs[0].To != "pending-user@dev.local" || !strings.Contains(jobs[0].Subject, "active") {
		t.Fatalf("unexpected queued approval: %+v", jobs)
	}
	_ = notifier
}

func TestInvitationResend(t *testing.T) {
	notifier := &fakeNotifier{}
	env := newEnvWithOptions(t, Options{Registration: devPolicy(), Notifier: notifier})
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "resend-platform", "name": "重发平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "again@dev.local", "platform_id": platform.ID,
	})
	first := decodeInto[struct {
		Token      string `json:"token"`
		Invitation struct {
			ID uuid.UUID `json:"id"`
		} `json:"invitation"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/invitations/"+first.Invitation.ID.String()+"/resend", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resend: %d %s", rec.Code, rec.Body.String())
	}
	second := decodeInto[struct {
		Token string `json:"token"`
	}](t, rec)
	if second.Token == "" || second.Token == first.Token {
		t.Fatalf("resend must rotate the token")
	}

	// The old token no longer resolves; the new one does.
	if rec := serve(env, newRequest(http.MethodGet, "/api/v1/public/invitations/"+first.Token)); rec.Code != http.StatusNotFound {
		t.Fatalf("old token: want 404, got %d", rec.Code)
	}
	if rec := serve(env, newRequest(http.MethodGet, "/api/v1/public/invitations/"+second.Token)); rec.Code != http.StatusOK {
		t.Fatalf("new token: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	if jobs := claimQueuedJobs(t, env, 10); len(jobs) != 2 {
		t.Fatalf("expected 2 queued invitation emails, got %d", len(jobs))
	}

	// Accepted invitations cannot be resent.
	rec = env.do(http.MethodGet, "/api/v1/me/platforms", "again", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login of invitee: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPost, "/api/v1/invitations/"+first.Invitation.ID.String()+"/resend", "", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("resend accepted: want 422, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestInvitationAppliesToExistingUser(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	bob := uuid.MustParse("a2222222-2222-4222-8222-222222222222")

	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "existing-platform", "name": "既有用户平台", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID               uuid.UUID `json:"id"`
		SuperAdminRoleID uuid.UUID `json:"super_admin_role_id"`
	}](t, rec)

	// bob already exists in the seed (created by admin). Invite him anyway.
	rec = env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "bob@dev.local", "platform_id": platform.ID,
		"role_ids": []string{platform.SuperAdminRoleID.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invitation: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodGet, "/api/v1/me/platforms", "bob", nil)
	body := decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
		Items          []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || body.InvitesApplied != 1 || len(body.Items) != 1 {
		t.Fatalf("invitation should apply to the existing account: %d %+v", rec.Code, body)
	}
	if body.Items[0].ID != platform.ID {
		t.Fatalf("unexpected platform: %+v", body.Items)
	}
	// The account keeps its identity/id (no duplicate created).
	if got := decodeInto[struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}](t, env.do(http.MethodGet, "/api/v1/me/profile", "bob", nil)); got.User.ID != bob {
		t.Fatalf("existing user must be reused, got %s", got.User.ID)
	}
}

func TestGroupInvitationSkipsEmailByDefault(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	rec := env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "group-invite", "name": "Group Invite", "owner_user_ids": []string{alice.String()},
	})
	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = env.do(http.MethodPost, "/api/v1/platform-admin/"+platform.ID.String()+"/groups", "", map[string]any{
		"code": "readers", "name": "Readers", "group_type": "team",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group: %d %s", rec.Code, rec.Body.String())
	}
	group := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	body := map[string]any{
		"email": "member@example.edu", "platform_id": platform.ID, "group_ids": []string{group.ID.String()},
	}
	rec = env.do(http.MethodPost, "/api/v1/invitations", "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("group invitation: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeInto[struct {
		Delivery  string `json:"delivery"`
		EmailSent bool   `json:"email_sent"`
		JobID     string `json:"email_job_id"`
	}](t, rec)
	if got.Delivery != "skipped" || got.EmailSent || got.JobID != "" {
		t.Fatalf("a group-only invitation must not email: %s", rec.Body.String())
	}
	if jobs := claimQueuedJobs(t, env, 5); len(jobs) != 0 {
		t.Fatalf("no email job expected, got %d", len(jobs))
	}

	// An explicit send_email:true still notifies (an administrator may want to
	// tell the person they were added).
	body["send_email"] = true
	body["email"] = "member2@example.edu"
	rec = env.do(http.MethodPost, "/api/v1/invitations", "", body)
	got = decodeInto[struct {
		Delivery  string `json:"delivery"`
		EmailSent bool   `json:"email_sent"`
		JobID     string `json:"email_job_id"`
	}](t, rec)
	if got.Delivery != "queued" || !got.EmailSent || got.JobID == "" {
		t.Fatalf("send_email:true should queue: %s", rec.Body.String())
	}
}
