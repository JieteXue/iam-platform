package store

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// auditDetailsByAction loads every audit detail written for one subject, keyed
// by action, so PII assertions can look at the whole trail at once.
func auditDetailsByAction(t *testing.T, subjectID uuid.UUID) map[string]string {
	t.Helper()
	rows, err := testStore.pool.Query(context.Background(),
		`SELECT action, detail::text FROM iam.iam_audit_log WHERE subject_id=$1 ORDER BY id`, subjectID)
	if err != nil {
		t.Fatalf("load audit rows: %v", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var action, detail string
		if err := rows.Scan(&action, &detail); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		if prev, ok := out[action]; ok {
			out[action] = prev + "\n" + detail
		} else {
			out[action] = detail
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("audit rows: %v", err)
	}
	return out
}

func assertNoPlaintext(t *testing.T, action, detail string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		if strings.Contains(detail, secret) {
			t.Errorf("%s detail leaks %q: %s", action, secret, detail)
		}
	}
}

// TestAuditPIIMasked: every audit path that knows a personal address must store
// it masked, and no credential (invitation token, PAT secret, SMTP password)
// may reach the audit trail.
func TestAuditPIIMasked(t *testing.T) {
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	issuer := "https://issuer.pii.test/realms/main"

	// 1. Self-registration -> USER_PROVISIONED + PROFILE_SYNCED_FROM_IDP.
	firstEmail := "pii-" + suffix + "@audit.example.edu"
	claims := OIDCClaims{
		Issuer: issuer, Subject: "sub-pii-" + suffix,
		Username: "pii" + suffix, Email: firstEmail, EmailVerified: true,
		DisplayName: "Pii Person", EmployeeID: "PII" + suffix,
	}
	res, err := testStore.ProvisionUser(ctx, claims, ProvisionPolicy{Mode: "open", RequireEmployeeID: true})
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if !res.Created {
		t.Fatalf("expected a created account, got %+v", res)
	}
	userID := res.User.ID
	t.Cleanup(func() {
		c := context.Background()
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_audit_log WHERE subject_id=$1`, userID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_outbox_event WHERE subject_id=$1`, userID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_identity WHERE user_id=$1`, userID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_api_token WHERE user_id=$1`, userID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_user WHERE id=$1`, userID)
	})

	// A second sign-in with a changed verified address exercises the
	// PROFILE_SYNCED_FROM_IDP from/to diff.
	secondEmail := "pii-second-" + suffix + "@audit.example.edu"
	claims.Email = secondEmail
	if _, err := testStore.ProvisionUser(ctx, claims, ProvisionPolicy{Mode: "open", RequireEmployeeID: true}); err != nil {
		t.Fatalf("second provision: %v", err)
	}

	// 2. An existing account gains a new login identity -> IDENTITY_LINKED.
	linkedEmail := "pii-linked-" + suffix + "@audit.example.edu"
	linkedName := "pii-linked-" + suffix
	linked, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: linkedName, DisplayName: "Linked Person", Email: linkedEmail,
		EmployeeID: "PIID" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create linkable user: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_audit_log WHERE subject_id=$1`, linked.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_identity WHERE user_id=$1`, linked.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_user WHERE id=$1`, linked.ID)
	})
	linkClaims := OIDCClaims{
		Issuer: issuer, Subject: "sub-linked-" + suffix,
		Username: linkedName, Email: linkedEmail, EmailVerified: true,
		DisplayName: "Linked Person", EmployeeID: "PIID" + suffix,
	}
	if _, err := testStore.ProvisionUser(ctx, linkClaims, ProvisionPolicy{Mode: "open", LinkByUsername: true, RequireEmployeeID: true}); err != nil {
		t.Fatalf("link identity: %v", err)
	}

	// 3. Invitation, plus a PAT and an SMTP provider for the credential checks.
	platform, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "pii-" + suffix, Name: "PII " + suffix, OwnerUserIDs: []uuid.UUID{userID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_audit_log WHERE detail->>'platform_id'=$1`, platform.ID.String())
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_outbox_event WHERE platform_id=$1`, platform.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_notify_provider WHERE platform_id=$1`, platform.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_invitation WHERE platform_id=$1`, platform.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_platform WHERE id=$1`, platform.ID)
	})
	inviteEmail := "pii-invite-" + suffix + "@audit.example.edu"
	inv, inviteToken, err := testStore.CreateInvitation(ctx, model.CreateInvitationInput{Email: inviteEmail, PlatformID: platform.ID}, "test")
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}

	// 4. Join-code registration -> JOIN_REGISTRATION_CREATED must mask the
	// email and only reveal the last four characters of the code.
	joinCode := "PIITEST" + strings.ToUpper(suffix)
	jc, err := testStore.CreateJoinCode(ctx, platform.ID, CreateJoinCodeInput{Name: "pii-join-" + suffix, Code: joinCode}, "test")
	if err != nil {
		t.Fatalf("create join code: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_join_registration WHERE join_code_id=$1`, jc.ID)
		_, _ = testStore.pool.Exec(c, `DELETE FROM iam.iam_join_code WHERE id=$1`, jc.ID)
	})
	joinEmail := "pii-join-" + suffix + "@audit.example.edu"
	_, reg, err := testStore.RegisterWithJoinCode(ctx, joinCode, joinEmail, "Join Person")
	if err != nil {
		t.Fatalf("register with join code: %v", err)
	}

	_, patSecret, err := testStore.CreateAPIToken(ctx, userID, "pii-token", 0, nil, []string{"*"}, nil, "test")
	if err != nil {
		t.Fatalf("create PAT: %v", err)
	}

	smtpPassword := "smtp-pass-" + suffix
	provider, err := testStore.CreateNotifyProvider(ctx, CreateNotifyProviderInput{
		Name: "pii-smtp-" + suffix, Type: "smtp", PlatformID: &platform.ID,
		Config: NotifyProviderConfigInput{
			Host: "smtp.audit.example.edu", Port: 587, Username: "mailer",
			Password: smtpPassword, From: inviteEmail, TLS: "starttls",
		},
	}, "test")
	if err != nil {
		t.Fatalf("create notify provider: %v", err)
	}

	// --- assertions -------------------------------------------------------

	trail := auditDetailsByAction(t, userID)
	provisioned, ok := trail["USER_PROVISIONED"]
	if !ok {
		t.Fatalf("USER_PROVISIONED missing from %v", trail)
	}
	assertNoPlaintext(t, "USER_PROVISIONED", provisioned, firstEmail, secondEmail)
	if want := "p***@audit.example.edu"; !strings.Contains(provisioned, want) {
		t.Errorf("USER_PROVISIONED should record the masked address %q, got %s", want, provisioned)
	}

	synced, ok := trail["PROFILE_SYNCED_FROM_IDP"]
	if !ok {
		t.Fatalf("PROFILE_SYNCED_FROM_IDP missing (email change not recorded?): %v", trail)
	}
	assertNoPlaintext(t, "PROFILE_SYNCED_FROM_IDP", synced, firstEmail, secondEmail)
	if !strings.Contains(synced, "***@audit.example.edu") {
		t.Errorf("PROFILE_SYNCED_FROM_IDP should carry masked addresses, got %s", synced)
	}

	linkedTrail := auditDetailsByAction(t, linked.ID)
	identityLinked, ok := linkedTrail["IDENTITY_LINKED"]
	if !ok {
		t.Fatalf("IDENTITY_LINKED missing: %v", linkedTrail)
	}
	assertNoPlaintext(t, "IDENTITY_LINKED", identityLinked, linkedEmail)
	if !strings.Contains(identityLinked, "p***@audit.example.edu") && !strings.Contains(identityLinked, "l***@audit.example.edu") {
		t.Errorf("IDENTITY_LINKED should carry the masked address, got %s", identityLinked)
	}

	invTrail := auditDetailsByAction(t, inv.ID)
	created, ok := invTrail["INVITATION_CREATED"]
	if !ok {
		t.Fatalf("INVITATION_CREATED missing: %v", invTrail)
	}
	assertNoPlaintext(t, "INVITATION_CREATED", created, inviteEmail, inviteToken)

	regTrail := auditDetailsByAction(t, reg.ID)
	regCreated, ok := regTrail["JOIN_REGISTRATION_CREATED"]
	if !ok {
		t.Fatalf("JOIN_REGISTRATION_CREATED missing: %v", regTrail)
	}
	assertNoPlaintext(t, "JOIN_REGISTRATION_CREATED", regCreated, joinEmail, joinCode)
	if !strings.Contains(regCreated, "p***@audit.example.edu") {
		t.Errorf("JOIN_REGISTRATION_CREATED should carry the masked address, got %s", regCreated)
	}
	if hint := joinCode[len(joinCode)-4:]; !strings.Contains(regCreated, hint) {
		t.Errorf("JOIN_REGISTRATION_CREATED should keep the last four code characters %q, got %s", hint, regCreated)
	}

	// Credentials never land in detail rows, whichever subject they hang off.
	var leaks int
	for _, secret := range []string{inviteToken, patSecret, smtpPassword} {
		if err := testStore.pool.QueryRow(ctx,
			`SELECT count(*) FROM iam.iam_audit_log WHERE detail::text LIKE '%'||$1||'%'`, secret).Scan(&leaks); err != nil {
			t.Fatalf("scan credential leak: %v", err)
		}
		if leaks != 0 {
			t.Errorf("audit detail contains a plaintext credential %q in %d row(s)", secret, leaks)
		}
	}

	// The SMTP provider audit only says a password is set.
	providerTrail := auditDetailsByAction(t, provider.ID)
	providerCreated, ok := providerTrail["NOTIFY_PROVIDER_CREATED"]
	if !ok {
		t.Fatalf("NOTIFY_PROVIDER_CREATED missing: %v", providerTrail)
	}
	assertNoPlaintext(t, "NOTIFY_PROVIDER_CREATED", providerCreated, smtpPassword, inviteEmail)
	if !strings.Contains(providerCreated, `"password_set"`) {
		t.Errorf("NOTIFY_PROVIDER_CREATED should record password_set, got %s", providerCreated)
	}

	// The PAT audit carries the id/name, never the secret.
	patTrail := auditDetailsByAction(t, userID)
	patCreated, ok := patTrail["API_TOKEN_CREATED"]
	if !ok {
		t.Fatalf("API_TOKEN_CREATED missing: %v", patTrail)
	}
	assertNoPlaintext(t, "API_TOKEN_CREATED", patCreated, patSecret, "iam_pat_")
}
