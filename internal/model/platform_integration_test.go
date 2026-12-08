package model

import "testing"

func TestCapabilitiesActions(t *testing.T) {
	c := IntegrationCapabilities{
		Profile: true,
		Resources: []IntegrationResource{
			{Type: "event", Verbs: []string{"list", "create"}},
			{Type: "calendar", Verbs: []string{"get"}},
		},
	}
	got := c.ActionIDs()
	want := map[string]bool{"profile.read": true, "event.list": true, "event.create": true, "calendar.get": true}
	if len(got) != len(want) {
		t.Fatalf("actions = %v", got)
	}
	for _, a := range got {
		if !want[a] {
			t.Fatalf("unexpected action %q", a)
		}
	}
	if !c.Supports("event.create") || c.Supports("event.delete") {
		t.Fatal("Supports is wrong")
	}
}

func TestSplitAction(t *testing.T) {
	if rt, verb, ok := SplitAction("profile.read"); !ok || rt != "" || verb != "profile" {
		t.Fatalf("profile.read -> %q %q %v", rt, verb, ok)
	}
	if rt, verb, ok := SplitAction("event.create"); !ok || rt != "event" || verb != "create" {
		t.Fatalf("event.create -> %q %q %v", rt, verb, ok)
	}
	if _, _, ok := SplitAction("nodot"); ok {
		t.Fatal("nodot should be invalid")
	}
}

func TestGrantAllows(t *testing.T) {
	g := IntegrationGrant{Actions: []string{"event.list"}}
	if !g.Allows("event.list") || g.Allows("event.create") {
		t.Fatal("explicit grant wrong")
	}
	all := IntegrationGrant{Actions: []string{"*"}}
	if !all.Allows("anything") || !all.IsWildcard() {
		t.Fatal("wildcard wrong")
	}
}
