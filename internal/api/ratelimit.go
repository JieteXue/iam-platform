package api

import (
	"context"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/metrics"
)

// publicRateLimiter throttles anonymous probes of the token endpoints. When a
// shared Counter is configured (Redis in production) it uses a fixed one
// minute window per "<route>|<client ip>" so replicas share the quota;
// otherwise, or when the counter is unavailable, it falls back to an
// in-process token bucket keyed the same way. nginx also applies limit_req in
// front of the public host, but a direct connection to the API port (or a
// future ingress that skips nginx) would otherwise be unthrottled.
type publicRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*publicBucket
	rate    float64 // tokens refilled per second
	burst   float64 // bucket capacity
	ops     int
	now     func() time.Time

	// counter, when non-nil, provides the shared fixed-window budget of limit
	// requests per minute. A failing counter degrades to the local bucket
	// rather than disabling the limit.
	counter cache.Counter
	limit   int
	// warnedAt records the last counter-failure log so a Redis outage does not
	// flood the log with one line per request.
	warnedAt time.Time
}

type publicBucket struct {
	tokens float64
	last   time.Time
}

const (
	// idleBucketTTL decides when a bucket may be forgotten.
	idleBucketTTL = 10 * time.Minute
	// sweepEvery bounds the sweep cost to roughly one pass per N requests.
	sweepEvery = 1024
)

func newPublicRateLimiter(rpm, burst int, counter cache.Counter) *publicRateLimiter {
	if burst <= 0 {
		burst = 20
	}
	return &publicRateLimiter{
		buckets: make(map[string]*publicBucket),
		rate:    float64(rpm) / 60.0,
		burst:   float64(burst),
		now:     time.Now,
		counter: counter,
		limit:   rpm,
	}
}

// windowKey is the shared counter key for one client and minute; the minute
// suffix makes the window self-expiring and keeps replicas aligned.
func (l *publicRateLimiter) windowKey(route, ip string) string {
	return "iam:rl:" + route + ":" + ip + ":" + strconv.FormatInt(l.now().Unix()/60, 10)
}

// allowRequest applies the shared window when available and otherwise uses
// the local token bucket. It never fails open: a broken counter still leaves
// the in-process limit in place.
func (l *publicRateLimiter) allowRequest(ctx context.Context, route, ip string) bool {
	if l.counter != nil {
		n, err := l.counter.Incr(ctx, l.windowKey(route, ip), 70*time.Second)
		if err == nil {
			return n <= int64(l.limit)
		}
		l.warnCounter(err)
	}
	return l.allow(route + "|" + ip)
}

// warnCounter logs a degraded counter at most once a minute.
func (l *publicRateLimiter) warnCounter(err error) {
	now := l.now()
	l.mu.Lock()
	due := now.Sub(l.warnedAt) >= time.Minute
	if due {
		l.warnedAt = now
	}
	l.mu.Unlock()
	if due {
		log.Printf("ratelimit: shared counter unavailable, using local bucket: %v", err)
	}
}

// allow reports whether one more request for key may proceed.
func (l *publicRateLimiter) allow(key string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &publicBucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	} else {
		b.tokens += now.Sub(b.last).Seconds() * l.rate
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}

	l.ops++
	if l.ops%sweepEvery == 0 {
		l.sweepLocked(now)
	}

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweepLocked drops buckets that have been idle long enough to have fully
// refilled; forgetting them is indistinguishable from keeping them.
func (l *publicRateLimiter) sweepLocked(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) > idleBucketTTL {
			delete(l.buckets, k)
		}
	}
}

// clientIP returns the host part of the request peer. chi's RealIP
// middleware has already replaced RemoteAddr with the forwarded address when
// a trusted proxy supplied one.
func clientIP(r *http.Request) string {
	addr := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

// limitPublic wraps one anonymous endpoint with the per-IP budget.
// route must be one of the metric allowlist values (invitations, join_codes,
// join_register, status, vitals).
func (s *Server) limitPublic(route string, next http.HandlerFunc) http.HandlerFunc {
	return s.limitWith(s.publicRL, route, next)
}

// limitTelemetry is a separate, much larger budget for browser Web Vitals.
// One page view emits five samples, so the human-scale navigation rate would
// otherwise trip the 60/min budget meant for token endpoints and fill the
// browser console with 429s.
func (s *Server) limitTelemetry(route string, next http.HandlerFunc) http.HandlerFunc {
	return s.limitWith(s.telemetryRL, route, next)
}

func (s *Server) limitWith(rl *publicRateLimiter, route string, next http.HandlerFunc) http.HandlerFunc {
	if rl == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !rl.allowRequest(r.Context(), route, clientIP(r)) {
			metrics.ObservePublicProbe(route, "rate_limited")
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
			return
		}
		next(w, r)
	}
}
