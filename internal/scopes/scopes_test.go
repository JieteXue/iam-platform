package scopes

import "testing"

func TestDefaultNewFiltered(t *testing.T) {
	for _, s := range DefaultNew() {
		if !Valid(s) {
			t.Fatalf("default scope %q is not grantable", s)
		}
	}
	if !Has(DefaultNew(), TokensWrite) {
		t.Fatal("default must let a token manage itself")
	}
	if !Has(DefaultNew(), ProfileRead) {
		t.Fatal("default must include read")
	}
}

func TestNormalizeDropsUnknown(t *testing.T) {
	got, dropped := Normalize([]string{"profile:read", "bogus", "profile:read", " ", "admin:write"})
	if !dropped {
		t.Fatal("expected an unknown scope to be reported")
	}
	if len(got) != 2 || got[0] != "profile:read" || got[1] != "admin:write" {
		t.Fatalf("unexpected normalized list %v", got)
	}
}

func TestFullAllowsEverything(t *testing.T) {
	if !Has([]string{Full}, AdminWrite) {
		t.Fatal("legacy full token must allow any scope")
	}
	if IsSubset([]string{Full}, []string{AdminWrite}) != true {
		t.Fatal("full parent may grant anything")
	}
}

func TestIsSubset(t *testing.T) {
	parent := []string{"profile:read", "github:read"}
	if !IsSubset(parent, []string{"profile:read"}) {
		t.Fatal("subset should pass")
	}
	if IsSubset(parent, []string{"github:write"}) {
		t.Fatal("a wider child must be rejected")
	}
}

func TestHasGroup(t *testing.T) {
	if !HasGroup([]string{"admin:read"}, "admin") {
		t.Fatal("admin group must be detected")
	}
	if HasGroup([]string{"profile:read"}, "admin") {
		t.Fatal("profile is not admin")
	}
}
