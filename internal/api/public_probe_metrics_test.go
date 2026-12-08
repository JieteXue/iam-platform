package api

// public_probe_metrics_test.go pins the application-level observability for
// the anonymous token endpoints. nginx applies limit_req in front of the
// domain, but a direct connection to :18080 (or a future ingress that skips
// nginx) is only observable through these counters.

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/internal/metrics"
)

func scrapePublicProbes(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("scrape /metrics: %d", rec.Code)
	}
	return rec.Body.String()
}

// publicProbeValue reads iam_public_probe_total{route=...,outcome=...}.
func publicProbeValue(t *testing.T, body, route, outcome string) float64 {
	t.Helper()
	want := `route="` + route + `"`
	wantOutcome := `outcome="` + outcome + `"`
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "iam_public_probe_total{") {
			continue
		}
		if !strings.Contains(line, want) || !strings.Contains(line, wantOutcome) {
			continue
		}
		idx := strings.LastIndex(line, " ")
		v, err := strconv.ParseFloat(strings.TrimSpace(line[idx+1:]), 64)
		if err != nil {
			t.Fatalf("parse counter %q: %v", line, err)
		}
		return v
	}
	return 0
}

func TestPublicProbeInvitationCounts(t *testing.T) {
	e := newPlatformAdminEnv(t)
	before := scrapePublicProbes(t)
	foundBefore := publicProbeValue(t, before, "invitations", "found")
	missingBefore := publicProbeValue(t, before, "invitations", "not_found")

	created := mustCreateInvitation(t, e, "probe@example.org", enumProjectPlatform, 24)
	if rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/"+created.Token)); rec.Code != http.StatusOK {
		t.Fatalf("valid preview: %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/definitely-not-a-real-token")); rec.Code != http.StatusNotFound {
		t.Fatalf("bogus preview: %d %s", rec.Code, rec.Body.String())
	}

	after := scrapePublicProbes(t)
	if got := publicProbeValue(t, after, "invitations", "found"); got != foundBefore+1 {
		t.Fatalf("invitations found: want %v, got %v", foundBefore+1, got)
	}
	if got := publicProbeValue(t, after, "invitations", "not_found"); got < missingBefore+1 {
		t.Fatalf("invitations not_found: want >= %v, got %v", missingBefore+1, got)
	}
}

func TestPublicProbeJoinCodeCounts(t *testing.T) {
	e := newPlatformAdminEnv(t)
	before := scrapePublicProbes(t)
	foundBefore := publicProbeValue(t, before, "join_codes", "found")
	missBefore := publicProbeValue(t, before, "join_codes", "not_found")
	regFoundBefore := publicProbeValue(t, before, "join_register", "found")
	regMissBefore := publicProbeValue(t, before, "join_register", "not_found")

	code, _ := jchCreate(t, e, map[string]any{"name": "probe code"})
	if rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+code)); rec.Code != http.StatusOK {
		t.Fatalf("valid join code: %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/UNKNOWNCODE1234")); rec.Code != http.StatusNotFound {
		t.Fatalf("bogus join code: %d %s", rec.Code, rec.Body.String())
	}
	reg := e.do(http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "", map[string]any{
		"email": "probe-reg@example.org", "display_name": "Probe",
	})
	if reg.Code != http.StatusCreated {
		t.Fatalf("register with valid code: %d %s", reg.Code, reg.Body.String())
	}
	bad := e.do(http.MethodPost, "/api/v1/public/join-codes/UNKNOWNCODE1234/registrations", "", map[string]any{
		"email": "probe-reg2@example.org", "display_name": "Probe",
	})
	if bad.Code != http.StatusNotFound {
		t.Fatalf("register with bogus code: %d %s", bad.Code, bad.Body.String())
	}

	after := scrapePublicProbes(t)
	for _, tc := range []struct {
		route, outcome string
		base, want     float64
	}{
		{"join_codes", "found", foundBefore, 1},
		{"join_codes", "not_found", missBefore, 1},
		{"join_register", "found", regFoundBefore, 1},
		{"join_register", "not_found", regMissBefore, 1},
	} {
		got := publicProbeValue(t, after, tc.route, tc.outcome)
		if got != tc.base+tc.want {
			t.Fatalf("%s/%s: want %v, got %v", tc.route, tc.outcome, tc.base+tc.want, got)
		}
	}
}

func TestPublicProbeLabelSetBounded(t *testing.T) {
	// Crafted labels must not create new series; they collapse onto the
	// allowlist ("unknown" route, "error" outcome).
	metrics.ObservePublicProbe("../../etc/passwd", "found")
	metrics.ObservePublicProbe("invitations", "totally-bogus-outcome")
	metrics.ObservePublicProbe("", "")

	body := scrapePublicProbes(t)
	routes := map[string]bool{"invitations": true, "join_codes": true, "join_register": true, "unknown": true}
	outcomes := map[string]bool{"found": true, "not_found": true, "rate_limited": true, "error": true}
	series := 0
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "iam_public_probe_total{") {
			continue
		}
		series++
		var route, outcome string
		labels := line[strings.Index(line, "{")+1:]
		labels = labels[:strings.Index(labels, "}")]
		for _, part := range strings.Split(labels, ",") {
			kv := strings.SplitN(part, "=", 2)
			if len(kv) != 2 {
				continue
			}
			switch strings.TrimSpace(kv[0]) {
			case "route":
				route = strings.Trim(kv[1], `"`)
			case "outcome":
				outcome = strings.Trim(kv[1], `"`)
			}
		}
		if !routes[route] {
			t.Fatalf("unexpected route label %q in %s", route, line)
		}
		if !outcomes[outcome] {
			t.Fatalf("unexpected outcome label %q in %s", outcome, line)
		}
	}
	if series == 0 {
		t.Fatal("iam_public_probe_total has no series; counters should be pre-registered at zero")
	}
	if strings.Contains(body, "etc/passwd") || strings.Contains(body, "totally-bogus-outcome") {
		t.Fatalf("crafted labels leaked into /metrics:\n%s", body)
	}
}
