package store

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func auditDetailJSON(t *testing.T, action string, subjectID uuid.UUID) string {
	t.Helper()
	var raw string
	if err := testStore.pool.QueryRow(context.Background(),
		`SELECT detail::text FROM iam.iam_audit_log WHERE action=$1 AND subject_id=$2 ORDER BY id DESC LIMIT 1`,
		action, subjectID).Scan(&raw); err != nil {
		t.Fatalf("read %s audit row: %v", action, err)
	}
	return raw
}

// Every event about a platform-scoped object must carry detail.platform_id; the
// console's platform audit view filters on that key alone.
func TestDeleteGroupCascadeAuditCarriesPlatformID(t *testing.T) {
	ctx := context.Background()
	p := sweepPlatform(t, "sweepaud")
	g, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "sweepaud-" + uuid.NewString()[:8], Name: "audit group", GroupType: "PLATFORM", PlatformID: &p.ID,
	}, "test")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	u := sweepUser(t, "sweepaud")
	if _, err := testStore.AddGroupMember(ctx, g.ID, u.ID, nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if err := testStore.DeleteGroup(ctx, g.ID, "test"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	detail := auditDetailJSON(t, "GROUP_MEMBER_REMOVED", g.ID)
	if !strings.Contains(detail, p.ID.String()) {
		t.Fatalf("GROUP_MEMBER_REMOVED detail lost platform_id: %s", detail)
	}
}

func TestJoinCodeAuditScopedAndSecretFree(t *testing.T) {
	ctx := context.Background()
	p := sweepPlatform(t, "sweepjc")
	code := "SWEEPJOIN90ABCD"
	out, err := testStore.CreateJoinCode(ctx, p.ID, CreateJoinCodeInput{Name: "sweep code", Code: code}, "test")
	if err != nil {
		t.Fatalf("create join code: %v", err)
	}
	created := auditDetailJSON(t, "JOIN_CODE_CREATED", p.ID)
	if !strings.Contains(created, p.ID.String()) {
		t.Fatalf("JOIN_CODE_CREATED detail lost platform_id: %s", created)
	}
	if strings.Contains(created, code) {
		t.Fatalf("JOIN_CODE_CREATED detail stores the code verbatim: %s", created)
	}
	if !strings.Contains(created, "code_fingerprint") {
		t.Fatalf("JOIN_CODE_CREATED detail should carry a code fingerprint: %s", created)
	}
	if err := testStore.DisableJoinCode(ctx, out.ID, "test"); err != nil {
		t.Fatalf("disable join code: %v", err)
	}
	disabled := auditDetailJSON(t, "JOIN_CODE_DISABLED", out.ID)
	if !strings.Contains(disabled, p.ID.String()) {
		t.Fatalf("JOIN_CODE_DISABLED detail lost platform_id: %s", disabled)
	}
	if strings.Contains(disabled, code) {
		t.Fatalf("JOIN_CODE_DISABLED detail stores the code verbatim: %s", disabled)
	}
}

// Registration audit rows identify a person without persisting the mailbox.
func TestProvisionAuditMasksRecipientEmail(t *testing.T) {
	ctx := context.Background()
	subject := uuid.NewString()
	res, err := testStore.ProvisionUser(ctx, OIDCClaims{
		Issuer: "https://issuer.example", Subject: subject, Username: "sweepmask-" + subject[:6],
		DisplayName: "Sweep Mask", Email: "sweepmask@example.edu", EmailVerified: true,
	}, ProvisionPolicy{Mode: "open", LinkByVerifiedEmail: true})
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	detail := auditDetailJSON(t, "USER_PROVISIONED", res.User.ID)
	if strings.Contains(detail, "sweepmask@example.edu") {
		t.Fatalf("USER_PROVISIONED stores the raw email: %s", detail)
	}
	if !strings.Contains(detail, "s***@example.edu") {
		t.Fatalf("USER_PROVISIONED should keep the masked email: %s", detail)
	}
}
