package notify

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	allow    bool
	reason   string
	released []int64
}

func (f *fakeStore) ReserveEmailDelivery(context.Context, string, string, string, time.Duration, time.Duration, int) (int64, string, error) {
	if f.allow {
		return 42, "", nil
	}
	return 0, f.reason, nil
}
func (f *fakeStore) ReleaseEmailDelivery(_ context.Context, id int64) error {
	f.released = append(f.released, id)
	return nil
}

type countingSender struct {
	calls int
	err   error
}

func (c *countingSender) Send(context.Context, Message) error { c.calls++; return c.err }

func TestThrottledSuppresses(t *testing.T) {
	next := &countingSender{}
	s := &Throttled{Next: next, Store: &fakeStore{allow: false, reason: "min_interval"}, MinInterval: time.Minute, DailyCap: 5}
	err := s.Send(context.Background(), Message{To: "a@b", Kind: "invite"})
	if !errors.Is(err, ErrSuppressed) {
		t.Fatalf("expected ErrSuppressed, got %v", err)
	}
	var se *SuppressedError
	if !errors.As(err, &se) || se.Reason != "min_interval" || se.Kind != "invite" {
		t.Fatalf("suppressed error should carry kind/reason, got %#v", err)
	}
	if next.calls != 0 {
		t.Fatalf("suppressed message must not reach SMTP")
	}
}

func TestThrottledSendsAndReleasesOnFailure(t *testing.T) {
	fs := &fakeStore{allow: true}
	next := &countingSender{err: errors.New("smtp down")}
	s := &Throttled{Next: next, Store: fs, MinInterval: time.Minute, DailyCap: 5}
	if err := s.Send(context.Background(), Message{To: "a@b", Kind: "invite"}); err == nil {
		t.Fatal("expected send error")
	}
	if len(fs.released) != 1 || fs.released[0] != 42 {
		t.Fatalf("failed send should release the reservation, got %v", fs.released)
	}
}
