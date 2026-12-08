// Package onboarding owns the invitation lifecycle: creating a pending
// invitation, deciding whether the invitee is emailed, rendering that message
// and handing it to the mailer. Handlers only decode requests and shape the
// response.
package onboarding

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/mailer"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/notify"
)

// Store is the persistence slice the inviter needs.
type Store interface {
	CreateInvitation(ctx context.Context, in model.CreateInvitationInput, actor string) (model.Invitation, string, error)
	RotateInvitationToken(ctx context.Context, id uuid.UUID, ttl time.Duration, actor string) (model.Invitation, string, error)
	GetPlatform(ctx context.Context, id uuid.UUID) (model.Platform, error)
}

// Sender is the mailer contract (mailer.Dispatcher satisfies it).
type Sender interface {
	Send(ctx context.Context, actor string, platformID *uuid.UUID, to string, msg notify.Message, targetType string, targetID uuid.UUID, force bool) mailer.Delivery
}

// Result is everything a caller renders: the stored invitation, its one-time
// token, the manual link, and the delivery state of the notification.
type Result struct {
	Invitation model.Invitation
	Token      string
	Link       string
	Delivery   mailer.Delivery
	Sent       bool
}

type Inviter struct {
	store   Store
	mail    Sender
	baseURL string // absolute origin, may be empty in tests
}

func NewInviter(st Store, mail Sender, publicBaseURL string) *Inviter {
	return &Inviter{store: st, mail: mail, baseURL: strings.TrimRight(publicBaseURL, "/")}
}

// Link is the manual invitation link an administrator can copy when the inbox
// was skipped.
func (i *Inviter) Link(token string) string {
	path := "/?invitation=" + token
	if i.baseURL == "" {
		return path
	}
	return i.baseURL + path
}

// SendsEmail decides whether an invitation notifies the address. Platform-wide
// invitations email by default; a pure group membership does not, because the
// person is added on their next sign-in. Callers can force either way.
func SendsEmail(inv model.Invitation, send *bool) bool {
	if send != nil {
		return *send
	}
	// Only a pure group membership is silent; anything that carries a role (or
	// nothing at all) is a platform grant the person must hear about.
	return len(inv.GroupIDs) == 0 || len(inv.RoleIDs) > 0
}

// Create stores the invitation and, unless the policy says otherwise, emails it.
func (i *Inviter) Create(ctx context.Context, actor string, in model.CreateInvitationInput, send *bool) (Result, error) {
	inv, token, err := i.store.CreateInvitation(ctx, in, actor)
	if err != nil {
		return Result{}, err
	}
	return i.deliver(ctx, actor, inv, token, SendsEmail(inv, send), false), nil
}

// Resend rotates the token and forces one notification (the throttle's daily
// cap still applies).
func (i *Inviter) Resend(ctx context.Context, actor string, inv model.Invitation, token string) Result {
	return i.deliver(ctx, actor, inv, token, true, true)
}

func (i *Inviter) deliver(ctx context.Context, actor string, inv model.Invitation, token string, send, force bool) Result {
	res := Result{Invitation: inv, Token: token, Link: i.Link(token)}
	if !send {
		res.Delivery = mailer.Delivery{State: "skipped"}
		return res
	}
	platform, err := i.store.GetPlatform(ctx, inv.PlatformID)
	if err != nil {
		res.Delivery = mailer.Delivery{State: mailer.Failed, Err: err}
		return res
	}
	msg := notify.InvitationEmail(platform.Name, platform.Code, i.loginURL(), inv.ExpiresAt)
	res.Delivery = i.mail.Send(ctx, actor, &inv.PlatformID, inv.Email, msg, "INVITATION", inv.ID, force)
	res.Sent = true
	return res
}

func (i *Inviter) loginURL() string {
	if i.baseURL == "" {
		return "/"
	}
	return i.baseURL + "/"
}
