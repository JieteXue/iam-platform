package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/scim"
)

// SCIM is the global directory surface: it must never see or mutate
// platform-owned groups, because those groups feed each platform's RBAC.
// Seed fixtures: b1111… is GLOBAL (研发人员), b2222… / b3333… are PLATFORM.
const (
	scimSeedGlobalGroup    = "b1111111-1111-4111-8111-111111111111"
	scimSeedPlatformGroup  = "b2222222-2222-4222-8222-222222222222"
	scimSeedPlatformGroup2 = "b3333333-3333-4333-8333-333333333333"
)

func TestSCIMGroupScopeListHidesPlatformGroups(t *testing.T) {
	env := newSCIMEnv(t)

	rec := env.do(http.MethodGet, scimBase+"/Groups", "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	list := decodeSCIMBody[scimListEnvelope](t, rec)
	if list.TotalResults != 1 || len(list.Resources) != 1 {
		t.Fatalf("global-only listing = %+v", list)
	}
	names := map[string]bool{}
	for _, raw := range list.Resources {
		var g scim.Group
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("decode group: %v", err)
		}
		names[g.DisplayName] = true
	}
	if !names["研发人员"] {
		t.Fatalf("global group missing from listing: %v", names)
	}
	for _, hidden := range []string{"技术部", "教学平台运营组"} {
		if names[hidden] {
			t.Fatalf("platform group %q leaked into SCIM listing", hidden)
		}
	}

	// Filtering by a platform group name must not confirm its existence.
	for _, name := range []string{"技术部", "教学平台运营组"} {
		rec = env.do(http.MethodGet, scimBase+"/Groups?filter="+scimQueryEscape(`displayName eq "`+name+`"`), "", nil)
		scimRequireStatus(t, rec, http.StatusOK)
		if got := decodeSCIMBody[scimListEnvelope](t, rec); got.TotalResults != 0 {
			t.Fatalf("filter %q leaked %d platform group(s)", name, got.TotalResults)
		}
	}
}

func TestSCIMGroupScopePlatformGroupsAre404(t *testing.T) {
	env := newSCIMEnv(t)

	// Baseline: a group id that does not exist at all.
	unknown := env.do(http.MethodGet, scimBase+"/Groups/00000000-0000-4000-8000-0000000000ff", "", nil)
	scimRequireStatus(t, unknown, http.StatusNotFound)

	for _, id := range []string{scimSeedPlatformGroup, scimSeedPlatformGroup2} {
		rec := env.do(http.MethodGet, scimBase+"/Groups/"+id, "", nil)
		scimRequireStatus(t, rec, http.StatusNotFound)
		if rec.Body.String() != unknown.Body.String() {
			t.Fatalf("GET %s body differs from unknown id: %s", id, rec.Body.String())
		}
	}

	// PATCH rename on a platform group must be a no-op 404.
	rec := env.do(http.MethodPatch, scimBase+"/Groups/"+scimSeedPlatformGroup, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "replace", "value": map[string]any{"displayName": "Hijacked"}},
		},
	})
	scimRequireStatus(t, rec, http.StatusNotFound)

	// DELETE (soft-disable) must not touch platform groups.
	rec = env.do(http.MethodDelete, scimBase+"/Groups/"+scimSeedPlatformGroup2, "", nil)
	scimRequireStatus(t, rec, http.StatusNotFound)

	ctx := context.Background()
	g1, err := env.st.GetGroup(ctx, uuid.MustParse(scimSeedPlatformGroup))
	if err != nil {
		t.Fatalf("read platform group: %v", err)
	}
	if g1.Name != "技术部" || g1.Status != "active" {
		t.Fatalf("platform group mutated by SCIM: name=%q status=%q", g1.Name, g1.Status)
	}
	g2, err := env.st.GetGroup(ctx, uuid.MustParse(scimSeedPlatformGroup2))
	if err != nil {
		t.Fatalf("read platform group 2: %v", err)
	}
	if g2.Status != "active" || g2.Name != "教学平台运营组" {
		t.Fatalf("second platform group mutated: name=%q status=%q", g2.Name, g2.Status)
	}
}

func TestSCIMGroupScopeMemberOpsOnPlatformGroup404(t *testing.T) {
	env := newSCIMEnv(t)
	const bob = "a2222222-2222-4222-8222-222222222222"

	add := map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": bob}}},
		},
	}
	rec := env.do(http.MethodPatch, scimBase+"/Groups/"+scimSeedPlatformGroup, "", add)
	scimRequireStatus(t, rec, http.StatusNotFound)

	remove := map[string]any{
		"Operations": []map[string]any{
			{"op": "remove", "path": `members[value eq "a1111111-1111-4111-8111-111111111111"]`},
		},
	}
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+scimSeedPlatformGroup, "", remove)
	scimRequireStatus(t, rec, http.StatusNotFound)

	replace := map[string]any{
		"Operations": []map[string]any{
			{"op": "replace", "path": "members", "value": []map[string]any{}},
		},
	}
	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+scimSeedPlatformGroup2, "", replace)
	scimRequireStatus(t, rec, http.StatusNotFound)

	// Seed membership of 技术部 is untouched.
	members, total, err := env.st.ListGroupMembers(context.Background(), uuid.MustParse(scimSeedPlatformGroup), "", 50, 0)
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	if total != 1 || len(members) != 1 {
		t.Fatalf("platform group members = %d/%d, want 1", len(members), total)
	}
}

func TestSCIMGroupScopeGlobalGroupStillWritable(t *testing.T) {
	env := newSCIMEnv(t)

	rec := env.do(http.MethodGet, scimBase+"/Groups/"+scimSeedGlobalGroup, "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
	group := decodeSCIMBody[scim.Group](t, rec)
	if group.DisplayName != "研发人员" || len(group.Members) != 2 {
		t.Fatalf("global group = %+v", group)
	}

	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+scimSeedGlobalGroup, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "add", "path": "members", "value": []map[string]any{{"value": "a3333333-3333-4333-8333-333333333333"}}},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	if got := decodeSCIMBody[scim.Group](t, rec); len(got.Members) != 3 {
		t.Fatalf("global group members after add = %+v", got.Members)
	}

	rec = env.do(http.MethodPatch, scimBase+"/Groups/"+scimSeedGlobalGroup, "", map[string]any{
		"Operations": []map[string]any{
			{"op": "replace", "value": map[string]any{"displayName": "研发人员 (SCIM)"}},
		},
	})
	scimRequireStatus(t, rec, http.StatusOK)
	if got := decodeSCIMBody[scim.Group](t, rec); got.DisplayName != "研发人员 (SCIM)" {
		t.Fatalf("rename global group = %q", got.DisplayName)
	}

	// New groups are still created as GLOBAL and readable back.
	rec = env.do(http.MethodPost, scimBase+"/Groups", "", map[string]any{
		"schemas":     []string{scim.SchemaGroup},
		"displayName": "SCIM Created",
	})
	scimRequireStatus(t, rec, http.StatusCreated)
	created := decodeSCIMBody[scim.Group](t, rec)
	rec = env.do(http.MethodGet, scimBase+"/Groups/"+created.ID, "", nil)
	scimRequireStatus(t, rec, http.StatusOK)
}
