// Package mailer owns the delivery policy for transactional email: the
// per-recipient throttle, the durable queue insert and the audit trail. The
// HTTP layer only renders a message and translates the returned state into
// response fields, so a second front end (CLI, worker, tests) shares the rules.
package mailer

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/store"
)

// State is the outcome of one delivery attempt.
type State string

const (
	Queued     State = "queued"
	Suppressed State = "suppressed"
	Failed     State = "failed"
)

// Delivery is what callers render into their response.
type Delivery struct {
	State  State
	JobID  string
	Reason string
	Err    error
}

// Store is the slice of the persistence layer the dispatcher needs.
type Store interface {
	ReserveEmailDelivery(ctx context.Context, email, kind, subject string, minInterval, dedupeWindow time.Duration, dailyCap int) (int64, string, error)
	ReleaseEmailDelivery(ctx context.Context, id int64) error
	EnqueueEmailJob(ctx context.Context, in store.EmailJobInput) (uuid.UUID, error)
	RecordAudit(ctx context.Context, actor, action, targetType string, targetID uuid.UUID, detail map[string]any) error
}

// Dispatcher applies the throttle and enqueues messages.
type Dispatcher struct {
	store        Store
	minInterval  time.Duration
	dedupeWindow time.Duration
	dailyCap     int
}

func NewDispatcher(st Store, minInterval, dedupeWindow time.Duration, dailyCap int) *Dispatcher {
	return &Dispatcher{store: st, minInterval: minInterval, dedupeWindow: dedupeWindow, dailyCap: dailyCap}
}

// Send delivers one message to to, on behalf of actor, recording the outcome on
// (targetType, targetID). force skips the per-kind interval and the duplicate
// window (an explicit "resend") but keeps the daily cap.
func (d *Dispatcher) Send(ctx context.Context, actor string, platformID *uuid.UUID, to string, msg notify.Message, targetType string, targetID uuid.UUID, force bool) Delivery {
	if strings.TrimSpace(to) == "" {
		return Delivery{State: Failed, Err: errEmptyRecipient}
	}
	msg.To = to
	kind := msg.Kind
	if kind == "" {
		kind = "generic"
	}
	minInterval, dedupe := d.minInterval, d.dedupeWindow
	if force {
		minInterval, dedupe = 0, 0
	}
	reservation, reason, err := d.store.ReserveEmailDelivery(ctx, msg.To, kind, msg.Subject, minInterval, dedupe, d.dailyCap)
	if err != nil {
		return Delivery{State: Failed, Err: err}
	}
	if reason != "" {
		metrics.ObserveEmailSuppressed(kind, reason)
		_ = d.store.RecordAudit(ctx, actor, "EMAIL_SUPPRESSED", targetType, targetID,
			map[string]any{"kind": kind, "reason": reason})
		return Delivery{State: Suppressed, Reason: reason}
	}
	jobID, err := d.store.EnqueueEmailJob(ctx, store.EmailJobInput{
		Kind: kind, PlatformID: platformID, To: msg.To, Subject: msg.Subject, Body: msg.Text,
	})
	if err != nil {
		_ = d.store.ReleaseEmailDelivery(ctx, reservation)
		return Delivery{State: Failed, Err: err}
	}
	_ = d.store.RecordAudit(ctx, actor, "EMAIL_QUEUED", targetType, targetID,
		map[string]any{"kind": kind, "job_id": jobID})
	return Delivery{State: Queued, JobID: jobID.String()}
}

type emptyRecipient struct{}

func (emptyRecipient) Error() string { return "empty recipient" }

var errEmptyRecipient = emptyRecipient{}
