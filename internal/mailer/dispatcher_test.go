package mailer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/store"
)

type fakeStore struct {
	reason       string
	reserveErr   error
	enqueueErr   error
	enqueued     []store.EmailJobInput
	released     []int64
	audits       []string
	minInterval  time.Duration
	dailyCap     int
	reservations int
}

func (f *fakeStore) ReserveEmailDelivery(_ context.Context, _, _, _ string, minInterval, _ time.Duration, dailyCap int) (int64, string, error) {
	if f.reserveErr != nil {
		return 0, "", f.reserveErr
	}
	f.minInterval, f.dailyCap = minInterval, dailyCap
	f.reservations++
	return int64(f.reservations), f.reason, nil
}

func (f *fakeStore) ReleaseEmailDelivery(_ context.Context, id int64) error {
	f.released = append(f.released, id)
	return nil
}

func (f *fakeStore) EnqueueEmailJob(_ context.Context, in store.EmailJobInput) (uuid.UUID, error) {
	if f.enqueueErr != nil {
		return uuid.Nil, f.enqueueErr
	}
	f.enqueued = append(f.enqueued, in)
	return uuid.New(), nil
}

func (f *fakeStore) RecordAudit(_ context.Context, _, action, _ string, _ uuid.UUID, _ map[string]any) error {
	f.audits = append(f.audits, action)
	return nil
}

func msg() notify.Message {
	return notify.Message{Kind: notify.KindInvitation, Subject: "hi", Text: "body"}
}

func TestSendQueuesAndAudits(t *testing.T) {
	st := &fakeStore{}
	d := NewDispatcher(st, time.Minute, time.Hour, 20)
	got := d.Send(context.Background(), "admin", nil, "a@example.edu", msg(), "INVITATION", uuid.New(), false)
	if got.State != Queued || got.JobID == "" {
		t.Fatalf("delivery = %+v", got)
	}
	if len(st.enqueued) != 1 || st.enqueued[0].To != "a@example.edu" || st.enqueued[0].Kind != notify.KindInvitation {
		t.Fatalf("enqueued = %+v", st.enqueued)
	}
	if st.minInterval != time.Minute || st.dailyCap != 20 {
		t.Fatalf("throttle = %v/%d", st.minInterval, st.dailyCap)
	}
	if len(st.audits) != 1 || st.audits[0] != "EMAIL_QUEUED" {
		t.Fatalf("audits = %v", st.audits)
	}
}

func TestSendSuppressedSkipsQueue(t *testing.T) {
	st := &fakeStore{reason: "min_interval"}
	d := NewDispatcher(st, time.Minute, time.Hour, 20)
	got := d.Send(context.Background(), "admin", nil, "a@example.edu", msg(), "INVITATION", uuid.New(), false)
	if got.State != Suppressed || got.Reason != "min_interval" {
		t.Fatalf("delivery = %+v", got)
	}
	if len(st.enqueued) != 0 || len(st.audits) != 1 || st.audits[0] != "EMAIL_SUPPRESSED" {
		t.Fatalf("enqueued=%v audits=%v", st.enqueued, st.audits)
	}
}

func TestSendForceSkipsIntervalButKeepsCap(t *testing.T) {
	st := &fakeStore{}
	d := NewDispatcher(st, time.Minute, time.Hour, 20)
	if got := d.Send(context.Background(), "admin", nil, "a@example.edu", msg(), "INVITATION", uuid.New(), true); got.State != Queued {
		t.Fatalf("delivery = %+v", got)
	}
	if st.minInterval != 0 || st.dailyCap != 20 {
		t.Fatalf("force throttle = %v/%d (interval must be 0, cap kept)", st.minInterval, st.dailyCap)
	}
}

func TestSendReleasesReservationWhenQueueFails(t *testing.T) {
	st := &fakeStore{enqueueErr: errors.New("db down")}
	d := NewDispatcher(st, time.Minute, time.Hour, 20)
	got := d.Send(context.Background(), "admin", nil, "a@example.edu", msg(), "INVITATION", uuid.New(), false)
	if got.State != Failed || got.Err == nil {
		t.Fatalf("delivery = %+v", got)
	}
	if len(st.released) != 1 {
		t.Fatalf("reservation was not released: %v", st.released)
	}
}

func TestSendRejectsEmptyRecipient(t *testing.T) {
	st := &fakeStore{}
	d := NewDispatcher(st, time.Minute, time.Hour, 20)
	if got := d.Send(context.Background(), "admin", nil, "  ", msg(), "INVITATION", uuid.New(), false); got.State != Failed {
		t.Fatalf("delivery = %+v", got)
	}
	if st.reservations != 0 {
		t.Fatal("empty recipient must not touch the throttle table")
	}
}
