package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/mailer"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/onboarding"
	"github.com/JieteXue/iam-platform/internal/store"
)

// approveUser lets a global administrator activate a self-registered account.
func (s *Server) approveUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	out, err := s.store.ApproveUser(r.Context(), id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	resp := s.emailResult(r.Context(), nil, out.Email, notify.AccountApprovedEmail(out.Username, s.loginURL()), "USER", out.ID)
	resp["user"] = out
	writeJSON(w, http.StatusOK, resp)
}

// --- invitations -----------------------------------------------------------

type invitationRequest struct {
	Email          string      `json:"email"`
	PlatformID     uuid.UUID   `json:"platform_id"`
	GroupIDs       []uuid.UUID `json:"group_ids"`
	RoleIDs        []uuid.UUID `json:"role_ids"`
	ExpiresInHours int         `json:"expires_in_hours"`
	// SendEmail controls the notification. Omitted means "only platform-wide
	// invitations email the person": a pure group membership is added on the
	// next sign-in and does not need an inbox message.
	SendEmail *bool `json:"send_email,omitempty"`
}

func (in invitationRequest) toInput() model.CreateInvitationInput {
	ttl := time.Duration(in.ExpiresInHours) * time.Hour
	return model.CreateInvitationInput{
		Email: in.Email, PlatformID: in.PlatformID, GroupIDs: in.GroupIDs,
		RoleIDs: in.RoleIDs, ExpiresIn: ttl,
	}
}

func (s *Server) createInvitation(w http.ResponseWriter, r *http.Request) {
	var in invitationRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	s.writeInvitation(w, r, in.toInput(), in.SendEmail)
}

func (s *Server) createPlatformInvitation(w http.ResponseWriter, r *http.Request) {
	var in invitationRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	platformID := platformIDFromPath(r)
	input := in.toInput()
	input.PlatformID = platformID
	if !s.mayGrantSuperAdmin(w, r, platformID, input.RoleIDs) {
		return
	}
	s.writeInvitation(w, r, input, in.SendEmail)
}

// mayGrantSuperAdmin guards every path that can hand out the platform's
// super-admin role: only the primary administrator (or a global administrator)
// may do that, otherwise an appointed administrator could mint a peer.
func (s *Server) mayGrantSuperAdmin(w http.ResponseWriter, r *http.Request, platformID uuid.UUID, roleIDs []uuid.UUID) bool {
	if len(roleIDs) == 0 || authn.IdentityFrom(r.Context()).GlobalAdmin {
		return true
	}
	grantSuper := false
	for _, roleID := range roleIDs {
		role, err := s.store.GetRole(r.Context(), roleID)
		if err != nil || role.PlatformID != platformID {
			continue // the store rejects foreign roles anyway
		}
		if role.IsSuperAdmin {
			grantSuper = true
			break
		}
	}
	if !grantSuper {
		return true
	}
	_, ok := s.requirePrimaryOwner(w, r, platformID)
	return ok
}

func (s *Server) writeInvitation(w http.ResponseWriter, r *http.Request, input model.CreateInvitationInput, send *bool) {
	res, err := s.inviter.Create(r.Context(), authn.Actor(r.Context()), input, send)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, invitationPayload(res))
}

// invitationPayload turns the onboarding result into the wire shape. The
// delivery block is shared with approvals and join-registration notices.
func invitationPayload(res onboarding.Result) map[string]any {
	resp := map[string]any{
		"invitation": res.Invitation,
		"token":      res.Token,
		"link":       res.Link,
		"email_sent": false,
	}
	if !res.Sent {
		resp["delivery"] = "skipped"
		return resp
	}
	for key, value := range deliveryFields(res.Delivery) {
		resp[key] = value
	}
	return resp
}

func (s *Server) resendInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.resendInvitationByID(w, r, id)
}

func (s *Server) resendPlatformInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "invitationId")
	if !ok {
		return
	}
	items, err := s.store.ListInvitations(r.Context(), ptrUUID(platformIDFromPath(r)))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, inv := range items {
		if inv.ID == id {
			s.resendInvitationByID(w, r, id)
			return
		}
	}
	writeError(w, http.StatusForbidden, "forbidden", "invitation does not belong to this platform")
}

func (s *Server) resendInvitationByID(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	actor := authn.Actor(r.Context())
	inv, token, err := s.store.RotateInvitationToken(r.Context(), id, 0, actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, invitationPayload(s.inviter.Resend(r.Context(), actor, inv, token)))
}

// loginURL is where a newly approved user should sign in.
func (s *Server) loginURL() string {
	if s.publicBaseURL == "" {
		return "/"
	}
	return s.publicBaseURL + "/"
}

// accountURL is the Keycloak account console, where a user can fix a profile
// that is missing a real name or a student/staff ID.
func (s *Server) accountURL() string {
	base, realm := splitIssuer(s.oidcIssuer)
	if base == "" || realm == "" {
		return ""
	}
	return base + "/realms/" + realm + "/account"
}

// emailResult reserves the per-recipient budget and enqueues one message. The
// response carries a stable delivery state:
//
//	queued     — accepted by the durable queue (email_sent kept for legacy clients)
//	suppressed — dropped by the throttle before it was queued
//	failed     — the queue refused the row; email_error explains why
func (s *Server) emailResult(ctx context.Context, platformID *uuid.UUID, to string, msg notify.Message, targetType string, targetID uuid.UUID) map[string]any {
	return s.emailResultForce(ctx, platformID, to, msg, targetType, targetID, false)
}

// emailResultForce is emailResult with an explicit resend: an administrator
// pressing "resend" bypasses the per-kind interval and dedupe window, but the
// daily cap still applies.
func (s *Server) emailResultForce(ctx context.Context, platformID *uuid.UUID, to string, msg notify.Message, targetType string, targetID uuid.UUID, force bool) map[string]any {
	out := map[string]any{"email_sent": false, "delivery": "failed"}
	if strings.TrimSpace(to) == "" {
		return out
	}
	for key, value := range deliveryFields(s.mailer.Send(ctx, authn.Actor(ctx), platformID, to, msg, targetType, targetID, force)) {
		out[key] = value
	}
	return out
}

// deliveryFields is the wire mapping of mailer.Delivery, shared by every caller
// that reports an email outcome.
func deliveryFields(d mailer.Delivery) map[string]any {
	out := map[string]any{"email_sent": false, "delivery": "failed"}
	switch d.State {
	case mailer.Queued:
		out["email_job_id"] = d.JobID
		out["delivery"] = "queued"
		// Deprecated: callers used to read email_sent as "SMTP accepted it".
		// It now means "accepted by the durable queue".
		out["email_sent"] = true
	case mailer.Suppressed:
		out["email_suppressed"] = true
		out["delivery"] = "suppressed"
	case mailer.Failed:
		if d.Err != nil {
			out["email_error"] = d.Err.Error()
		}
	}
	return out
}

func (s *Server) listInvitations(w http.ResponseWriter, r *http.Request) {
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	items, err := s.store.ListInvitations(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) listPlatformInvitations(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	items, err := s.store.ListInvitations(r.Context(), &platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.revokeInvitationByID(w, r, id)
}

func (s *Server) revokePlatformInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "invitationId")
	if !ok {
		return
	}
	// Platform admins may only revoke invitations of their own platform.
	items, err := s.store.ListInvitations(r.Context(), ptrUUID(platformIDFromPath(r)))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found := false
	for _, inv := range items {
		if inv.ID == id {
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusForbidden, "forbidden", "invitation does not belong to this platform")
		return
	}
	s.revokeInvitationByID(w, r, id)
}

func (s *Server) revokeInvitationByID(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := s.store.RevokeInvitation(r.Context(), id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func maskEmail(email string) string {
	at := strings.Index(email, "@")
	if at <= 0 {
		return "***"
	}
	local := email[:at]
	if len(local) <= 2 {
		return local[:1] + "***" + email[at:]
	}
	return local[:2] + "***" + email[at:]
}

// previewInvitation is public: it lets the registration page show who was
// invited without revealing the full address.
func (s *Server) previewInvitation(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(chi.URLParam(r, "token"))
	inv, err := s.store.GetInvitationByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			metrics.ObservePublicProbe("invitations", "not_found")
		} else {
			metrics.ObservePublicProbe("invitations", "error")
		}
		writeError(w, http.StatusNotFound, "not_found", "invitation not found")
		return
	}
	// A revoked or already-accepted link must not keep answering: the token is
	// still in someone's inbox and the preview leaks the platform and counts.
	if inv.Status == "revoked" || inv.Status == "accepted" {
		metrics.ObservePublicProbe("invitations", "not_found")
		writeError(w, http.StatusNotFound, "not_found", "invitation not found")
		return
	}
	metrics.ObservePublicProbe("invitations", "found")
	status := inv.Status
	platform, _ := s.store.GetPlatform(r.Context(), inv.PlatformID)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      status,
		"email":       maskEmail(inv.Email),
		"platform":    map[string]string{"code": platform.Code, "name": platform.Name},
		"expires_at":  inv.ExpiresAt,
		"role_count":  len(inv.RoleIDs),
		"group_count": len(inv.GroupIDs),
	})
}

// --- self-service views ----------------------------------------------------
