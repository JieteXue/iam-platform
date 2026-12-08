package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Invitation lifecycle: revoke, resend (token rotation), replay and the
// email-mismatch path. The dev harness has no SMTP provider configured, so
// creating an invitation never sends mail; only the database and audit trail
// matter here.

const (
	inviteProjectPlatform  = "22222222-2222-4222-8222-000000000003"
	inviteTeachingPlatform = "22222222-2222-4222-8222-000000000001"
	// viewer role on the seeded project platform.
	inviteProjectViewerRole = "c3030303-0000-4000-8000-000000000001"
)

type invitationCreatedBody struct {
	Invitation struct {
		ID        uuid.UUID `json:"id"`
		Email     string    `json:"email"`
		Status    string    `json:"status"`
		ExpiresAt time.Time `json:"expires_at"`
	} `json:"invitation"`
	Token string `json:"token"`
	Link  string `json:"link"`
}

func mustCreateInvitation(t *testing.T, e *platformAdminEnv, email, platformID string, hours int, roleIDs ...string) invitationCreatedBody {
	t.Helper()
	body := map[string]any{"email": email, "platform_id": platformID, "expires_in_hours": hours}
	if len(roleIDs) > 0 {
		body["role_ids"] = roleIDs
	}
	rec := e.do(http.MethodPost, "/api/v1/invitations", "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invitation: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[invitationCreatedBody](t, rec)
}

// previewInvitationStatus is the public, unauthenticated preview endpoint.
func previewInvitationStatus(t *testing.T, e *platformAdminEnv, token string) (int, string) {
	t.Helper()
	rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/"+token))
	if rec.Code != http.StatusOK {
		return rec.Code, ""
	}
	var body struct {
		Status string `json:"status"`
		Email  string `json:"email"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode preview: %s", rec.Body.String())
	}
	return rec.Code, body.Status
}

func auditCount(t *testing.T, e *platformAdminEnv, action string) int {
	t.Helper()
	rec := e.do(http.MethodGet, "/api/v1/audit-logs?limit=200&action="+action, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit logs: %d %s", rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		Total int `json:"total"`
	}](t, rec).Total
}

func mustListInvitations(t *testing.T, e *platformAdminEnv) []model.Invitation {
	t.Helper()
	items, err := e.st.ListInvitations(t.Context(), nil)
	if err != nil {
		t.Fatalf("list invitations: %v", err)
	}
	return items
}

// invitationByID reads an invitation through the store API (the store exposes
// no raw row helpers to API tests).
func invitationByID(t *testing.T, e *platformAdminEnv, id uuid.UUID) model.Invitation {
	t.Helper()
	items, err := e.st.ListInvitations(t.Context(), nil)
	if err != nil {
		t.Fatalf("list invitations: %v", err)
	}
	for _, inv := range items {
		if inv.ID == id {
			return inv
		}
	}
	t.Fatalf("invitation %s not found", id)
	return model.Invitation{}
}

func TestInvitationLifecycleRevoke(t *testing.T) {
	e := newEnvWithPolicy(t, devPolicy())
	inv := mustCreateInvitation(t, e, "revoke@dev.local", inviteProjectPlatform, 1)

	if code, status := previewInvitationStatus(t, e, inv.Token); code != http.StatusOK || status != "pending" {
		t.Fatalf("preview before revoke: %d %q", code, status)
	}

	rec := e.do(http.MethodDelete, "/api/v1/invitations/"+inv.Invitation.ID.String(), "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body.String())
	}

	// The token row is kept for audit, but the link must stop resolving: it
	// would otherwise keep revealing the masked address, platform and counts.
	if code, _ := previewInvitationStatus(t, e, inv.Token); code != http.StatusNotFound {
		t.Fatalf("preview after revoke: want 404, got %d", code)
	}

	if rec := e.do(http.MethodDelete, "/api/v1/invitations/"+inv.Invitation.ID.String(), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("second revoke must be 404, got %d %s", rec.Code, rec.Body.String())
	}

	if n := auditCount(t, e, "INVITATION_REVOKED"); n < 1 {
		t.Fatalf("revoke must be audited, INVITATION_REVOKED count=%d", n)
	}

	// A revoked invitation must not activate the invited address on login.
	rec = e.do(http.MethodGet, "/api/v1/me/platforms", "revoke", nil)
	body := decodeInto[struct {
		Status         string `json:"status"`
		InvitesApplied int    `json:"invites_applied"`
		Items          []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || body.Status != "pending" || body.InvitesApplied != 0 || len(body.Items) != 0 {
		t.Fatalf("revoked invitation must not grant access: %d %+v", rec.Code, body)
	}

	// Ordinary users may not revoke: the global surface rejects them.
	if rec := e.do(http.MethodDelete, "/api/v1/invitations/"+inv.Invitation.ID.String(), "carol", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary user revoke must be 403, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestInvitationLifecycleResend(t *testing.T) {
	e := newEnvWithPolicy(t, devPolicy())
	inv := mustCreateInvitation(t, e, "resend@dev.local", inviteProjectPlatform, 1)
	originalExpiry := inv.Invitation.ExpiresAt

	rec := e.do(http.MethodPost, "/api/v1/invitations/"+inv.Invitation.ID.String()+"/resend", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resend: %d %s", rec.Code, rec.Body.String())
	}
	resent := decodeInto[invitationCreatedBody](t, rec)
	if resent.Token == inv.Token || resent.Token == "" {
		t.Fatalf("resend must rotate the token: old=%q new=%q", inv.Token, resent.Token)
	}
	if !resent.Invitation.ExpiresAt.After(originalExpiry.Add(24 * time.Hour)) {
		t.Fatalf("resend must extend validity (7d default): old=%s new=%s", originalExpiry, resent.Invitation.ExpiresAt)
	}

	if code, _ := previewInvitationStatus(t, e, inv.Token); code != http.StatusNotFound {
		t.Fatalf("old token must stop resolving after resend, got %d", code)
	}
	if code, status := previewInvitationStatus(t, e, resent.Token); code != http.StatusOK || status != "pending" {
		t.Fatalf("new token preview: %d %q", code, status)
	}

	if n := auditCount(t, e, "INVITATION_RESENT"); n < 1 {
		t.Fatalf("resend must be audited, INVITATION_RESENT count=%d", n)
	}

	// Only pending invitations may be resent.
	if rec := e.do(http.MethodDelete, "/api/v1/invitations/"+inv.Invitation.ID.String(), "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke before resend: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/invitations/"+inv.Invitation.ID.String()+"/resend", "", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("resend of revoked invitation must be 422, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, "/api/v1/invitations/"+uuid.NewString()+"/resend", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("resend of unknown invitation must be 404, got %d %s", rec.Code, rec.Body.String())
	}

	// An ordinary user cannot resend either.
	if rec := e.do(http.MethodPost, "/api/v1/invitations/"+inv.Invitation.ID.String()+"/resend", "carol", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary user resend must be 403, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestInvitationLifecycleReplay(t *testing.T) {
	e := newEnvWithPolicy(t, devPolicy())
	inv := mustCreateInvitation(t, e, "replay@dev.local", inviteProjectPlatform, 24, inviteProjectViewerRole)

	// The link is not a bearer credential: a different identity that presents
	// the token in its URL gets nothing, because grants are matched by email.
	rec := e.do(http.MethodGet, "/api/v1/me/profile", "attacker", nil)
	attacker := decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
		User           struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		} `json:"user"`
	}](t, rec)
	if rec.Code != http.StatusOK || attacker.InvitesApplied != 0 {
		t.Fatalf("non-invited identity must not consume the invitation: %d %+v", rec.Code, attacker)
	}
	if attacker.User.Status != "pending" {
		t.Fatalf("uninvited first login should stay pending: %+v", attacker)
	}
	if got := invitationByID(t, e, inv.Invitation.ID); got.Status != "pending" || got.AcceptedUserID != nil {
		t.Fatalf("invitation must stay pending after an unrelated login: %+v", got)
	}
	attackerRoles, err := e.st.UserPlatformRoles(t.Context(), attacker.User.ID)
	if err != nil {
		t.Fatalf("attacker roles: %v", err)
	}
	if len(attackerRoles) != 0 {
		t.Fatalf("attacker must not receive role bindings, got %+v", attackerRoles)
	}

	// The invited identity consumes it exactly once.
	rec = e.do(http.MethodGet, "/api/v1/me/platforms", "replay", nil)
	first := decodeInto[struct {
		Status         string `json:"status"`
		InvitesApplied int    `json:"invites_applied"`
		User           struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}](t, rec)
	if rec.Code != http.StatusOK || first.Status != "active" || first.InvitesApplied != 1 {
		t.Fatalf("invited first login: %d %+v", rec.Code, first)
	}
	rec = e.do(http.MethodGet, "/api/v1/me/profile", "replay", nil)
	if got := decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
	}](t, rec); got.InvitesApplied != 0 {
		t.Fatalf("invitation must be single-use: %+v", got)
	}

	accepted := invitationByID(t, e, inv.Invitation.ID)
	if accepted.Status != "accepted" || accepted.AcceptedUserID == nil || *accepted.AcceptedUserID != first.User.ID {
		t.Fatalf("invitation should be accepted by the invited user: %+v", accepted)
	}

	// Replaying the same token again (public preview) changes nothing.
	if code, got := previewInvitationStatus(t, e, inv.Token); code != http.StatusNotFound {
		t.Fatalf("preview after acceptance: %d %q", code, got)
	}
	var acceptedCount int
	for _, it := range mustListInvitations(t, e) {
		if it.Email == "replay@dev.local" && it.Status == "accepted" {
			acceptedCount++
		}
	}
	if acceptedCount != 1 {
		t.Fatalf("exactly one accepted invitation expected, got %d", acceptedCount)
	}
}

func TestInvitationLifecycleEmailMismatch(t *testing.T) {
	e := newEnvWithPolicy(t, devPolicy())
	inv := mustCreateInvitation(t, e, "owner@dev.local", inviteTeachingPlatform, 1)
	_ = inv

	// A different address logs in first: it gets its own pending account and
	// must not pick up the invitation.
	rec := e.do(http.MethodGet, "/api/v1/me/platforms", "intruder", nil)
	other := decodeInto[struct {
		Status         string `json:"status"`
		InvitesApplied int    `json:"invites_applied"`
		Items          []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || other.InvitesApplied != 0 || len(other.Items) != 0 {
		t.Fatalf("mismatched email must not receive the invitation: %d %+v", rec.Code, other)
	}
	if got := invitationByID(t, e, inv.Invitation.ID); got.Status != "pending" || got.AcceptedUserID != nil {
		t.Fatalf("invitation must stay pending for the invited address: %+v", got)
	}
	t.Logf("FINDING[P3]: the public preview of an invitation is address-agnostic: anyone holding the link sees status/masked email/platform but gets no indication that only owner@dev.local can use it, and login by another address silently leaves the invitation pending (applyInvitations matches lower(email), store/provisioning.go:506). Impact: UX confusion for forwarded links, not a privilege leak. Suggestion: keep as is (safe) and let the preview page state that the invitation is bound to the masked address.")

	// The invited address then consumes it.
	rec = e.do(http.MethodGet, "/api/v1/me/platforms", "owner", nil)
	if got := decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
	}](t, rec); rec.Code != http.StatusOK || got.InvitesApplied != 1 {
		t.Fatalf("invited address should consume the invitation: %d %+v", rec.Code, got)
	}

	// Expiry: an expired invitation neither previews as pending nor applies,
	// and the row stays 'pending' in the database.
	expired := mustCreateInvitation(t, e, "late@dev.local", inviteTeachingPlatform, 1)
	if err := e.st.Exec(t.Context(), `UPDATE iam.iam_invitation SET expires_at=now()-interval '1 hour' WHERE id='`+expired.Invitation.ID.String()+`'`); err != nil {
		t.Fatalf("expire invitation: %v", err)
	}
	if code, status := previewInvitationStatus(t, e, expired.Token); code != http.StatusOK || status != "expired" {
		t.Fatalf("expired preview: %d %q", code, status)
	}
	rec = e.do(http.MethodGet, "/api/v1/me/platforms", "late", nil)
	if got := decodeInto[struct {
		InvitesApplied int `json:"invites_applied"`
	}](t, rec); rec.Code != http.StatusOK || got.InvitesApplied != 0 {
		t.Fatalf("expired invitation must not apply: %d %+v", rec.Code, got)
	}
	if got := invitationByID(t, e, expired.Invitation.ID); got.Status == "pending" && got.ExpiresAt.Before(time.Now()) {
		t.Logf("FINDING[P3]: expired invitations are never transitioned to status='expired' (the row stays 'pending' with a past expires_at; only the public preview derives 'expired'). Impact: the admin list shows long-dead invitations as pending forever. Suggestion: derive status at read time in ListInvitations or add a periodic sweep.")
	}
}

func TestInvitationLifecyclePlatformScope(t *testing.T) {
	e := newEnvWithPolicy(t, devPolicy())

	// Make alice the super administrator (owner) of a fresh platform.
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "invite-scope", "name": "Invite scope",
		"owner_user_ids": []string{"a1111111-1111-4111-8111-111111111111"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	alpha := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)

	foreign := mustCreateInvitation(t, e, "foreign@dev.local", inviteProjectPlatform, 24)

	// Alice's platform admin surface may not touch another platform's invitation.
	base := "/api/v1/platform-admin/" + alpha.ID.String() + "/invitations/" + foreign.Invitation.ID.String()
	if rec := e.do(http.MethodDelete, base, "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-platform revoke must be 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, base+"/resend", "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-platform resend must be 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Its own platform's invitation is manageable.
	own := mustCreateInvitation(t, e, "own@dev.local", alpha.ID.String(), 24)
	ownBase := "/api/v1/platform-admin/" + alpha.ID.String() + "/invitations/" + own.Invitation.ID.String()
	if rec := e.do(http.MethodPost, ownBase+"/resend", "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("own resend: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodDelete, ownBase, "alice", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("own revoke: %d %s", rec.Code, rec.Body.String())
	}
}
