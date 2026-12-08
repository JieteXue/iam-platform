package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/scim"
)

// Deep SCIM tests: filter parsing edges, PATCH semantics, soft-delete
// idempotency, uniqueness conflicts and pagination bounds. The lifecycle happy
// paths live in scim_test.go; these pin the *edges* so drift is caught.

func decodeSCIMErrorType(t *testing.T, body []byte) string {
	t.Helper()
	var e scim.Error
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("decode scim error %q: %v", string(body), err)
	}
	if len(e.Schemas) != 1 || e.Schemas[0] != scim.SchemaError {
		t.Fatalf("error doc schemas = %v", e.Schemas)
	}
	return e.Type
}

// --- 1. filter parsing ------------------------------------------------------

func TestSCIMDeepFilter(t *testing.T) {
	env := newSCIMEnv(t)

	type c struct {
		name   string
		path   string
		status int
		total  int // -1 = don't check
	}
	cases := []c{
		{"userName eq", scimBase + "/Users?filter=" + scimQueryEscape(`userName eq "alice"`), 200, 1},
		{"emails.value eq", scimBase + "/Users?filter=" + scimQueryEscape(`emails.value eq "BOB@example.edu"`), 200, 1},
		// Unsupported operators are rejected, not silently ignored.
		{"co operator", scimBase + "/Users?filter=" + scimQueryEscape(`displayName co "张"`), 400, -1},
		{"sw operator", scimBase + "/Users?filter=" + scimQueryEscape(`userName sw "al"`), 400, -1},
		// Unknown attribute -> invalidFilter.
		{"unknown attribute", scimBase + "/Users?filter=" + scimQueryEscape(`employeeId eq "X1"`), 400, -1},
		// Missing value.
		{"empty value", scimBase + "/Users?filter=" + scimQueryEscape(`userName eq `), 400, -1},
		// Unbalanced quotes: strconv.Unquote fails -> invalidFilter.
		{"unbalanced quote", scimBase + "/Users?filter=" + scimQueryEscape(`userName eq "alice`), 400, -1},
		// Parenthesised value is treated as a *literal* (lenient unquote): no
		// SCIM grammar enforcement, empty result instead of 400.
		{"parenthesised value", scimBase + "/Users?filter=" + scimQueryEscape(`userName eq ("alice")`), 200, 0},
		// SQL injection payload must be a literal, never a predicate.
		{"sql injection", scimBase + "/Users?filter=" + scimQueryEscape(`userName eq "alice' OR '1'='1"`), 200, 0},
		// Overlong expression must not 500.
		{"overlong value", scimBase + "/Users?filter=" + scimQueryEscape(`userName eq "`+strings.Repeat("a", 4000)+`"`), 200, 0},
		// Groups only accept displayName eq.
		{"group displayName eq", scimBase + "/Groups?filter=" + scimQueryEscape(`displayName eq "研发人员"`), 200, 1},
		{"group userName rejected", scimBase + "/Groups?filter=" + scimQueryEscape(`userName eq "alice"`), 400, -1},
		{"group co rejected", scimBase + "/Groups?filter=" + scimQueryEscape(`displayName co "研发"`), 400, -1},
		{"group unknown attr", scimBase + "/Groups?filter=" + scimQueryEscape(`id eq "x"`), 400, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.do(http.MethodGet, tc.path, "", nil)
			scimRequireStatus(t, rec, tc.status)
			if tc.status == 400 {
				if got := decodeSCIMErrorType(t, rec.Body.Bytes()); got != "invalidFilter" {
					t.Fatalf("error type = %q, want invalidFilter; body=%s", got, rec.Body.String())
				}
				return
			}
			if tc.total < 0 {
				return
			}
			list := decodeSCIMBody[scimListEnvelope](t, rec)
			if list.TotalResults != tc.total {
				t.Fatalf("totalResults = %d, want %d; body=%s", list.TotalResults, tc.total, rec.Body.String())
			}
		})
	}

	// FINDING[P3]: `userName eq ("alice")` is accepted as a literal value
	// instead of invalidFilter; harmless (parameterised scan) but off-spec.
}

// --- 2. PATCH semantics -----------------------------------------------------

func TestSCIMDeepPatch(t *testing.T) {
	env := newSCIMEnv(t)
	alice := mustSCIMUserID(t, env, "alice")

	// replace emails via a multi-valued qualified path.
	rec := env.do(http.MethodPatch, scimBase+"/Users/"+alice, "", map[string]any{
		"schemas": []string{scim.SchemaPatchOp},
		"Operations": []map[string]any{
			{"op": "replace", "path": `emails[type eq "work"].value`, "value": "alice.work@example.edu"},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	u := decodeSCIMBody[scim.User](t, rec)
	if len(u.Emails) != 1 || u.Emails[0].Value != "alice.work@example.edu" {
		t.Fatalf("emails after qualified replace = %+v", u.Emails)
	}

	// Path-less replace with a partial object.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+alice, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "replace", "value": map[string]any{"displayName": "Alice Deep", "active": true}},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	if u = decodeSCIMBody[scim.User](t, rec); u.DisplayName != "Alice Deep" || !u.Active {
		t.Fatalf("object replace = %+v", u)
	}

	// add/remove are not supported on /Users.
	for _, op := range []string{"add", "remove"} {
		rec = env.do(http.MethodPatch, scimBase+"/Users/"+alice, "", map[string]any{
			"Operations": []map[string]any{{"op": op, "path": "displayName", "value": "x"}},
		})
		scimRequireStatus(t, rec, http.StatusBadRequest)
	}

	// Illegal path -> invalidPath error body.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+alice, "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "nickName", "value": "x"}},
	})
	scimRequireStatus(t, rec, http.StatusBadRequest)
	if got := decodeSCIMErrorType(t, rec.Body.Bytes()); got != "invalidPath" {
		t.Fatalf("error type = %q, want invalidPath; body=%s", got, rec.Body.String())
	}

	// PATCH on a non-existent resource is 404 (not 500/400).
	missing := uuid.New().String()
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+missing, "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "displayName", "value": "x"}},
	})
	scimRequireStatus(t, rec, http.StatusNotFound)
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+missing, "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "displayName", "value": "x"}},
	})
	scimRequireStatus(t, rec, http.StatusNotFound)

	// Group: duplicate add is idempotent, remove of a non-member is a no-op.
	rec = env.do(http.MethodPost, scimBase+"/Groups", "", map[string]any{"displayName": "Deep Patch Group"})
	scimRequireStatus(t, rec, http.StatusCreated)
	group := decodeSCIMBody[scim.Group](t, rec)

	bob := mustSCIMUserID(t, env, "bob")
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": bob}, {"value": bob}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	group = decodeSCIMBody[scim.Group](t, rec)
	if len(group.Members) != 1 {
		t.Fatalf("duplicate add produced %d members: %+v", len(group.Members), group.Members)
	}

	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "remove", "path": `members[value eq "` + mustSCIMUserID(t, env, "carol") + `"]`},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)

	// Adding a disabled user is rejected with a SCIM error (400), not 500.
	rec = env.do(http.MethodPatch, scimBase+"/Users/"+bob, "", map[string]any{
		"Operations": []map[string]any{{"op": "replace", "path": "active", "value": false}},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+group.ID, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": bob}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusBadRequest)
}

// --- 3. soft delete ---------------------------------------------------------

func TestSCIMDeepSoftDelete(t *testing.T) {
	env := newSCIMEnv(t)
	alice := mustSCIMUserID(t, env, "alice")

	// DELETE /Users disables; a second DELETE is still 204 (idempotent).
	for i := 0; i < 2; i++ {
		rec := env.do(http.MethodDelete, scimBase+"/Users/"+alice, "", nil)
		scimRequireStatus(t, rec, http.StatusNoContent)
	}
	rec := env.do(http.MethodGet, scimBase+"/Users/"+alice, "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	if u := decodeSCIMBody[scim.User](t, rec); u.Active {
		t.Fatalf("disabled user still active: %+v", u)
	}

	// Disabled users are still returned by /Users (only Active flips).
	rec = env.do(http.MethodGet, scimBase+"/Users?filter="+scimQueryEscape(`userName eq "alice"`), "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	if list := decodeSCIMBody[scimListEnvelope](t, rec); list.TotalResults != 1 {
		t.Fatalf("disabled user dropped from list: %+v", list)
	}

	// DELETE /Groups: second DELETE stays 204, GET stays 404.
	rec = env.do(http.MethodPost, scimBase+"/Groups", "", map[string]any{"displayName": "Soft Delete Group"})
	scimRequireStatus(t, rec, http.StatusCreated)
	gid := decodeSCIMBody[scim.Group](t, rec).ID
	for i := 0; i < 2; i++ {
		rec = env.do(http.MethodDelete, scimBase+"/Groups/"+gid, "", nil)
		scimRequireStatus(t, rec, http.StatusNoContent)
	}
	rec = env.do(http.MethodGet, scimBase+"/Groups/"+gid, "", nil)
	scimRequireStatus(t, rec, http.StatusNotFound)

	// Re-adding a member to a disabled group must fail, not silently succeed.
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+gid, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": mustSCIMUserID(t, env, "bob")}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusNotFound)
}

// --- 4. uniqueness ----------------------------------------------------------

func TestSCIMDeepUniqueness(t *testing.T) {
	env := newSCIMEnv(t)

	rec := env.do(http.MethodPost, scimBase+"/Users", "", map[string]any{
		"userName": "SCIMCaseUser",
		"emails":   []map[string]any{{"value": "caseuser@example.edu"}},
	})
	scimRequireStatus(t, rec, http.StatusCreated)
	created := decodeSCIMBody[scim.User](t, rec)
	if created.UserName != "SCIMCaseUser" {
		t.Fatalf("username case not preserved: %q", created.UserName)
	}
	if created.ExternalID != "" {
		t.Fatalf("externalId unexpectedly echoed: %q", created.ExternalID)
	}

	// userName uniqueness is case-insensitive (GitHub-style): "scimcaseuser"
	// collides with "SCIMCaseUser" -> 409 uniqueness, not 500.
	rec = env.do(http.MethodPost, scimBase+"/Users", "", map[string]any{"userName": "scimcaseuser"})
	scimRequireStatus(t, rec, http.StatusConflict)
	if got := decodeSCIMErrorType(t, rec.Body.Bytes()); got != "uniqueness" {
		t.Fatalf("error type = %q, want uniqueness", got)
	}

	// Duplicate email (different userName) is a 409 uniqueness conflict.
	rec = env.do(http.MethodPost, scimBase+"/Users", "", map[string]any{
		"userName": "scimcaseuser2",
		"emails":   []map[string]any{{"value": "CASEUSER@example.edu"}},
	})
	scimRequireStatus(t, rec, http.StatusConflict)

	// externalId is not persisted, so the same one may be used twice: both
	// creates succeed and neither echoes it back.
	for i, name := range []string{"ext-one", "ext-two"} {
		rec = env.do(http.MethodPost, scimBase+"/Users", "", map[string]any{
			"userName":   name,
			"externalId": "idp-42",
		})
		scimRequireStatus(t, rec, http.StatusCreated)
		if u := decodeSCIMBody[scim.User](t, rec); u.ExternalID != "" {
			t.Fatalf("case %d: externalId echoed %q", i, u.ExternalID)
		}
	}

	// Duplicate group display name is allowed (code is derived + suffixed).
	for i := 0; i < 2; i++ {
		rec = env.do(http.MethodPost, scimBase+"/Groups", "", map[string]any{"displayName": "Dup Group"})
		scimRequireStatus(t, rec, http.StatusCreated)
	}
}

// --- 5. pagination bounds ---------------------------------------------------

func TestSCIMDeepPaginationBounds(t *testing.T) {
	env := newSCIMEnv(t)

	// Bad window parameters are 400. NOTE: the error document carries no
	// scimType (BadRequest sets ""), so clients keying on scimType cannot tell
	// it apart from a malformed body. Pinned here, logged as a finding below.
	for _, q := range []string{"startIndex=0", "startIndex=-2", "count=-1", "count=abc", "startIndex=1.5"} {
		rec := env.do(http.MethodGet, scimBase+"/Users?"+q, "", nil)
		scimRequireStatus(t, rec, http.StatusBadRequest)
		var e scim.Error
		if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
			t.Fatalf("%s: decode error: %v", q, err)
		}
		if len(e.Schemas) != 1 || e.Schemas[0] != scim.SchemaError || e.Detail == "" {
			t.Fatalf("%s: error doc = %+v", q, e)
		}
	}
	t.Logf("FINDING[P3]: invalid startIndex/count return 400 with empty scimType (scim.BadRequest), RFC 7644 expects invalidValue (internal/api/handlers_scim.go scimListRequest)")

	// count is clamped to the 200 maximum, honestly reported in itemsPerPage.
	rec := env.do(http.MethodGet, scimBase+"/Users?count=100000", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 3 || list.ItemsPerPage != 3 {
		t.Fatalf("clamped page = %+v", list)
	}

	// startIndex beyond total -> empty page, total preserved, StartIndex echoed.
	rec = env.do(http.MethodGet, scimBase+"/Users?startIndex=50&count=10", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list = decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 3 || list.StartIndex != 50 || len(list.Resources) != 0 {
		t.Fatalf("beyond end = %+v", list)
	}
}

// --- 6. scope / privilege ---------------------------------------------------

func TestSCIMDeepScope(t *testing.T) {
	env := newSCIMEnv(t)

	// SCIM requires the global administrator; platform admins and ordinary
	// users get 403 on every verb (there is no platform-scoped SCIM surface).
	for _, actor := range []string{"alice", "bob"} {
		for _, req := range []struct{ method, path string }{
			{http.MethodGet, scimBase + "/Users"},
			{http.MethodPost, scimBase + "/Users"},
			{http.MethodGet, scimBase + "/Users/a1111111-1111-4111-8111-111111111111"},
			{http.MethodPatch, scimBase + "/Users/a1111111-1111-4111-8111-111111111111"},
			{http.MethodDelete, scimBase + "/Users/a1111111-1111-4111-8111-111111111111"},
			{http.MethodGet, scimBase + "/Groups"},
			{http.MethodPost, scimBase + "/Groups"},
			{http.MethodPatch, scimBase + "/Groups/b1111111-1111-4111-8111-111111111111"},
			{http.MethodDelete, scimBase + "/Groups/b1111111-1111-4111-8111-111111111111"},
		} {
			rec := env.do(req.method, req.path, actor, map[string]any{})
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s as %s = %d, want 403", req.method, req.path, actor, rec.Code)
			}
		}
	}

	// SCIM-created groups are GLOBAL: the IdP cannot smuggle a group into a
	// platform because the create path ignores any platform hint.
	rec := env.do(http.MethodPost, scimBase+"/Groups", "", map[string]any{
		"displayName": "SCIM Global Only",
		"members":     []map[string]any{{"value": mustSCIMUserID(t, env, "carol")}},
	})
	scimRequireStatus(t, rec, http.StatusCreated)
	gid := decodeSCIMBody[scim.Group](t, rec).ID

	platformGroups, _, err := env.st.ListGroups(t.Context(), "PLATFORM", nil, "", 100, 0)
	if err != nil {
		t.Fatalf("list platform groups: %v", err)
	}
	for _, pg := range platformGroups {
		if pg.ID.String() == gid {
			t.Fatalf("SCIM created a PLATFORM group: %+v", pg)
		}
	}
	globals, _, err := env.st.ListGroups(t.Context(), "GLOBAL", nil, "SCIM Global Only", 10, 0)
	if err != nil || len(globals) != 1 {
		t.Fatalf("SCIM group not GLOBAL: n=%d err=%v", len(globals), err)
	}

	// Platform groups are visible and mutable through SCIM: an IdP connector
	// (or anyone holding a SCIM admin token) can rename a platform group and
	// rewrite its membership, which changes platform RBAC.
	rec = env.do(http.MethodGet, scimBase+"/Groups", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	leaked := 0
	for _, raw := range list.Resources {
		var g scim.Group
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("decode group: %v", err)
		}
		for _, pg := range platformGroups {
			if pg.ID.String() == g.ID {
				leaked++
				if rec := env.do(http.MethodGet, scimBase+"/Groups/"+g.ID, "", nil); rec.Code != http.StatusOK {
					t.Fatalf("platform group %s listed but GET = %d", g.ID, rec.Code)
				}
			}
		}
	}
	if leaked > 0 {
		t.Logf("FINDING[P2]: SCIM /Groups lists and exposes %d PLATFORM group(s); IdP sync can rename/mutate platform RBAC groups (internal/api/handlers_scim.go ListGroups filters status only)", leaked)
	}
}
