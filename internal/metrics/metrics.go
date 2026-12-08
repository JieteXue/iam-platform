// Package metrics exposes Prometheus metrics for the IAM service.
package metrics

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/JieteXue/iam-platform/internal/store"
)

var (
	httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_http_requests_total",
		Help: "HTTP requests handled by the IAM API.",
	}, []string{"method", "route", "status"})

	httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "iam_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})

	authorizationChecks = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_authorization_checks_total",
		Help: "Authorization decisions produced by IAM.",
	}, []string{"result"})

	openfgaChecks = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_openfga_checks_total",
		Help: "OpenFGA comparison checks by result.",
	}, []string{"result"})

	shadowMismatches = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "iam_authz_shadow_mismatch_total",
		Help: "SQL and OpenFGA decision mismatches observed in shadow mode.",
	})

	cacheOps = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_authz_cache_total",
		Help: "Authorization cache operations by result.",
	}, []string{"result"})

	publicProbes = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_public_probe_total",
		Help: "Anonymous probes of the public invitation and join-code endpoints.",
	}, []string{"route", "outcome"})

	emailsSent = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_email_sent_total",
		Help: "Transactional emails handed to SMTP by kind.",
	}, []string{"kind"})

	emailsSuppressed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_email_suppressed_total",
		Help: "Emails suppressed by the per-recipient throttle.",
	}, []string{"kind", "reason"})

	emailAttempts = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_email_attempts_total",
		Help: "Delivery attempts of queued emails by result (sent, retry, failed).",
	}, []string{"result"})

	profileDrift = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_profile_drift_total",
		Help: "Keycloak profile fields that drifted from the IAM record, by field.",
	}, []string{"field"})

	profileFixed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_profile_reconcile_fixed_total",
		Help: "Drifted Keycloak profile fields repaired by the reconcile job, by field.",
	}, []string{"field"})

	cspViolations = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "iam_csp_violations_total",
		Help: "Content-Security-Policy Report-Only violations reported by browsers.",
	}, []string{"directive"})

	webVitals = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "iam_web_vitals",
		Help:    "Browser Web Vitals reported by the console.",
		Buckets: []float64{0.05, 0.1, 0.2, 0.3, 0.5, 1, 2, 4, 8},
	}, []string{"metric", "route"})

	registerOnce sync.Once
)

func init() {
	prometheus.MustRegister(httpRequests, httpDuration, authorizationChecks, openfgaChecks, shadowMismatches, cacheOps, webVitals, cspViolations, emailsSent, emailsSuppressed, emailAttempts, publicProbes, profileDrift, profileFixed)
}

// RegisterStore registers gauges that are evaluated at scrape time.
func RegisterStore(st *store.Store) {
	registerOnce.Do(func() {
		prometheus.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "iam_policy_version",
			Help: "Current authorization policy version.",
		}, func() float64 {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			v, err := st.PolicyVersion(ctx)
			if err != nil {
				return 0
			}
			return float64(v)
		}))
		for _, status := range []string{"pending", "sending", "sent", "failed"} {
			status := status
			prometheus.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
				Name:        "iam_email_jobs",
				Help:        "Queued transactional emails by status.",
				ConstLabels: prometheus.Labels{"status": status},
			}, func() float64 {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				counts, err := st.EmailJobCounts(ctx)
				if err != nil {
					return 0
				}
				return float64(counts[status])
			}))
		}
		for _, status := range []string{"pending", "processing", "done", "failed"} {
			status := status
			prometheus.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
				Name:        "iam_outbox_events",
				Help:        "Number of outbox events by status.",
				ConstLabels: prometheus.Labels{"status": status},
			}, func() float64 {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				counts, err := st.OutboxStatusCounts(ctx)
				if err != nil {
					return 0
				}
				return float64(counts[status])
			}))
		}
	})
}

func Handler() http.Handler {
	return promhttp.Handler()
}

// Middleware records request count, duration and status code.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			route = r.URL.Path
		}
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		elapsed := time.Since(start)
		httpRequests.WithLabelValues(r.Method, route, strconv.Itoa(status)).Inc()
		httpDuration.WithLabelValues(r.Method, route).Observe(elapsed.Seconds())
		if elapsed > 500*time.Millisecond {
			log.Printf("slow request %s %s route=%s status=%d duration=%s", r.Method, r.URL.Path, route, status, elapsed)
		}
	})
}

func IncAuthorization(allowed bool) {
	result := "deny"
	if allowed {
		result = "allow"
	}
	authorizationChecks.WithLabelValues(result).Inc()
}

func IncOpenFGACheck(result string) {
	openfgaChecks.WithLabelValues(result).Inc()
}

func IncShadowMismatch() {
	shadowMismatches.Inc()
}

func IncCache(result string) {
	cacheOps.WithLabelValues(result).Inc()
}

// ObserveWebVital records one browser Web Vitals sample.
func ObserveWebVital(metric, route string, seconds float64) {
	if route == "" {
		route = "unknown"
	}
	webVitals.WithLabelValues(metric, route).Observe(seconds)
}

// ObserveCSPViolation records one browser CSP report-only violation.
func ObserveCSPViolation(directive string) {
	if directive == "" {
		directive = "unknown"
	}
	if len(directive) > 80 {
		directive = directive[:80]
	}
	cspViolations.WithLabelValues(directive).Inc()
}

var (
	publicProbeRoutes = map[string]struct{}{
		"invitations":   {},
		"join_codes":    {},
		"join_register": {},
	}
	publicProbeOutcomes = map[string]struct{}{
		"found":        {},
		"not_found":    {},
		"rate_limited": {},
		"error":        {},
	}
)

// ObservePublicProbe counts one anonymous probe of a public token endpoint.
// route and outcome are clamped to a fixed allowlist so an attacker cannot
// create arbitrary series by crafting input.
func ObservePublicProbe(route, outcome string) {
	if _, ok := publicProbeRoutes[route]; !ok {
		route = "unknown"
	}
	if _, ok := publicProbeOutcomes[outcome]; !ok {
		outcome = "error"
	}
	publicProbes.WithLabelValues(route, outcome).Inc()
}

func init() {
	// Create the series at zero so dashboards see the counters before the
	// first email goes out.
	emailsSent.WithLabelValues("generic").Add(0)
	emailsSuppressed.WithLabelValues("generic", "none").Add(0)
	// Pre-create the public probe series so scans show up as deltas from 0.
	for route := range publicProbeRoutes {
		for outcome := range publicProbeOutcomes {
			publicProbes.WithLabelValues(route, outcome).Add(0)
		}
	}
	// Pre-create the profile drift series for every configured field so the
	// reconcile dashboard shows them before the first job run.
	for _, field := range profileFields {
		profileDrift.WithLabelValues(field).Add(0)
		profileFixed.WithLabelValues(field).Add(0)
	}
}

// ObserveEmailSent records one delivered transactional email.
func ObserveEmailSent(kind string) {
	if kind == "" {
		kind = "generic"
	}
	emailsSent.WithLabelValues(kind).Inc()
}

// ObserveEmailSuppressed records one email dropped by the throttle.
// ObserveEmailAttempt records one worker delivery attempt.
func ObserveEmailAttempt(result string) {
	if result == "" {
		result = "unknown"
	}
	emailAttempts.WithLabelValues(result).Inc()
}

func ObserveEmailSuppressed(kind, reason string) {
	if kind == "" {
		kind = "generic"
	}
	emailsSuppressed.WithLabelValues(kind, reason).Inc()
}

var (
	// profileFields is the closed set of drift labels the reconcile job emits.
	profileFields = []string{
		"first_name", "last_name", "chinese_name", "employee_id", "email", "github_login",
		"missing_in_keycloak",
	}
)

// ObserveProfileDrift records one Keycloak profile field that drifted from the
// IAM record. fixed reports whether the reconcile job repaired it as well.
// field is clamped to the known set so no caller can create arbitrary series.
func ObserveProfileDrift(field string, fixed bool) {
	known := false
	for _, f := range profileFields {
		if f == field {
			known = true
			break
		}
	}
	if !known {
		field = "unknown"
	}
	profileDrift.WithLabelValues(field).Inc()
	if fixed {
		profileFixed.WithLabelValues(field).Inc()
	}
}
