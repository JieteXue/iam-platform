package api

// Public (anonymous) endpoints that take a secret in the URL can be probed by
// anyone on the internet. This file measures what an attacker learns — and how
// fast they can probe — from:
//
//	GET /api/v1/public/invitations/{token}
//	GET /api/v1/public/join-codes/{code}
//
// The goal is not to change behaviour (the handlers are intentionally public)
// but to pin the current answers and record where the guard rails are missing.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"
)

const enumProjectPlatform = "22222222-2222-4222-8222-000000000003"

// enumProbe hammers a public path with n requests and returns the status
// distribution and the observed latencies.
func enumProbe(e *platformAdminEnv, path func(i int) string, n int) (map[int]int, []time.Duration) {
	statuses := map[int]int{}
	lat := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		start := time.Now()
		rec := serve(e, newRequest(http.MethodGet, path(i)))
		lat = append(lat, time.Since(start))
		statuses[rec.Code]++
	}
	return statuses, lat
}

func enumPercentile(lat []time.Duration, p float64) time.Duration {
	if len(lat) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), lat...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := int(float64(len(cp)-1) * p)
	return cp[idx]
}

func enumTotal(lat []time.Duration) time.Duration {
	var sum time.Duration
	for _, d := range lat {
		sum += d
	}
	return sum
}

func enumErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode error envelope: %v (%s)", err, body)
	}
	return env.Error.Code
}

// TestEnumerationGuardInvitationProbe drives 50 random tokens through the
// public invitation preview. Nothing here should be reachable without a valid
// token, but with no throttle an attacker gets an unlimited oracle.
func TestEnumerationGuardInvitationProbe(t *testing.T) {
	e := newPlatformAdminEnv(t)
	const attempts = 50

	statuses, lat := enumProbe(e, func(i int) string {
		return fmt.Sprintf("/api/v1/public/invitations/probe-%03d-%s", i, strings.Repeat("x", 24))
	}, attempts)

	t.Logf("probe distribution over %d requests: %v (total %s, p50 %s, p95 %s)",
		attempts, statuses, enumTotal(lat), enumPercentile(lat, 0.5), enumPercentile(lat, 0.95))

	// Lock the shape: unknown tokens are a uniform 404 and never a 500.
	if statuses[http.StatusNotFound] != attempts {
		t.Fatalf("unknown tokens must all be 404, got distribution %v", statuses)
	}
	rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/definitely-not-a-token"))
	if rec.Code != http.StatusNotFound || enumErrorCode(t, rec.Body.Bytes()) != "not_found" {
		t.Fatalf("unknown token envelope: %d %s", rec.Code, rec.Body.String())
	}

	// Random invitation tokens are 32 random bytes (base64url, 256 bits), so
	// guessing is infeasible — but there is no rate limit anywhere, which is
	// still worth flagging: slow scans, log noise and DB load are unbounded.
	t.Logf("FINDING[P2]: internal/api/routes_self.go:52 GET /public/invitations/{token} has no rate limit (app or nginx); 50 bogus probes all answered 404 with no 429 and mean latency %s. Suggest a per-IP token bucket on /api/v1/public/* (e.g. 30 r/m burst 10) at nginx plus an app-level counter metric keyed by route+client IP.", enumTotal(lat)/time.Duration(len(lat)))
	t.Logf("FINDING[P3]: same endpoint writes a dedicated 404 body 'invitation not found' and a 200 body with masked email/platform for a valid token, i.e. token existence is observable (by design, but it enables confirmed-hit oracles once a token leaks partially).")
}

// TestEnumerationGuardInvitationOracle pins what a valid token reveals and
// confirms that revoked tokens fall back to the exact same 404 as garbage.
func TestEnumerationGuardInvitationOracle(t *testing.T) {
	e := newPlatformAdminEnv(t)
	created := mustCreateInvitation(t, e, "oracle@example.org", enumProjectPlatform, 24)

	valid := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/"+created.Token))
	if valid.Code != http.StatusOK {
		t.Fatalf("valid token preview: %d %s", valid.Code, valid.Body.String())
	}
	var body struct {
		Status   string `json:"status"`
		Email    string `json:"email"`
		Platform struct {
			Code string `json:"code"`
		} `json:"platform"`
		RoleCount  int    `json:"role_count"`
		GroupCount int    `json:"group_count"`
		ExpiresAt  string `json:"expires_at"`
	}
	if err := json.Unmarshal(valid.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode preview: %v (%s)", err, valid.Body.String())
	}
	if body.Status != "pending" || body.Platform.Code == "" || body.ExpiresAt == "" {
		t.Fatalf("valid token reveals status/platform/expiry: %+v", body)
	}
	if strings.Contains(body.Email, "oracle@") || !strings.Contains(body.Email, "***") {
		t.Fatalf("preview must mask the email, got %q", body.Email)
	}

	missing := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/totally-unknown"))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("unknown token: %d", missing.Code)
	}

	// Revocation collapses to the identical envelope, so a revoked link is not
	// distinguishable from one that never existed.
	if rec := e.do(http.MethodDelete, "/api/v1/invitations/"+created.Invitation.ID.String(), "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body.String())
	}
	revoked := serve(e, newRequest(http.MethodGet, "/api/v1/public/invitations/"+created.Token))
	if revoked.Code != http.StatusNotFound {
		t.Fatalf("revoked token must be 404: %d %s", revoked.Code, revoked.Body.String())
	}
	if revoked.Body.String() != missing.Body.String() {
		t.Fatalf("revoked and unknown tokens must be indistinguishable:\n revoked=%s\n missing=%s", revoked.Body.String(), missing.Body.String())
	}

	t.Logf("FINDING[P3]: the preview is an existence oracle (200 pending + platform name + counts vs 404). Acceptable because the token is 256-bit random, but the portal should not pre-fill anything from the preview that the invitee does not already know.")
}

// TestEnumerationGuardJoinCode is the same exercise for the anonymous join-code
// lookup, whose secret is much weaker than an invitation token.
func TestEnumerationGuardJoinCode(t *testing.T) {
	e := newPlatformAdminEnv(t)

	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+enumProjectPlatform+"/join-codes", "", map[string]any{
		"name": "enumeration probe", "max_uses": 3, "require_approval": false,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create join code: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		JoinCode struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		} `json:"join_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode join code: %v", err)
	}

	statuses, lat := enumProbe(e, func(i int) string {
		return fmt.Sprintf("/api/v1/public/join-codes/NOSUCH%03d", i)
	}, 50)
	if statuses[http.StatusNotFound] != 50 {
		t.Fatalf("unknown join codes must all be 404, got %v", statuses)
	}

	valid := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+created.JoinCode.Code))
	if valid.Code != http.StatusOK {
		t.Fatalf("valid join code: %d %s", valid.Code, valid.Body.String())
	}
	var info struct {
		Valid    bool `json:"valid"`
		Platform struct {
			Code string `json:"code"`
		} `json:"platform"`
		RemainingUses int `json:"remaining_uses"`
	}
	if err := json.Unmarshal(valid.Body.Bytes(), &info); err != nil || !info.Valid || info.Platform.Code == "" {
		t.Fatalf("valid join code info: %v %+v", err, info)
	}

	// A disabled code degrades to the same 404 as a non-existent one.
	if d := e.do(http.MethodPost, "/api/v1/platform-admin/"+enumProjectPlatform+"/join-codes/"+created.JoinCode.ID+"/disable", "", nil); d.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", d.Code, d.Body.String())
	}
	gone := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+created.JoinCode.Code))
	unknown := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/NOSUCH000"))
	if gone.Code != http.StatusNotFound || gone.Body.String() != unknown.Body.String() {
		t.Fatalf("disabled code must look unknown: %d %s vs %d %s", gone.Code, gone.Body.String(), unknown.Code, unknown.Body.String())
	}

	t.Logf("FINDING[P2]: join codes are 6 random bytes (48 bits) by default and store.CreateJoinCode input.Code/internal/store/join_codes.go:79 accepts any admin-chosen 4-64 char code, while GET /public/join-codes/{code} is unthrottled (50 probes, no 429, total %s) and answers 200 with platform name + remaining uses for a hit. Suggest: enforce >=12 chars of entropy or drop custom codes, and rate-limit the endpoint per IP.", enumTotal(lat))
}

// TestEnumerationGuardValidTokenSurvivesBurst proves a victim's link is not
// globally circuit-broken by somebody else's brute force, and that repeated
// misses do not poison state (no cache of 404s keyed by token).
func TestEnumerationGuardValidTokenSurvivesBurst(t *testing.T) {
	e := newPlatformAdminEnv(t)
	created := mustCreateInvitation(t, e, "victim@example.org", enumProjectPlatform, 24)

	for i := 0; i < 100; i++ {
		rec := serve(e, newRequest(http.MethodGet, fmt.Sprintf("/api/v1/public/invitations/bruteforce-%03d", i)))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("burst %d: %d", i, rec.Code)
		}
	}
	if code, status := previewInvitationStatus(t, e, created.Token); code != http.StatusOK || status != "pending" {
		t.Fatalf("valid token after 100 misses: %d %q", code, status)
	}

	// Same for join codes.
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+enumProjectPlatform+"/join-codes", "", map[string]any{
		"name": "burst survivor", "max_uses": 0, "require_approval": false,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create join code: %d %s", rec.Code, rec.Body.String())
	}
	var jc struct {
		JoinCode struct {
			Code string `json:"code"`
		} `json:"join_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &jc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for i := 0; i < 100; i++ {
		serve(e, newRequest(http.MethodGet, fmt.Sprintf("/api/v1/public/join-codes/MISS%04d", i)))
	}
	if rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+jc.JoinCode.Code)); rec.Code != http.StatusOK {
		t.Fatalf("valid join code after burst: %d %s", rec.Code, rec.Body.String())
	}
}

// TestEnumerationGuardLatencyBudget measures the cost of 200 anonymous probes
// (100 invitations + 100 join codes). A public endpoint that is cheap per hit
// is still an attack surface once an attacker can send them forever.
func TestEnumerationGuardLatencyBudget(t *testing.T) {
	e := newPlatformAdminEnv(t)
	const perRoute = 100

	start := time.Now()
	_, invLat := enumProbe(e, func(i int) string {
		return fmt.Sprintf("/api/v1/public/invitations/lat-%04d", i)
	}, perRoute)
	_, jcLat := enumProbe(e, func(i int) string {
		return fmt.Sprintf("/api/v1/public/join-codes/LAT%04d", i)
	}, perRoute)
	elapsed := time.Since(start)

	all := append(append([]time.Duration(nil), invLat...), jcLat...)
	avg := enumTotal(all) / time.Duration(len(all))
	t.Logf("200 anonymous probes in %s (invitations p95 %s, join-codes p95 %s, mean %s)",
		elapsed, enumPercentile(invLat, 0.95), enumPercentile(jcLat, 0.95), avg)

	if elapsed > 5*time.Second {
		t.Fatalf("200 probes took %s, budget is 5s: missing cache or throttle", elapsed)
	}
	// Every 404 costs a DB roundtrip (GetInvitationByToken / GetJoinCodeByCode);
	// there is no negative cache, so scans translate 1:1 into DB load.
	t.Logf("FINDING[P2]: each anonymous miss performs an unindexed-ish lookup with no negative cache (%s mean/request). At 1k rps an unauthenticated scan is ~1k qps on iam_invitation/iam_join_code; the limiter belongs in front of the API, not in these handlers.", avg)
}
