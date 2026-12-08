package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// This file pins who may read an inclusion source roster from the platform
// surface. A GLOBAL group is not automatically a source for every platform:
// a platform administrator may only read public GLOBAL groups, their own
// platform's groups, and groups their platform already references through an
// inclusion or an active role binding. The payload is trimmed to an identity
// handle: no e-mail, staff id or login history.

const (
	gssAliceID = "a1111111-1111-4111-8111-111111111111"
	gssBobID   = "a2222222-2222-4222-8222-222222222222"
	gssCarolID = "a3333333-3333-4333-8333-333333333333"
)

type gssMemberRow struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Status      string    `json:"status"`
}

func gssCreateGlobalGroup(t *testing.T, e *platformAdminEnv, code string, public bool) uuid.UUID {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/groups", "", map[string]any{
		"code": code, "name": code, "group_type": "GLOBAL", "is_public": public,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create global group %s: %d %s", code, rec.Code, rec.Body.String())
	}
	id := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec).ID
	// A GLOBAL group is created private; publishing is a separate decision.
	if public {
		if rec := e.do(http.MethodPatch, "/api/v1/groups/"+id.String(), "", map[string]any{"is_public": true}); rec.Code != http.StatusOK {
			t.Fatalf("publish global group %s: %d %s", code, rec.Code, rec.Body.String())
		}
	}
	return id
}

func gssAddMember(t *testing.T, e *platformAdminEnv, base, groupID, actor, userID string) {
	t.Helper()
	rec := e.do(http.MethodPost, base+"/groups/"+groupID+"/members", actor, map[string]any{"user_id": userID})
	if rec.Code != http.StatusOK {
		t.Fatalf("add %s to %s: %d %s", userID, groupID, rec.Code, rec.Body.String())
	}
}

func TestGroupSourceScopeMembers(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(gssAliceID)
	carol := uuid.MustParse(gssCarolID)

	alpha := ggvCreatePlatform(t, e, "gss-alpha", alice)
	bravo := ggvCreatePlatform(t, e, "gss-bravo", carol)

	// A private GLOBAL group with no relation to either platform.
	privateGlobal := gssCreateGlobalGroup(t, e, "gss-private-global", false)
	if rec := e.do(http.MethodPost, "/api/v1/groups/"+privateGlobal.String()+"/members", "",
		map[string]any{"user_id": gssBobID}); rec.Code != http.StatusOK {
		t.Fatalf("add bob to private global: %d %s", rec.Code, rec.Body.String())
	}

	// A public GLOBAL group: any platform may read its roster.
	publicGlobal := gssCreateGlobalGroup(t, e, "gss-public-global", true)
	if rec := e.do(http.MethodPost, "/api/v1/groups/"+publicGlobal.String()+"/members", "",
		map[string]any{"user_id": gssCarolID}); rec.Code != http.StatusOK {
		t.Fatalf("add carol to public global: %d %s", rec.Code, rec.Body.String())
	}

	// bravo's own private group.
	bravoPrivate := ggvCreateGroup(t, e, bravo, "carol", "gss-bravo-private", false)
	gssAddMember(t, e, "/api/v1/platform-admin/"+bravo.String(), bravoPrivate.String(), "carol", gssCarolID)

	// An unrelated platform cannot read a private GLOBAL roster.
	rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+bravo.String()+"/group-sources/"+privateGlobal.String()+"/members", "carol", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unbound private global roster: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// Public GLOBAL is readable, and the payload carries no contact details.
	rec = e.do(http.MethodGet, "/api/v1/platform-admin/"+bravo.String()+"/group-sources/"+publicGlobal.String()+"/members?limit=200", "carol", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public global roster: %d %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, `"email"`) || strings.Contains(body, `"employee_id"`) || strings.Contains(body, `"last_login_at"`) {
		t.Errorf("public global roster leaks contact fields: %s", body)
	}
	public := decodeInto[ggvPage[gssMemberRow]](t, rec)
	if len(public.Items) != 1 || public.Items[0].Username != "carol" {
		t.Errorf("public global roster: %+v", public.Items)
	}
	if public.Items[0].Email != "" {
		t.Errorf("public global roster returned e-mail %q", public.Items[0].Email)
	}
	if public.Items[0].ID == uuid.Nil || public.Items[0].DisplayName == "" || public.Items[0].Status == "" {
		t.Errorf("public global roster missing identity handle fields: %+v", public.Items[0])
	}

	// Another platform's private group is never a source.
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources/"+bravoPrivate.String()+"/members", "alice", nil); rec.Code != http.StatusNotFound {
		t.Errorf("foreign private roster: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// The picker is the external-source picker: an unpublished group of the
	// platform itself is not offered there either (its members are read from
	// the platform group surface).
	alphaGroup := ggvCreateGroup(t, e, alpha, "alice", "gss-alpha-own", false)
	gssAddMember(t, e, "/api/v1/platform-admin/"+alpha.String(), alphaGroup.String(), "alice", gssAliceID)
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources/"+alphaGroup.String()+"/members", "alice", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unpublished own group roster: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// A platform administrator may not bootstrap an inclusion from a private
	// GLOBAL group by guessing its id: the source picker never offers it.
	rec = e.do(http.MethodPost, "/api/v1/platform-admin/"+alpha.String()+"/groups/"+alphaGroup.String()+"/inclusions", "alice",
		map[string]any{"source_group_id": privateGlobal.String(), "mode": "LIVE"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("platform admin include private global: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// The IAM administrator can still publish it as a source for alpha; once
	// referenced, it becomes a legitimate source for alpha — and only alpha.
	rec = e.do(http.MethodPost, "/api/v1/groups/"+alphaGroup.String()+"/inclusions", "",
		map[string]any{"source_group_id": privateGlobal.String(), "mode": "LIVE"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin include private global: %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources/"+privateGlobal.String()+"/members?limit=200", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("referenced private global roster: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"email"`) {
		t.Errorf("referenced private global roster leaks e-mail: %s", rec.Body.String())
	}
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+bravo.String()+"/group-sources/"+privateGlobal.String()+"/members", "carol", nil); rec.Code != http.StatusNotFound {
		t.Errorf("referenced-elsewhere private global roster: want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// The global administrator keeps the full surface, e-mail included.
	rec = e.do(http.MethodGet, "/api/v1/group-sources/"+privateGlobal.String()+"/members", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("global admin roster: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"email"`) {
		t.Errorf("global admin roster should still expose e-mail: %s", rec.Body.String())
	}

	// Plain users cannot reach the picker at all.
	if rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources", "bob", nil); rec.Code != http.StatusForbidden {
		t.Errorf("plain user group sources: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestGroupSourceScopeList(t *testing.T) {
	e := newPlatformAdminEnv(t)
	alice := uuid.MustParse(gssAliceID)
	carol := uuid.MustParse(gssCarolID)

	alpha := ggvCreatePlatform(t, e, "gss2-alpha", alice)
	bravo := ggvCreatePlatform(t, e, "gss2-bravo", carol)
	privateGlobal := gssCreateGlobalGroup(t, e, "gss2-private-global", false)
	publicGlobal := gssCreateGlobalGroup(t, e, "gss2-public-global", true)
	bravoPrivate := ggvCreateGroup(t, e, bravo, "carol", "gss2-bravo-private", false)
	alphaOwn := ggvCreateGroup(t, e, alpha, "alice", "gss2-alpha-own", false)

	rec := e.do(http.MethodGet, "/api/v1/platform-admin/"+alpha.String()+"/group-sources?limit=200", "alice", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("group sources: %d %s", rec.Code, rec.Body.String())
	}
	sources := decodeInto[ggvPage[ggvGroupRow]](t, rec)
	seen := map[uuid.UUID]bool{}
	for _, g := range sources.Items {
		seen[g.ID] = true
	}
	if seen[privateGlobal] {
		t.Errorf("private global group leaked into alpha's sources")
	}
	if !seen[publicGlobal] {
		t.Errorf("public global group missing from alpha's sources")
	}
	if seen[alphaOwn] {
		t.Errorf("an unpublished group of alpha itself leaked into its sources")
	}
	if seen[bravoPrivate] {
		t.Errorf("another platform's private group leaked into alpha's sources")
	}

	// The global administrator still sees every global group.
	rec = e.do(http.MethodGet, "/api/v1/group-sources?limit=200", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin group sources: %d %s", rec.Code, rec.Body.String())
	}
	adminSeen := map[uuid.UUID]bool{}
	for _, g := range decodeInto[ggvPage[ggvGroupRow]](t, rec).Items {
		adminSeen[g.ID] = true
	}
	if !adminSeen[privateGlobal] {
		t.Errorf("global administrator should see every global group")
	}
}
