package notify

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/JieteXue/iam-platform/internal/metrics"
)

// ErrSuppressed is returned when the per-recipient throttle dropped a message.
var ErrSuppressed = errors.New("email suppressed by rate limit")

// SuppressedError carries why a message was dropped so callers can audit it
// while still matching ErrSuppressed with errors.Is.
type SuppressedError struct {
	Kind   string
	Reason string
}

func (e *SuppressedError) Error() string {
	return "email suppressed: kind=" + e.Kind + " reason=" + e.Reason
}

// Is lets errors.Is(err, ErrSuppressed) succeed.
func (e *SuppressedError) Is(target error) bool { return target == ErrSuppressed }

// DeliveryStore reserves sends per recipient. Store implements it.
type DeliveryStore interface {
	ReserveEmailDelivery(ctx context.Context, email, kind, subject string, minInterval, dedupeWindow time.Duration, dailyCap int) (int64, string, error)
	ReleaseEmailDelivery(ctx context.Context, id int64) error
}

// Throttled applies per-recipient limits in front of another Sender:
//   - the same kind to the same address at most once per minInterval
//   - at most dailyCap messages to one address per calendar day
//
// A dropped message is logged and counted; the caller sees success. If the
// throttle store itself fails we fail open and still send.
type Throttled struct {
	Next         Sender
	Store        DeliveryStore
	MinInterval  time.Duration
	DedupeWindow time.Duration
	DailyCap     int
}

func (t *Throttled) Send(ctx context.Context, msg Message) error {
	if t.Store == nil || t.Next == nil {
		return t.Next.Send(ctx, msg)
	}
	kind := msg.Kind
	if kind == "" {
		kind = "generic"
	}
	id, reason, err := t.Store.ReserveEmailDelivery(ctx, msg.To, kind, msg.Subject, t.MinInterval, t.DedupeWindow, t.DailyCap)
	if err != nil {
		log.Printf("notify: throttle unavailable (%v); sending anyway", err)
		return t.Next.Send(ctx, msg)
	}
	if id == 0 {
		metrics.ObserveEmailSuppressed(kind, reason)
		log.Printf("notify: suppressed to=%s kind=%s reason=%s subject=%q", msg.To, kind, reason, msg.Subject)
		return &SuppressedError{Kind: kind, Reason: reason}
	}
	if err := t.Next.Send(ctx, msg); err != nil {
		_ = t.Store.ReleaseEmailDelivery(ctx, id)
		return err
	}
	metrics.ObserveEmailSent(kind)
	return nil
}
