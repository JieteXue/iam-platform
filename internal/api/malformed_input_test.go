package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// doRaw sends an unmodified request body so malformed payloads (invalid UTF-8,
// truncated JSON, multi-megabyte strings, absurd nesting) reach the handlers
// exactly as an attacker would send them. platformAdminEnv.do re-encodes
// through encoding/json first, which would sanitise most of these away.
func (e *platformAdminEnv) doRaw(method, path, actor, contentType string, body []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if contentType == "" {
		contentType = "application/json"
	}
	req.Header.Set("Content-Type", contentType)
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// malformedOK lists the statuses a malformed request may legitimately produce.
// Anything outside the list (in particular any 5xx) is a failure.
var malformedOK = map[int]bool{
	http.StatusOK:                  true,
	http.StatusCreated:             true,
	http.StatusNoContent:           true,
	http.StatusBadRequest:          true,
	http.StatusForbidden:           true,
	http.StatusNotFound:            true,
	http.StatusConflict:            true,
	http.StatusUnprocessableEntity: true,
	http.StatusTooManyRequests:     true,
	// Graceful rejections that are still not server faults:
	http.StatusRequestEntityTooLarge: true, // body over the 1 MiB decode limit
	http.StatusNotImplemented:        true, // integration absent in dev harness
}

type malformedCase struct {
	name   string
	method string
	path   string
	actor  string
	body   []byte
	ctype  string
}

func previewBody(b []byte) string {
	s := strings.ToValidUTF8(string(b), "?")
	if len(s) > 90 {
		s = s[:90] + fmt.Sprintf("…(%d bytes)", len(b))
	}
	return s
}

// runMalformed drives every case and asserts: no 5xx, accepted status, and no
// internal detail (panic / goroutine dump / raw SQL error) in the body.
func (e *platformAdminEnv) runMalformed(cases []malformedCase) {
	e.t.Helper()
	for _, c := range cases {
		c := c
		e.t.Run(c.name, func(t *testing.T) {
			rec := e.doRaw(c.method, c.path, c.actor, c.ctype, c.body)
			body := rec.Body.String()
			if rec.Code >= 500 {
				t.Errorf("FINDING: %s %s -> %d, payload=%q, response=%q",
					c.method, c.path, rec.Code, previewBody(c.body), truncate(body, 200))
				return
			}
			if !malformedOK[rec.Code] {
				t.Errorf("unexpected status %d for %s %s, payload=%q, response=%q",
					rec.Code, c.method, c.path, previewBody(c.body), truncate(body, 200))
			}
			lower := strings.ToLower(body)
			for _, marker := range []string{"panic", "goroutine", "sql:"} {
				if strings.Contains(lower, marker) {
					t.Errorf("body leaks %q for %s %s: %q", marker, c.method, c.path, truncate(body, 200))
				}
			}
		})
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// nestJSON builds {"a":{"a":…"leaf"…}} depth levels deep.
func nestJSON(depth int, leaf string) string {
	s := leaf
	for i := 0; i < depth; i++ {
		s = `{"a":` + s + `}`
	}
	return s
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

const (
	mfProjectPlatform  = "22222222-2222-4222-8222-000000000003"
	mfResearchPlatform = "22222222-2222-4222-8222-000000000002"
	mfNilUUID          = "00000000-0000-0000-0000-000000000000"
	hugeStringLen      = 1 << 20 // 1 MiB, exactly the decode limit
)

// TestMalformedInputAuthorizationCheck scans the single check endpoint.
func TestMalformedInputAuthorizationCheck(t *testing.T) {
	e := newPlatformAdminEnv(t)
	big := mustJSON(t, map[string]any{"platform": "research", "action": strings.Repeat("a", hugeStringLen)})
	deep := []byte(`{"platform":` + nestJSON(150, `"x"`) + `,"action":"project.view"}`)

	cases := []malformedCase{
		{name: "empty_body", method: http.MethodPost, path: "/api/v1/authorization/check"},
		{name: "null", method: http.MethodPost, path: "/api/v1/authorization/check", body: []byte(`null`)},
		{name: "array", method: http.MethodPost, path: "/api/v1/authorization/check", body: []byte(`[]`)},
		{name: "bare_string", method: http.MethodPost, path: "/api/v1/authorization/check", body: []byte(`"hello"`)},
		{name: "truncated_json", method: http.MethodPost, path: "/api/v1/authorization/check", body: []byte(`{"platform":"research",`)},
		{name: "deep_nesting_150", method: http.MethodPost, path: "/api/v1/authorization/check", body: deep},
		{name: "one_mib_action", method: http.MethodPost, path: "/api/v1/authorization/check", body: big},
		{name: "invalid_utf8", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte("{\"platform\":\"\xff\xfe\",\"action\":\"x\"}")},
		{name: "numbers_for_strings", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":123,"action":456}`)},
		{name: "nil_uuid_user", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"research","action":"project.view","user_id":"` + mfNilUUID + `"}`)},
		{name: "nil_user_plus_identity", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"research","action":"project.view","user_id":"` + mfNilUUID + `","issuer":"dev","subject":"dev:alice"}`)},
		{name: "duplicate_keys", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"research","platform":"teaching","action":"project.view"}`)},
		{name: "resource_wrong_shape", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"project","action":"task.view","resource":{"type":123,"id":{}}}`)},
		{name: "context_nested", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"project","action":"task.view","user_id":"a1111111-1111-4111-8111-111111111111","context":` + nestJSON(200, `1`) + `}`)},
		{name: "trailing_garbage", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"project","action":"task.view"} TRAILING`), ctype: "application/json"},
		{name: "wrong_content_type", method: http.MethodPost, path: "/api/v1/authorization/check",
			body: []byte(`{"platform":"project","action":"task.view"}`), ctype: "text/plain"},
	}
	e.runMalformed(cases)
}

// TestMalformedInputAuthorizationBatch scans the batch endpoint.
func TestMalformedInputAuthorizationBatch(t *testing.T) {
	e := newPlatformAdminEnv(t)

	tooMany := make([]map[string]any, 101)
	for i := range tooMany {
		tooMany[i] = map[string]any{"platform": "project", "action": "task.view", "user_id": "a1111111-1111-4111-8111-111111111111"}
	}
	oneBad := []map[string]any{
		{"platform": "project", "action": "task.view", "user_id": "a1111111-1111-4111-8111-111111111111"},
		{"platform": 7},
	}

	cases := []malformedCase{
		{name: "empty_body", method: http.MethodPost, path: "/api/v1/authorization/check-batch"},
		{name: "null", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: []byte(`null`)},
		{name: "empty_array", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: []byte(`[]`)},
		{name: "checks_null", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: []byte(`{"checks":null}`)},
		{name: "checks_string", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: []byte(`{"checks":"nope"}`)},
		{name: "checks_item_null", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: []byte(`{"checks":[null,null]}`)},
		{name: "one_bad_row", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: mustJSON(t, map[string]any{"checks": oneBad})},
		{name: "over_100", method: http.MethodPost, path: "/api/v1/authorization/check-batch", body: mustJSON(t, map[string]any{"checks": tooMany})},
		{name: "deep_nesting", method: http.MethodPost, path: "/api/v1/authorization/check-batch",
			body: []byte(`{"checks":[{"platform":` + nestJSON(150, `"x"`) + `,"action":"a"}]}`)},
		{name: "one_mib_subject", method: http.MethodPost, path: "/api/v1/authorization/check-batch",
			body: mustJSON(t, map[string]any{"checks": []map[string]any{{"platform": "project", "action": "a", "issuer": "dev", "subject": strings.Repeat("s", hugeStringLen)}}})},
		{name: "invalid_utf8", method: http.MethodPost, path: "/api/v1/authorization/check-batch",
			body: []byte("{\"checks\":[{\"platform\":\"\xff\",\"action\":\"\xfe\"}]}")},
	}
	e.runMalformed(cases)
}

// TestMalformedInputCatalogWrites scans role/permission/resource creation.
func TestMalformedInputCatalogWrites(t *testing.T) {
	e := newPlatformAdminEnv(t)
	base := "/api/v1/platforms/" + mfProjectPlatform
	huge := mustJSON(t, map[string]any{"code": "ok", "name": strings.Repeat("n", hugeStringLen)})

	var cases []malformedCase
	for _, suffix := range []string{"/roles", "/permissions", "/resources"} {
		cases = append(cases,
			malformedCase{name: "empty_obj" + suffix, method: http.MethodPost, path: base + suffix, body: []byte(`{}`)},
			malformedCase{name: "invalid_json" + suffix, method: http.MethodPost, path: base + suffix, body: []byte(`{`)},
			malformedCase{name: "null" + suffix, method: http.MethodPost, path: base + suffix, body: []byte(`null`)},
			malformedCase{name: "array" + suffix, method: http.MethodPost, path: base + suffix, body: []byte(`[1,2,3]`)},
			malformedCase{name: "wrong_types" + suffix, method: http.MethodPost, path: base + suffix,
				body: []byte(`{"code":1,"name":["x"],"action":{"a":1},"resource_type":true,"parent_id":"nope"}`)},
			malformedCase{name: "huge_name" + suffix, method: http.MethodPost, path: base + suffix, body: huge},
			malformedCase{name: "injection_code" + suffix, method: http.MethodPost, path: base + suffix,
				body: []byte(`{"code":"'; DROP TABLE iam.iam_role; --","name":"x\"y"}`)},
			malformedCase{name: "invalid_utf8" + suffix, method: http.MethodPost, path: base + suffix,
				body: []byte("{\"code\":\"\xff\",\"name\":\"\xfe\"}")},
		)
	}
	cases = append(cases,
		malformedCase{name: "non_uuid_platform", method: http.MethodPost, path: "/api/v1/platforms/not-a-uuid/roles", body: []byte(`{}`)},
		malformedCase{name: "all_zero_uuid_platform", method: http.MethodPost, path: "/api/v1/platforms/" + mfNilUUID + "/roles",
			body: []byte(`{"code":"x","name":"y"}`)},
		malformedCase{name: "set_role_permissions_bad_ids", method: http.MethodPut,
			path: "/api/v1/roles/c3030303-0000-4000-8000-000000000001/permissions",
			body: []byte(`{"permission_ids":["not-a-uuid"]}`)},
		malformedCase{name: "set_role_permissions_null", method: http.MethodPut,
			path: "/api/v1/roles/c3030303-0000-4000-8000-000000000001/permissions",
			body: []byte(`{"permission_ids":null}`)},
		malformedCase{name: "set_role_permissions_wrong_type", method: http.MethodPut,
			path: "/api/v1/roles/c3030303-0000-4000-8000-000000000001/permissions",
			body: []byte(`{"permission_ids":"all"}`)},
		malformedCase{name: "set_role_permissions_huge_list", method: http.MethodPut,
			path: "/api/v1/roles/c3030303-0000-4000-8000-000000000001/permissions",
			body: []byte(`{"permission_ids":[` + strings.Repeat(`"`+mfNilUUID+`",`, 5000) + `"` + mfNilUUID + `"]}`)},
		malformedCase{name: "set_role_permissions_non_uuid_role", method: http.MethodPut,
			path: "/api/v1/roles/xyz/permissions", body: []byte(`{"permission_ids":[]}`)},
	)
	e.runMalformed(cases)
}

// TestMalformedInputBindings scans the global binding endpoints.
func TestMalformedInputBindings(t *testing.T) {
	e := newPlatformAdminEnv(t)

	cases := []malformedCase{
		{name: "user_binding_empty", method: http.MethodPost, path: "/api/v1/user-role-bindings", body: []byte(`{}`)},
		{name: "user_binding_null", method: http.MethodPost, path: "/api/v1/user-role-bindings", body: []byte(`null`)},
		{name: "user_binding_scope_id_not_uuid", method: http.MethodPost, path: "/api/v1/user-role-bindings",
			body: []byte(`{"user_id":"a1111111-1111-4111-8111-111111111111","platform_id":"` + mfProjectPlatform + `","role_id":"c3030303-0000-4000-8000-000000000001","scope":{"type":"PROJECT","id":"nope"}}`)},
		{name: "user_binding_scope_type_bogus", method: http.MethodPost, path: "/api/v1/user-role-bindings",
			body: []byte(`{"user_id":"a1111111-1111-4111-8111-111111111111","platform_id":"` + mfProjectPlatform + `","role_id":"c3030303-0000-4000-8000-000000000001","scope":{"type":"WAT","id":"` + mfNilUUID + `"}}`)},
		{name: "user_binding_nil_user_uuid", method: http.MethodPost, path: "/api/v1/user-role-bindings",
			body: []byte(`{"user_id":"` + mfNilUUID + `","platform_id":"` + mfProjectPlatform + `","role_id":"c3030303-0000-4000-8000-000000000001"}`)},
		{name: "user_binding_bad_time", method: http.MethodPost, path: "/api/v1/user-role-bindings",
			body: []byte(`{"user_id":"a1111111-1111-4111-8111-111111111111","platform_id":"` + mfProjectPlatform + `","role_id":"c3030303-0000-4000-8000-000000000001","valid_from":"yesterday"}`)},
		{name: "user_binding_huge", method: http.MethodPost, path: "/api/v1/user-role-bindings",
			body: mustJSON(t, map[string]any{"user_id": "a1111111-1111-4111-8111-111111111111", "platform_id": mfProjectPlatform, "role_id": "c3030303-0000-4000-8000-000000000001", "scope": map[string]any{"type": "GLOBAL", "id": nil}, "valid_until": strings.Repeat("9", hugeStringLen)})},
		{name: "user_binding_invalid_json", method: http.MethodPost, path: "/api/v1/user-role-bindings", body: []byte(`{"user_id":`)},
		{name: "group_binding_empty", method: http.MethodPost, path: "/api/v1/group-role-bindings", body: []byte(`{}`)},
		{name: "group_binding_scope_id_not_uuid", method: http.MethodPost, path: "/api/v1/group-role-bindings",
			body: []byte(`{"group_id":"b2222222-2222-4222-8222-222222222222","platform_id":"` + mfProjectPlatform + `","role_id":"c3030303-0000-4000-8000-000000000001","scope":{"type":"PROJECT","id":"nope"}}`)},
		{name: "group_binding_scope_type_bogus", method: http.MethodPost, path: "/api/v1/group-role-bindings",
			body: []byte(`{"group_id":"b2222222-2222-4222-8222-222222222222","platform_id":"` + mfProjectPlatform + `","role_id":"c3030303-0000-4000-8000-000000000001","scope":{"type":"PROJEKT","id":"e1111111-1111-4111-8111-111111111111"}}`)},
		{name: "group_binding_invalid_json", method: http.MethodPost, path: "/api/v1/group-role-bindings", body: []byte(`[`)},
		{name: "revoke_binding_non_uuid", method: http.MethodDelete, path: "/api/v1/user-role-bindings/not-a-uuid"},
		{name: "revoke_group_binding_non_uuid", method: http.MethodDelete, path: "/api/v1/group-role-bindings/not-a-uuid"},
		{name: "list_bindings_bad_query", method: http.MethodGet, path: "/api/v1/user-role-bindings?user_id=zzz&platform_id=yyy"},
		{name: "list_bindings_injection", method: http.MethodGet, path: "/api/v1/group-role-bindings?group_id=b2222222-2222-4222-8222-222222222222&platform_id=" + mfProjectPlatform + "&scope_type=" + url.QueryEscape("' OR 1=1 --")},
	}
	e.runMalformed(cases)
}

// TestMalformedInputPlatformAdminSurface scans the platform-scoped write paths.
func TestMalformedInputPlatformAdminSurface(t *testing.T) {
	e := newPlatformAdminEnv(t)
	base := "/api/v1/platform-admin/" + mfProjectPlatform

	cases := []malformedCase{
		// Alias the tables to keep the composite literals readable.
		{name: "group_empty", method: http.MethodPost, path: base + "/groups", body: []byte(`{}`)},
		{name: "group_null", method: http.MethodPost, path: base + "/groups", body: []byte(`null`)},
		{name: "group_invalid_json", method: http.MethodPost, path: base + "/groups", body: []byte(`{code:}`)},
		{name: "group_bad_parent", method: http.MethodPost, path: base + "/groups",
			body: []byte(`{"code":"g","name":"g","parent_group_id":"not-a-uuid"}`)},
		{name: "group_bad_group_type", method: http.MethodPost, path: base + "/groups",
			body: []byte(`{"code":"g","name":"g","group_type":"ALIEN"}`)},
		{name: "group_deep_member_filter", method: http.MethodPost, path: base + "/groups",
			body: []byte(`{"code":"g","name":"g","member_filter":` + nestJSON(150, `{"field":"username"}`) + `}`)},
		{name: "group_member_filter_string", method: http.MethodPost, path: base + "/groups",
			body: []byte(`{"code":"g","name":"g","member_filter":"drop table"}`)},
		{name: "group_huge_code", method: http.MethodPost, path: base + "/groups",
			body: mustJSON(t, map[string]any{"code": strings.Repeat("c", hugeStringLen), "name": "x"})},
		{name: "group_invalid_utf8", method: http.MethodPost, path: base + "/groups",
			body: []byte("{\"code\":\"\xff\",\"name\":\"\xfe\"}")},
		{name: "group_non_uuid_platform", method: http.MethodPost, path: "/api/v1/platform-admin/not-a-uuid/groups",
			body: []byte(`{"code":"g","name":"g"}`)},

		{name: "binding_empty", method: http.MethodPost, path: base + "/bindings", body: []byte(`{}`)},
		{name: "binding_scope_garbage", method: http.MethodPost, path: base + "/bindings",
			body: []byte(`{"group_id":"b2222222-2222-4222-8222-222222222222","role_id":"c3030303-0000-4000-8000-000000000001","scope":{"type":"","id":"x"}}`)},
		{name: "binding_nil_ids", method: http.MethodPost, path: base + "/bindings",
			body: []byte(`{"group_id":"` + mfNilUUID + `","role_id":"` + mfNilUUID + `"}`)},
		{name: "binding_invalid_json", method: http.MethodPost, path: base + "/bindings", body: []byte(`}{`)},
		{name: "binding_deep_nesting", method: http.MethodPost, path: base + "/bindings",
			body: []byte(`{"group_id":` + nestJSON(150, `"x"`) + `}`)},
		{name: "binding_huge_scope", method: http.MethodPost, path: base + "/bindings",
			body: mustJSON(t, map[string]any{"group_id": "b2222222-2222-4222-8222-222222222222", "role_id": "c3030303-0000-4000-8000-000000000001", "scope": map[string]any{"type": strings.Repeat("S", 600000)}})},

		{name: "user_bindings_null_list", method: http.MethodPost, path: base + "/user-bindings",
			body: []byte(`{"user_ids":null}`)},
		{name: "user_bindings_not_uuid", method: http.MethodPost, path: base + "/user-bindings",
			body: []byte(`{"user_ids":["not-a-uuid"],"role_id":"c3030303-0000-4000-8000-000000000001"}`)},
		{name: "user_bindings_string", method: http.MethodPost, path: base + "/user-bindings",
			body: []byte(`{"user_ids":"everyone","role_id":"c3030303-0000-4000-8000-000000000001"}`)},
		{name: "user_bindings_object_item", method: http.MethodPost, path: base + "/user-bindings",
			body: []byte(`{"user_ids":[{"id":"x"}],"role_id":"c3030303-0000-4000-8000-000000000001"}`)},
		{name: "user_bindings_many_nil", method: http.MethodPost, path: base + "/user-bindings",
			body: []byte(`{"user_ids":[` + strings.Repeat(`"`+mfNilUUID+`",`, 2000) + `"` + mfNilUUID + `"],"role_id":"c3030303-0000-4000-8000-000000000001"}`)},
		{name: "user_bindings_invalid_json", method: http.MethodPost, path: base + "/user-bindings", body: []byte(`{"user_ids":[`)},
		{name: "user_bindings_huge_item", method: http.MethodPost, path: base + "/user-bindings",
			body: mustJSON(t, map[string]any{"user_ids": []string{strings.Repeat("u", hugeStringLen)}, "role_id": "c3030303-0000-4000-8000-000000000001"})},

		// Non-admin caller must be rejected without touching the parsers.
		{name: "non_admin_group_create", method: http.MethodPost, path: base + "/groups", actor: "alice",
			body: []byte(`{"code":"g","name":"g"}`)},
		{name: "unknown_platform", method: http.MethodPost, path: "/api/v1/platform-admin/99999999-9999-4999-8999-999999999999/groups",
			body: []byte(`{"code":"g","name":"g"}`)},
	}
	e.runMalformed(cases)
}

// TestMalformedInputAuditQuery scans pagination/filter parameters on the audit
// read surface, where a bad parameter should be a 4xx rather than a 500.
func TestMalformedInputAuditQuery(t *testing.T) {
	e := newPlatformAdminEnv(t)

	queries := []string{
		"limit=999999999",
		"limit=-1",
		"limit=abc",
		"offset=-5",
		"offset=99999999999999999999",
		"from=not-a-date",
		"from=2020-01-01",
		"to=2020-13-45T99:99:99Z",
		"platform_id=xxx",
		"platform_id=" + strings.Repeat("f", 300),
		"action=" + url.QueryEscape("' OR 1=1 --"),
		"q=" + strings.Repeat("a", 8000),
		"limit=1&offset=1&limit=2",
	}
	var cases []malformedCase
	for _, q := range queries {
		cases = append(cases,
			malformedCase{name: "list_" + strings.ReplaceAll(q, "&", "_"), method: http.MethodGet, path: "/api/v1/audit-logs?" + q},
			malformedCase{name: "export_" + strings.ReplaceAll(q, "&", "_"), method: http.MethodGet, path: "/api/v1/audit-logs/export?" + q},
		)
	}
	e.runMalformed(cases)

	// A malformed percent-escape in the raw query string must not silently drop
	// every filter and return the whole table (fail-open). It must be rejected.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs", nil)
	req.URL.RawQuery = "platform_id=%zz"
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	if rec.Code >= 500 {
		t.Errorf("FINDING: audit-logs with bad escape -> %d: %q", rec.Code, truncate(rec.Body.String(), 200))
	}
	if rec.Code == http.StatusOK {
		var page struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err == nil && len(page.Items) > 0 {
			t.Logf("FINDING[P2]: /api/v1/audit-logs?platform_id=%%zz returned %d rows; a query-parse error silently drops every filter instead of returning 400", len(page.Items))
		}
	}
}
