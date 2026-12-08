package api

// public_abuse_test.go measures the anti-abuse properties of the anonymous
// secret endpoints:
//
//	GET  /api/v1/public/invitations/{token}
//	GET  /api/v1/public/join-codes/{code}
//	POST /api/v1/public/join-codes/{code}/registrations
//
// Nothing here changes production behaviour. The tests pin what an
// unauthenticated prober can learn today (entropy floor, 429 presence, quota
// disclosure) and prove the write path is idempotent and immune to a global
// circuit breaker. Anything that looks wrong is reported as FINDING[...] and
// asserted as-is so the contract is explicit until a fix lands.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const pubAbusePlatform = enumProjectPlatform

type pubAbuseCode struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	MaxUses   int    `json:"max_uses"`
	UsedCount int    `json:"used_count"`
}

type pubAbuseInfoBody struct {
	Valid           bool   `json:"valid"`
	Code            string `json:"code"`
	Name            string `json:"name"`
	RemainingUses   int    `json:"remaining_uses"`
	RequireApproval bool   `json:"require_approval"`
	Platform        struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"platform"`
}

type pubAbuseRegistration struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Status      string `json:"status"`
}

func pubAbuseCreateCode(t *testing.T, e *platformAdminEnv, body map[string]any) pubAbuseCode {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+pubAbusePlatform+"/join-codes", "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create join code %v: %d %s", body, rec.Code, rec.Body.String())
	}
	return decodeInto[struct {
		JoinCode pubAbuseCode `json:"join_code"`
	}](t, rec).JoinCode
}

func pubAbuseInfo(t *testing.T, e *platformAdminEnv, code string) (int, pubAbuseInfoBody) {
	t.Helper()
	rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+code))
	if rec.Code != http.StatusOK {
		return rec.Code, pubAbuseInfoBody{}
	}
	return rec.Code, decodeInto[pubAbuseInfoBody](t, rec)
}

func pubAbuseRegister(t *testing.T, e *platformAdminEnv, code, email, displayName string) (int, pubAbuseRegistration, string) {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "", map[string]any{
		"email": email, "display_name": displayName,
	})
	if rec.Code != http.StatusCreated {
		return rec.Code, pubAbuseRegistration{}, rec.Body.String()
	}
	out := decodeInto[struct {
		Registration pubAbuseRegistration `json:"registration"`
		Next         string               `json:"next"`
	}](t, rec)
	return rec.Code, out.Registration, out.Next
}

func pubAbuseIsUpperHex(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789ABCDEF", r) {
			return false
		}
	}
	return s != ""
}

// TestPublicAbuseJoinCodeEntropy locks the strength of join-code secrets.
// A join code is a bearer credential that grants platform roles, so its
// length and alphabet are the only thing standing between an anonymous
// prober and a membership.
func TestPublicAbuseJoinCodeEntropy(t *testing.T) {
	e := newPlatformAdminEnv(t)

	// Admin-chosen codes must carry enough entropy; 4 characters is refused.
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+pubAbusePlatform+"/join-codes", "", map[string]any{
		"name": "short custom", "code": "ab12", "max_uses": 5,
	})
	if rec.Code != http.StatusUnprocessableEntity || enumErrorCode(t, rec.Body.Bytes()) != "validation_failed" {
		t.Fatalf("4-char custom code: want 422 validation_failed, got %d %s", rec.Code, rec.Body.String())
	}

	// A 12-character custom code is accepted and stored upper-case.
	custom := pubAbuseCreateCode(t, e, map[string]any{"name": "custom", "code": "custom-code-1", "max_uses": 5})
	if custom.Code != "CUSTOM-CODE-1" {
		t.Fatalf("custom code must be upper-cased on write, got %q", custom.Code)
	}

	// Hard bounds still exist below 12 and above 64.
	rec = e.do(http.MethodPost, "/api/v1/platform-admin/"+pubAbusePlatform+"/join-codes", "", map[string]any{
		"name": "too short", "code": "abc",
	})
	if rec.Code != http.StatusUnprocessableEntity || enumErrorCode(t, rec.Body.Bytes()) != "validation_failed" {
		t.Fatalf("3-char code: want 422 validation_failed, got %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodPost, "/api/v1/platform-admin/"+pubAbusePlatform+"/join-codes", "", map[string]any{
		"name": "too long", "code": strings.Repeat("A", 65),
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("65-char code: want 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Omitting the code generates 32 upper-case hex characters (16 random bytes
	// = 128 bits).
	gen := pubAbuseCreateCode(t, e, map[string]any{"name": "generated"})
	if len(gen.Code) != 32 || !pubAbuseIsUpperHex(gen.Code) {
		t.Fatalf("generated code must be 32 upper-case hex chars, got %q", gen.Code)
	}
	if gen.Code == custom.Code {
		t.Fatalf("generated code collides with a previous one: %q", gen.Code)
	}

	// code is UNIQUE, so an explicit duplicate must conflict rather than fork.
	rec = e.do(http.MethodPost, "/api/v1/platform-admin/"+pubAbusePlatform+"/join-codes", "", map[string]any{
		"name": "duplicate", "code": custom.Code,
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate explicit code: want 409, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestPublicAbuseProbeDistribution sends 60 bogus requests at each anonymous
// endpoint and records the status mix and p95. The edge (nginx) is supposed to
// be the throttle; this proves the Go handler itself never answers 429.
func TestPublicAbuseProbeDistribution(t *testing.T) {
	e := newPlatformAdminEnv(t)
	const attempts = 60

	invStatus, invLat := enumProbe(e, func(i int) string {
		return fmt.Sprintf("/api/v1/public/invitations/abuse-%02d-%s", i, strings.Repeat("y", 20))
	}, attempts)
	jcStatus, jcLat := enumProbe(e, func(i int) string {
		return fmt.Sprintf("/api/v1/public/join-codes/ABUSE%03d", i)
	}, attempts)

	t.Logf("60 invalid probes per endpoint: invitations=%v (p50 %s, p95 %s) join-codes=%v (p50 %s, p95 %s)",
		invStatus, enumPercentile(invLat, 0.5), enumPercentile(invLat, 0.95),
		jcStatus, enumPercentile(jcLat, 0.5), enumPercentile(jcLat, 0.95))

	if invStatus[http.StatusNotFound] != attempts || jcStatus[http.StatusNotFound] != attempts {
		t.Fatalf("unknown secrets must be a uniform 404, got invitations=%v join-codes=%v", invStatus, jcStatus)
	}
	if invStatus[http.StatusTooManyRequests] != 0 || jcStatus[http.StatusTooManyRequests] != 0 {
		t.Fatalf("handler-level 429 appeared; if a limiter moved into the API update this expectation: %v / %v", invStatus, jcStatus)
	}

	// Within one endpoint every miss must be byte-identical (no incremental oracle).
	a := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/MISSAAAA"))
	b := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/MISSBBBB"))
	if a.Body.String() != b.Body.String() {
		t.Fatalf("join-code misses differ:\n %s\n %s", a.Body.String(), b.Body.String())
	}

	// Cost of a scan: 120 DB roundtrips, no negative cache, no app throttle.
	t.Logf("FINDING[P2]: no 429 at the Go layer; the only rate limit is nginx (deployment/prod/install.sh: limit_req_zone rate=60r/m burst=20 nodelay on ^/api/v1/public/(invitations|join-codes)/). Anything that reaches the API directly (loopback :18080, future ingress) is unthrottled and each miss is one indexed SELECT.")
}

// TestPublicAbuseRegistrationIdempotency proves that re-submitting the same
// email for the same code converges on one registration row, no matter the
// case of the address or the display name, and never consumes a use.
func TestPublicAbuseRegistrationIdempotency(t *testing.T) {
	e := newPlatformAdminEnv(t)
	code := pubAbuseCreateCode(t, e, map[string]any{"name": "idempotent", "max_uses": 5, "require_approval": false})

	status1, first, next1 := pubAbuseRegister(t, e, code.Code, "dup@example.org", "First Name")
	if status1 != http.StatusCreated || next1 != "login" {
		t.Fatalf("first registration: %d next=%q", status1, next1)
	}
	// Same address in a different case and a new display name.
	status2, second, _ := pubAbuseRegister(t, e, code.Code, "DUP@Example.ORG", "Second Name")
	if status2 != http.StatusCreated {
		t.Fatalf("second registration: %d (must be idempotent, not an error)", status2)
	}
	if first.ID != second.ID {
		t.Fatalf("same (code,email) must return the same registration: %s vs %s", first.ID, second.ID)
	}
	if second.Email != "dup@example.org" || second.DisplayName != "Second Name" || second.Status != "pending" {
		t.Fatalf("second registration must lower-case email and refresh display name: %+v", second)
	}

	// Different display name, different email → a separate registration.
	if _, third, _ := pubAbuseRegister(t, e, code.Code, "other@example.org", "First Name"); third.ID == first.ID {
		t.Fatalf("different email must not collapse into the first row")
	}

	// Exactly two rows for this code, and no use consumed by registering.
	rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+pubAbusePlatform+"/join-registrations", "", nil)
	regs := decodeInto[struct {
		Items []pubAbuseRegistration `json:"items"`
	}](t, rec)
	var mine int
	for _, r := range regs.Items {
		if strings.EqualFold(r.Email, "dup@example.org") || strings.EqualFold(r.Email, "other@example.org") {
			mine++
		}
	}
	if mine != 2 {
		t.Fatalf("expected 2 registrations for the two addresses, got %d (%+v)", mine, regs.Items)
	}
	_, info := pubAbuseInfo(t, e, code.Code)
	if info.RemainingUses != 5 {
		t.Fatalf("registering must not consume uses, remaining=%d", info.RemainingUses)
	}

	// The de-duplicated re-submission must not emit a second audit row.
	if n := auditCount(t, e, "JOIN_REGISTRATION_CREATED"); n != 2 {
		t.Fatalf("expected 2 JOIN_REGISTRATION_CREATED rows (one per distinct email), got %d", n)
	}
}

// TestPublicAbuseExhaustedCodeDisclosure checks whether running out of uses
// turns a code into the same opaque 404 an unknown code gets.
func TestPublicAbuseExhaustedCodeDisclosure(t *testing.T) {
	e := newPlatformAdminEnv(t)
	code := pubAbuseCreateCode(t, e, map[string]any{"name": "one shot", "max_uses": 1, "require_approval": true})

	if status, info := pubAbuseInfo(t, e, code.Code); status != http.StatusOK || !info.Valid || info.RemainingUses != 1 {
		t.Fatalf("fresh code: %d %+v", status, info)
	}

	wpExec(t, e, `UPDATE iam.iam_join_code SET used_count = 1 WHERE id = '%s'`, code.ID)

	// Exhausted, disabled, expired and unknown must be indistinguishable.
	exhausted := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+code.Code))
	unknown := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/NEVEREXISTED"))
	if exhausted.Code != http.StatusNotFound || unknown.Code != http.StatusNotFound {
		t.Fatalf("exhausted/unknown preview: %d / %d", exhausted.Code, unknown.Code)
	}
	if exhausted.Body.String() != unknown.Body.String() {
		t.Fatalf("exhausted code must look unknown:\n %s\n %s", exhausted.Body.String(), unknown.Body.String())
	}

	regStatus, _, body := pubAbuseRegister(t, e, code.Code, "late@example.org", "Late")
	if regStatus != http.StatusNotFound {
		t.Fatalf("registration on exhausted code: want 404, got %d %s", regStatus, body)
	}
	unknownStatus, _, unknownBody := pubAbuseRegister(t, e, "NEVEREXISTED", "late@example.org", "Late")
	if unknownStatus != http.StatusNotFound {
		t.Fatalf("registration on unknown code: want 404, got %d %s", unknownStatus, unknownBody)
	}
}

// TestPublicAbuseBurstKeepsValidSecrets proves a victim's live invitation and
// join code keep working after somebody else's 120-request scan. There is no
// global circuit breaker and no negative cache keyed by secret.
func TestPublicAbuseBurstKeepsValidSecrets(t *testing.T) {
	e := newPlatformAdminEnv(t)
	invite := mustCreateInvitation(t, e, "burst-victim@example.org", pubAbusePlatform, 24)
	code := pubAbuseCreateCode(t, e, map[string]any{"name": "burst victim", "max_uses": 2, "require_approval": false})

	for i := 0; i < 60; i++ {
		if rec := serve(e, newRequest(http.MethodGet, fmt.Sprintf("/api/v1/public/invitations/flood-%02d", i))); rec.Code != http.StatusNotFound {
			t.Fatalf("invitation flood %d: %d", i, rec.Code)
		}
		if rec := serve(e, newRequest(http.MethodGet, fmt.Sprintf("/api/v1/public/join-codes/FLOOD%02d", i))); rec.Code != http.StatusNotFound {
			t.Fatalf("join-code flood %d: %d", i, rec.Code)
		}
	}

	if status, state := previewInvitationStatus(t, e, invite.Token); status != http.StatusOK || state != "pending" {
		t.Fatalf("valid invitation after 120 misses: %d %q", status, state)
	}
	if status, info := pubAbuseInfo(t, e, code.Code); status != http.StatusOK || !info.Valid || info.RemainingUses != 2 {
		t.Fatalf("valid join code after 120 misses: %d %+v", status, info)
	}
	if status, reg, _ := pubAbuseRegister(t, e, code.Code, "burst-victim@example.org", "Victim"); status != http.StatusCreated || reg.Status != "pending" {
		t.Fatalf("registration after the flood: %d %+v", status, reg)
	}
}
