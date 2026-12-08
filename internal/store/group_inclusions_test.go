package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

func newGroup(t *testing.T, code string, kind string, platform *uuid.UUID) model.Group {
	t.Helper()
	g, err := testStore.CreateGroup(context.Background(), model.CreateGroupInput{
		Code: code, Name: code, GroupType: kind, PlatformID: platform,
	}, "test")
	if err != nil {
		t.Fatalf("create group %s: %v", code, err)
	}
	return g
}

func TestGroupInclusionLiveAndFrozen(t *testing.T) {
	ctx := context.Background()
	pid := uuid.MustParse(platformTeach)
	global := newGroup(t, "tpl-all", "GLOBAL", nil)
	target := newGroup(t, "tgt-class", "PLATFORM", &pid)
	alice := uuid.MustParse(userAlice)
	if _, err := testStore.AddGroupMember(ctx, global.ID, alice, nil, "test"); err != nil {
		t.Fatalf("add alice: %v", err)
	}
	if _, err := testStore.CreateGroupInclusion(ctx, target.ID, global.ID, "LIVE", "test"); err != nil {
		t.Fatalf("include live: %v", err)
	}
	members, total, err := testStore.ListGroupMembers(ctx, target.ID, "", 50, 0)
	if err != nil || total != 1 || len(members) != 1 || members[0].Direct || len(members[0].Sources) != 1 {
		t.Fatalf("live members: %v %d %+v", err, total, members)
	}
	if _, err := testStore.AddGroupMember(ctx, target.ID, alice, nil, "test"); err != nil {
		t.Fatalf("adding an inherited member should be a no-op: %v", err)
	}
	if err := testStore.RemoveGroupMember(ctx, target.ID, alice, "test"); err == nil {
		t.Fatal("inherited member must not be removable")
	}
	// Freeze, then add a second source member: the target keeps the snapshot.
	incs, err := testStore.ListGroupInclusions(ctx, target.ID)
	if err != nil || len(incs) != 1 {
		t.Fatalf("inclusions: %v %+v", err, incs)
	}
	if err := testStore.FreezeGroupInclusion(ctx, incs[0].ID, "test"); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	bob := uuid.MustParse(userBob)
	if _, err := testStore.AddGroupMember(ctx, global.ID, bob, nil, "test"); err != nil {
		t.Fatalf("add bob: %v", err)
	}
	_, total, _ = testStore.ListGroupMembers(ctx, target.ID, "", 50, 0)
	if total != 1 {
		t.Fatalf("frozen target should keep one snapshot member, got %d", total)
	}
	if err := testStore.ResumeGroupInclusion(ctx, incs[0].ID, "test"); err != nil {
		t.Fatalf("resume: %v", err)
	}
	_, total, _ = testStore.ListGroupMembers(ctx, target.ID, "", 50, 0)
	if total != 2 {
		t.Fatalf("resumed target should follow both source members, got %d", total)
	}
}

func TestGroupInclusionRules(t *testing.T) {
	ctx := context.Background()
	pid := uuid.MustParse(platformTeach)
	globalA := newGroup(t, "tpl-a", "GLOBAL", nil)
	globalB := newGroup(t, "tpl-b", "GLOBAL", nil)
	platformPrivate := newGroup(t, "priv-a", "PLATFORM", &pid)
	platformPublic, err := testStore.UpdateGroup(ctx, newGroup(t, "pub-a", "PLATFORM", &pid).ID,
		model.UpdateGroupInput{IsPublic: boolPtr(true)}, "test")
	if err != nil {
		t.Fatalf("public: %v", err)
	}
	// Global may include only global groups.
	if _, err := testStore.CreateGroupInclusion(ctx, globalA.ID, platformPublic.ID, "LIVE", "test"); err == nil {
		t.Fatal("global group must not include a platform group")
	}
	// Platform may include a public platform group but not a private one.
	if _, err := testStore.CreateGroupInclusion(ctx, globalB.ID, globalA.ID, "LIVE", "test"); err != nil {
		t.Fatalf("global include global: %v", err)
	}
	if _, err := testStore.CreateGroupInclusion(ctx, platformPublic.ID, globalA.ID, "LIVE", "test"); err != nil {
		t.Fatalf("public include global: %v", err)
	}
	if _, err := testStore.CreateGroupInclusion(ctx, platformPublic.ID, platformPrivate.ID, "LIVE", "test"); err == nil {
		t.Fatal("private platform group must not be a source")
	}
	// Cycles are refused.
	if _, err := testStore.CreateGroupInclusion(ctx, globalA.ID, globalB.ID, "LIVE", "test"); err == nil {
		t.Fatal("cycle must be refused")
	}
}

func TestMemberFilterEmployeeIDAndPlatform(t *testing.T) {
	ctx := context.Background()
	pid := uuid.MustParse(platformTeach)
	group := newGroup(t, "tgt-filter", "PLATFORM", &pid)
	if _, err := testStore.AddGroupMember(ctx, group.ID, uuid.MustParse(userAlice), nil, "test"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	users, total, err := testStore.FilterGroupMembers(ctx, json.RawMessage(`{"combinator":"and","rules":[{"field":"in_platform","operator":"is","value":"`+pid.String()+`"}]}`), nil, 50, 0)
	if err != nil || total == 0 {
		t.Fatalf("platform filter: %v total=%d", err, total)
	}
	foundAlice := false
	for _, u := range users {
		if u.ID == uuid.MustParse(userAlice) {
			foundAlice = true
		}
	}
	if !foundAlice {
		t.Fatal("platform filter should include the group's member")
	}
	users, total, err = testStore.FilterGroupMembers(ctx, json.RawMessage(`{"combinator":"and","rules":[{"field":"employee_id","operator":"starts_with","value":"NOTHING"}]}`), nil, 50, 0)
	if err != nil || total != 0 || len(users) != 0 {
		t.Fatalf("prefix filter: %v total=%d", err, total)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestDynamicFilterGroup(t *testing.T) {
	ctx := context.Background()
	g, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "dyn-a", Name: "dyn-a", GroupType: "GLOBAL",
		MemberFilter: json.RawMessage(`{"combinator":"and","rules":[{"field":"employee_id","operator":"starts_with","value":"DYN-"}]}`),
	}, "test")
	if err != nil {
		t.Fatalf("create dynamic group: %v", err)
	}
	if len(g.MemberFilter) == 0 {
		t.Fatalf("filter not stored")
	}
	mkUser := func(name, emp string) uuid.UUID {
		u, err := testStore.CreateUser(ctx, model.CreateUserInput{
			Username: name, DisplayName: name, Email: name + "@example.edu", EmployeeID: emp,
		}, "test")
		if err != nil {
			t.Fatalf("create user %s: %v", name, err)
		}
		return u.ID
	}
	first := mkUser("dynuser1", "DYN-001")
	members, total, err := testStore.ListGroupMembers(ctx, g.ID, "", 50, 0)
	if err != nil || total != 1 || len(members) != 1 || members[0].UserID != first || members[0].Direct {
		t.Fatalf("dynamic member not derived: %v %d %+v", err, total, members)
	}
	// A later registration that matches the filter joins automatically.
	second := mkUser("dynuser2", "DYN-002")
	_, total, _ = testStore.ListGroupMembers(ctx, g.ID, "", 50, 0)
	if total != 2 {
		t.Fatalf("new matching user should join automatically, got %d", total)
	}
	// A non-matching user stays out.
	mkUser("otheruser", "OTHER-9")
	_, total, _ = testStore.ListGroupMembers(ctx, g.ID, "", 50, 0)
	if total != 2 {
		t.Fatalf("non-matching user must stay out, got %d", total)
	}
	_ = second
	// Changing the filter re-evaluates membership.
	if _, err := testStore.UpdateGroup(ctx, g.ID, model.UpdateGroupInput{
		MemberFilter: json.RawMessage(`{"combinator":"and","rules":[{"field":"employee_id","operator":"starts_with","value":"OTHER-"}]}`),
	}, "test"); err != nil {
		t.Fatalf("update filter: %v", err)
	}
	members, total, _ = testStore.ListGroupMembers(ctx, g.ID, "", 50, 0)
	if total != 1 || members[0].Username != "otheruser" {
		t.Fatalf("filter change should re-evaluate, got %d %+v", total, members)
	}
	// Clearing the filter empties the derived membership.
	if _, err := testStore.UpdateGroup(ctx, g.ID, model.UpdateGroupInput{ClearMemberFilter: true}, "test"); err != nil {
		t.Fatalf("clear filter: %v", err)
	}
	_, total, _ = testStore.ListGroupMembers(ctx, g.ID, "", 50, 0)
	if total != 0 {
		t.Fatalf("cleared filter should yield no members, got %d", total)
	}
}

func TestNestedFilterGroup(t *testing.T) {
	ctx := context.Background()
	mk := func(name, emp, email string) uuid.UUID {
		u, err := testStore.CreateUser(ctx, model.CreateUserInput{
			Username: name, DisplayName: name, Email: email, EmployeeID: emp,
		}, "test")
		if err != nil {
			t.Fatalf("user %s: %v", name, err)
		}
		return u.ID
	}
	a := mk("nest-a", "NST-001", "a@x.edu")
	b := mk("nest-b", "NST-002", "b@y.edu")
	c := mk("nest-c", "NST-003", "c@x.edu")
	filter := json.RawMessage(`{"combinator":"or","rules":[
		{"combinator":"and","rules":[
			{"field":"employee_id","operator":"starts_with","value":"NST-"},
			{"field":"email","operator":"ends_with","value":"@x.edu"}
		]},
		{"field":"username","operator":"equals","value":"nest-c"}
	]}`)
	users, total, err := testStore.FilterGroupMembers(ctx, filter, nil, 50, 0)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	got := map[uuid.UUID]bool{}
	for _, u := range users {
		got[u.ID] = true
	}
	if total != 2 || !got[a] || !got[c] || got[b] {
		t.Fatalf("nested rule wrong: total=%d got=%v", total, got)
	}
}

func TestDuplicateCopiesSmartRule(t *testing.T) {
	ctx := context.Background()
	pid := uuid.MustParse(platformTeach)
	src, err := testStore.CreateGroup(ctx, model.CreateGroupInput{
		Code: "dup-smart", Name: "dup-smart", GroupType: "PLATFORM", PlatformID: &pid,
		MemberFilter: json.RawMessage(`{"combinator":"and","rules":[{"field":"employee_id","operator":"starts_with","value":"DUP-"}]}`),
	}, "test")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	for i, name := range []string{"dup-a", "dup-b"} {
		if _, err := testStore.CreateUser(ctx, model.CreateUserInput{
			Username: name, DisplayName: name, Email: name + "@example.edu", EmployeeID: "DUP-" + string(rune('1'+i)),
		}, "test"); err != nil {
			t.Fatalf("user: %v", err)
		}
	}
	_, before, _ := testStore.ListGroupMembers(ctx, src.ID, "", 50, 0)
	if before != 2 {
		t.Fatalf("source members: %d", before)
	}
	dup, err := testStore.DuplicateGroup(ctx, pid, src.ID, "dup-smart-2", "dup-smart-2", "test")
	if err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	if len(dup.MemberFilter) == 0 {
		t.Fatal("duplicate should copy the member rule")
	}
	_, after, _ := testStore.ListGroupMembers(ctx, dup.ID, "", 50, 0)
	if after != 2 {
		t.Fatalf("duplicate should derive the same members, got %d", after)
	}
}

func TestMemberFilterImpact(t *testing.T) {
	ctx := context.Background()
	pid := uuid.MustParse(platformTeach)
	g := newGroup(t, "impact-a", "PLATFORM", &pid)
	alice := uuid.MustParse(userAlice)
	if _, err := testStore.AddGroupMember(ctx, g.ID, alice, nil, "test"); err != nil {
		t.Fatal(err)
	}
	filter := json.RawMessage(`{"combinator":"and","rules":[{"field":"username","operator":"equals","value":"bob"}]}`)
	added, removed, err := testStore.MemberFilterImpact(ctx, g.ID, filter)
	if err != nil {
		t.Fatalf("impact: %v", err)
	}
	if added != 1 || removed != 1 {
		t.Fatalf("impact = +%d -%d, want +1 -1", added, removed)
	}
	addUsers, dropUsers, err := testStore.MemberFilterDiff(ctx, g.ID, filter, 10)
	if err != nil || len(addUsers) != 1 || len(dropUsers) != 1 || addUsers[0].Username != "bob" {
		t.Fatalf("diff: %v +%v -%v", err, addUsers, dropUsers)
	}
}
