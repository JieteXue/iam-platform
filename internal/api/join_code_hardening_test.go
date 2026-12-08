package api

// Join-code anti-enumeration contract:
//
//  1. a join code is a bearer credential, so the secret carries >=128 bits and
//     an admin-chosen code must be 12-64 link-safe characters;
//  2. every unusable code (unknown / disabled / expired / exhausted) answers
//     the same 404 body, so probing cannot confirm that a guess was real;
//  3. re-submitting the same (code, email) is idempotent and does not write a
//     second JOIN_REGISTRATION_CREATED audit row.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const joinHardeningPlatform = enumProjectPlatform

func jchCreate(t *testing.T, e *platformAdminEnv, body map[string]any) (code string, id string) {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+joinHardeningPlatform+"/join-codes", "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create join code %v: %d %s", body, rec.Code, rec.Body.String())
	}
	out := decodeInto[struct {
		JoinCode struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		} `json:"join_code"`
	}](t, rec)
	return out.JoinCode.Code, out.JoinCode.ID
}

func jchPreview(e *platformAdminEnv, code string) (int, string) {
	rec := serve(e, newRequest(http.MethodGet, "/api/v1/public/join-codes/"+code))
	return rec.Code, rec.Body.String()
}

func TestJoinCodeHardeningEntropy(t *testing.T) {
	e := newPlatformAdminEnv(t)

	// Admin-chosen codes below 12 characters are refused with a clean 422.
	for _, code := range []string{"ab12", "ABCDEFGHIJK"} { // 4 and 11 chars
		rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+joinHardeningPlatform+"/join-codes", "", map[string]any{
			"name": "short", "code": code,
		})
		if rec.Code != http.StatusUnprocessableEntity || enumErrorCode(t, rec.Body.Bytes()) != "validation_failed" {
			t.Fatalf("%d-char code: want 422 validation_failed, got %d %s", len(code), rec.Code, rec.Body.String())
		}
	}

	// Out-of-alphabet characters are refused even at sufficient length.
	rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+joinHardeningPlatform+"/join-codes", "", map[string]any{
		"name": "bad chars", "code": "abcdefghij!!",
	})
	if rec.Code != http.StatusUnprocessableEntity || enumErrorCode(t, rec.Body.Bytes()) != "validation_failed" {
		t.Fatalf("non link-safe code: want 422 validation_failed, got %d %s", rec.Code, rec.Body.String())
	}

	// A 12-character code is the new floor and is upper-cased.
	code, _ := jchCreate(t, e, map[string]any{"name": "floor", "code": "join-code-12"})
	if code != "JOIN-CODE-12" {
		t.Fatalf("custom code must be upper-cased, got %q", code)
	}

	// The generated secret carries 128 bits: 32 upper-case hex characters.
	gen, _ := jchCreate(t, e, map[string]any{"name": "generated"})
	if len(gen) != 32 || !pubAbuseIsUpperHex(gen) {
		t.Fatalf("generated code must be 32 upper-case hex chars, got %q", gen)
	}
	gen2, _ := jchCreate(t, e, map[string]any{"name": "generated again"})
	if gen == gen2 {
		t.Fatalf("generated codes must not repeat: %q", gen)
	}
}

func TestJoinCodeHardeningUniform404(t *testing.T) {
	e := newPlatformAdminEnv(t)

	valid, _ := jchCreate(t, e, map[string]any{"name": "valid", "max_uses": 3})

	// A live code still answers 200 with the platform name for the signup page.
	if status, body := jchPreview(e, valid); status != http.StatusOK ||
		!strings.Contains(body, `"valid":true`) || !strings.Contains(body, "项目管理平台") {
		t.Fatalf("valid code preview: %d %s", status, body)
	}

	disabled, disabledID := jchCreate(t, e, map[string]any{"name": "disabled", "max_uses": 3})
	if rec := e.do(http.MethodPost, "/api/v1/platform-admin/"+joinHardeningPlatform+"/join-codes/"+disabledID+"/disable", "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}

	expired, expiredID := jchCreate(t, e, map[string]any{"name": "expired", "expires_in_hours": 1})
	exhausted, exhaustedID := jchCreate(t, e, map[string]any{"name": "exhausted", "max_uses": 1})
	for _, stmt := range []string{
		fmt.Sprintf(`UPDATE iam.iam_join_code SET expires_at = now() - interval '1 hour' WHERE id = '%s'`, expiredID),
		fmt.Sprintf(`UPDATE iam.iam_join_code SET used_count = 1 WHERE id = '%s'`, exhaustedID),
	} {
		if err := e.st.Exec(t.Context(), stmt); err != nil {
			t.Fatalf("seed state: %v", err)
		}
	}

	unknownStatus, unknownBody := jchPreview(e, "NOSUCHCODE000")
	if unknownStatus != http.StatusNotFound {
		t.Fatalf("unknown code: %d %s", unknownStatus, unknownBody)
	}
	for name, code := range map[string]string{"disabled": disabled, "expired": expired, "exhausted": exhausted} {
		status, body := jchPreview(e, code)
		if status != http.StatusNotFound || body != unknownBody {
			t.Fatalf("%s code must be indistinguishable from unknown: %d %s (unknown: %s)", name, status, body, unknownBody)
		}
	}

	// Registration is closed the same way for every unusable code.
	for name, code := range map[string]string{"disabled": disabled, "expired": expired, "exhausted": exhausted} {
		rec := e.do(http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "", map[string]any{
			"email": "late-" + name + "@example.org",
		})
		if rec.Code != http.StatusNotFound || rec.Body.String() != unknownBody {
			t.Fatalf("%s registration must answer the uniform 404: %d %s", name, rec.Code, rec.Body.String())
		}
	}
}

func TestJoinCodeHardeningAuditIdempotent(t *testing.T) {
	e := newPlatformAdminEnv(t)
	code, _ := jchCreate(t, e, map[string]any{"name": "idempotent", "max_uses": 5, "require_approval": false})

	register := func(email, name string) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, "/api/v1/public/join-codes/"+code+"/registrations", "", map[string]any{
			"email": email, "display_name": name,
		})
	}
	if rec := register("dup@example.org", "First"); rec.Code != http.StatusCreated {
		t.Fatalf("first registration: %d %s", rec.Code, rec.Body.String())
	}
	if rec := register("DUP@Example.ORG", "Second"); rec.Code != http.StatusCreated {
		t.Fatalf("duplicate registration: %d %s", rec.Code, rec.Body.String())
	}
	if n := auditCount(t, e, "JOIN_REGISTRATION_CREATED"); n != 1 {
		t.Fatalf("duplicate registration must not add an audit row, got %d", n)
	}
	if rec := register("other@example.org", "Other"); rec.Code != http.StatusCreated {
		t.Fatalf("second email registration: %d %s", rec.Code, rec.Body.String())
	}
	if n := auditCount(t, e, "JOIN_REGISTRATION_CREATED"); n != 2 {
		t.Fatalf("a distinct email must add its own audit row, got %d", n)
	}

	// The audit detail must not carry the code itself.
	rec := e.do(http.MethodGet, "/api/v1/audit-logs?limit=200&action=JOIN_REGISTRATION_CREATED", "", nil)
	if strings.Contains(rec.Body.String(), code) {
		t.Fatalf("audit trail leaked the join code verbatim: %s", rec.Body.String())
	}
}
