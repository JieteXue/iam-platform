package api

// ratelimit_test.go pins the in-process budget for the anonymous token
// endpoints. nginx also rate-limits the public host, but a direct connection
// to the API port never passes through it, so the API must throttle on its
// own and expose the suppression through iam_public_probe_total.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const rlInvitationPath = "/api/v1/public/invitations/not-a-real-token"

// newRateLimitEnv builds a handler with an explicit budget and a 1/s refill
// so a burst is exhausted immediately.
func newRateLimitEnv(t *testing.T, rpm, burst int) *platformAdminEnv {
	t.Helper()
	return newEnvWithOptions(t, Options{
		Registration:         devPolicy(),
		PublicRateLimitRPM:   rpm,
		PublicRateLimitBurst: burst,
	})
}

// probe issues one anonymous request from ip and returns the recorder.
func probe(e *platformAdminEnv, path, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = ip + ":54321"
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func TestPublicRateLimitPerIP(t *testing.T) {
	e := newRateLimitEnv(t, 60, 3)
	before := publicProbeValue(t, scrapePublicProbes(t), "invitations", "rate_limited")

	var limited int
	for i := 0; i < 8; i++ {
		rec := probe(e, rlInvitationPath, "198.51.100.7")
		if rec.Code == http.StatusTooManyRequests {
			limited++
			if got := rec.Header().Get("Retry-After"); got != "60" {
				t.Fatalf("Retry-After = %q, want 60", got)
			}
			if !containsJSON(rec.Body.String(), "rate_limited") {
				t.Fatalf("429 body lacks rate_limited: %s", rec.Body.String())
			}
			continue
		}
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unexpected status before budget: %d %s", rec.Code, rec.Body.String())
		}
	}
	if limited != 5 {
		t.Fatalf("expected 5 throttled of 8 (burst 3), got %d", limited)
	}

	after := publicProbeValue(t, scrapePublicProbes(t), "invitations", "rate_limited")
	if after-before < float64(limited) {
		t.Fatalf("counter did not advance: before=%.0f after=%.0f", before, after)
	}
}

func TestPublicRateLimitIsPerClient(t *testing.T) {
	e := newRateLimitEnv(t, 60, 2)
	for i := 0; i < 3; i++ {
		probe(e, rlInvitationPath, "198.51.100.10")
	}
	if rec := probe(e, rlInvitationPath, "198.51.100.10"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("first client should be throttled, got %d", rec.Code)
	}
	if rec := probe(e, rlInvitationPath, "198.51.100.11"); rec.Code == http.StatusTooManyRequests {
		t.Fatalf("second client must not inherit the budget")
	}
}

func TestPublicRateLimitRoutesAreSeparate(t *testing.T) {
	e := newRateLimitEnv(t, 60, 2)
	for i := 0; i < 3; i++ {
		probe(e, rlInvitationPath, "198.51.100.20")
	}
	if rec := probe(e, rlInvitationPath, "198.51.100.20"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("invitation bucket should be exhausted, got %d", rec.Code)
	}
	if rec := probe(e, "/api/v1/public/join-codes/NOSUCHCODE123", "198.51.100.20"); rec.Code == http.StatusTooManyRequests {
		t.Fatalf("join-codes bucket must be independent of invitations")
	}
}

func TestPublicRateLimitDisabled(t *testing.T) {
	e := newRateLimitEnv(t, 0, 3)
	for i := 0; i < 25; i++ {
		if rec := probe(e, rlInvitationPath, "198.51.100.30"); rec.Code != http.StatusNotFound {
			t.Fatalf("request %d: RPM=0 must not throttle, got %d", i, rec.Code)
		}
	}
}

// TestPublicRateLimitFallsBackToDefaultBurst checks the bucket still works
// when only the rate is configured.
func TestPublicRateLimitFallsBackToDefaultBurst(t *testing.T) {
	e := newEnvWithOptions(t, Options{Registration: devPolicy(), PublicRateLimitRPM: 60})
	var limited int
	for i := 0; i < 25; i++ {
		if rec := probe(e, rlInvitationPath, "198.51.100.40"); rec.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 5 {
		t.Fatalf("default burst 20 should throttle 5 of 25, got %d", limited)
	}
}

func TestPublicRateLimiterRefills(t *testing.T) {
	l := newPublicRateLimiter(60, 1, nil) // 1 token/s
	if !l.allow("k") {
		t.Fatal("first request should pass")
	}
	if l.allow("k") {
		t.Fatal("second immediate request should be throttled")
	}
	base := l.now()
	l.now = func() time.Time { return base.Add(2 * time.Second) }
	if !l.allow("k") {
		t.Fatal("bucket should refill after two seconds")
	}
}

func TestPublicRateLimiterSweepsIdleBuckets(t *testing.T) {
	l := newPublicRateLimiter(60, 1, nil)
	l.allow("stale")
	base := l.now()
	l.now = func() time.Time { return base.Add(time.Hour) }
	for i := 0; i < sweepEvery; i++ {
		l.allow("live")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.buckets["stale"]; ok {
		t.Fatal("idle bucket was not swept")
	}
}

// fakeCounter is a minimal in-memory Counter that lets tests simulate a
// shared store (two API instances) and a failing store.
type fakeCounter struct {
	mu     sync.Mutex
	counts map[string]int64
	err    error
}

func newFakeCounter() *fakeCounter { return &fakeCounter{counts: map[string]int64{}} }

func (f *fakeCounter) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts[key]++
	return f.counts[key], nil
}

// TestPublicRateLimitSharedAcrossInstances pins the multi-replica contract:
// once one instance spends the window budget, every other instance sharing
// the counter must throttle the same client immediately.
func TestPublicRateLimitSharedAcrossInstances(t *testing.T) {
	counter := newFakeCounter()
	first := newEnvWithOptions(t, Options{
		Registration:         devPolicy(),
		PublicRateLimitRPM:   3,
		PublicRateLimitBurst: 3,
		RateLimitCounter:     counter,
	})
	second := newEnvWithOptions(t, Options{
		Registration:         devPolicy(),
		PublicRateLimitRPM:   3,
		PublicRateLimitBurst: 3,
		RateLimitCounter:     counter,
	})

	for i := 0; i < 3; i++ {
		if rec := probe(first, rlInvitationPath, "198.51.100.50"); rec.Code != http.StatusNotFound {
			t.Fatalf("request %d on first instance: got %d, want 404", i, rec.Code)
		}
	}
	if rec := probe(first, rlInvitationPath, "198.51.100.50"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("first instance should hit the window limit, got %d", rec.Code)
	}
	if rec := probe(second, rlInvitationPath, "198.51.100.50"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second instance must share the budget, got %d", rec.Code)
	}
	// A different client still has its own window on the second instance.
	if rec := probe(second, rlInvitationPath, "198.51.100.51"); rec.Code != http.StatusNotFound {
		t.Fatalf("fresh client should not inherit the budget, got %d", rec.Code)
	}
}

// TestPublicRateLimitCounterFailureFallsBack checks a broken counter degrades
// to the in-process bucket instead of disabling the limit.
func TestPublicRateLimitCounterFailureFallsBack(t *testing.T) {
	counter := newFakeCounter()
	counter.err = errors.New("redis down")
	e := newEnvWithOptions(t, Options{
		Registration:         devPolicy(),
		PublicRateLimitRPM:   60,
		PublicRateLimitBurst: 2,
		RateLimitCounter:     counter,
	})
	var limited int
	for i := 0; i < 5; i++ {
		if rec := probe(e, rlInvitationPath, "198.51.100.60"); rec.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 3 {
		t.Fatalf("fallback bucket should throttle 3 of 5 (burst 2), got %d", limited)
	}
}

// TestPublicRateLimitWindowKey documents the Redis key shape.
func TestPublicRateLimitWindowKey(t *testing.T) {
	l := newPublicRateLimiter(30, 10, newFakeCounter())
	l.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	key := l.windowKey("invitations", "203.0.113.9")
	want := "iam:rl:invitations:203.0.113.9:" + "28333333"
	if key != want {
		t.Fatalf("windowKey = %q, want %q", key, want)
	}
}

// Web Vitals is telemetry, not a token endpoint: one page view emits five
// samples, so its budget must be far above the 60/min token budget. Before
// this, ordinary console browsing produced a wall of 429s in the browser
// console (caught by the layout smoke spec).
func TestTelemetryBudgetIsHigherThanTokenBudget(t *testing.T) {
	e := newRateLimitEnv(t, 60, 5)
	body := `{"name":"LCP","value":1.1,"route":"/#/admin/users"}`

	limited := 0
	for i := 0; i < 80; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/vitals", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.9:54321"
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited++
		} else if rec.Code != http.StatusNoContent {
			t.Fatalf("vitals status = %d", rec.Code)
		}
	}
	if limited != 0 {
		t.Fatalf("telemetry was limited %d/80 times at 60 rpm; budget should be >= 600", limited)
	}

	// The token budget on the same server still bites at 60.
	tokenLimited := 0
	for i := 0; i < 80; i++ {
		if probe(e, rlInvitationPath, "198.51.100.9").Code == http.StatusTooManyRequests {
			tokenLimited++
		}
	}
	if tokenLimited == 0 {
		t.Fatalf("token endpoint was never limited")
	}
}
