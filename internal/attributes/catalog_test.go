package attributes

import (
	"reflect"
	"strings"
	"testing"
)

func TestCatalogIsConsistent(t *testing.T) {
	cats := map[string]bool{}
	for _, c := range Categories() {
		cats[c.Key] = true
	}
	claims := map[string]string{}
	keys := map[string]bool{}
	for _, a := range All() {
		if a.Key == "" || a.Name == "" || a.Description == "" {
			t.Fatalf("attribute %q is missing fields", a.Key)
		}
		if !cats[a.Category] {
			t.Fatalf("attribute %q has unknown category %q", a.Key, a.Category)
		}
		switch a.Level {
		case L1, L2, L3, L4:
		default:
			t.Fatalf("attribute %q has invalid level %q", a.Key, a.Level)
		}
		if keys[a.Key] {
			t.Fatalf("duplicate key %q", a.Key)
		}
		keys[a.Key] = true
		if a.Claim == "" {
			continue
		}
		for _, reserved := range []string{"sub", "iss", "azp", "sid", "realm_access", "resource_access"} {
			if strings.EqualFold(a.Claim, reserved) {
				t.Fatalf("attribute %q claims protocol field %q", a.Key, a.Claim)
			}
		}
		if other, taken := claims[a.Claim]; taken {
			t.Fatalf("claim %q is used by both %q and %q", a.Claim, other, a.Key)
		}
		claims[a.Claim] = a.Key
	}
}

func TestExpandImpliesEmailVerifiedAndOrders(t *testing.T) {
	got := Expand([]string{"employee_id", "email", "email", "nope"})
	want := []string{"email", "email_verified", "employee_id"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Expand = %v, want %v", got, want)
	}
}

func TestValidateRejectsReservedAndUnknown(t *testing.T) {
	if err := Validate([]string{"github_access_token"}); err == nil {
		t.Fatal("L4 attribute must be rejected")
	}
	if err := Validate([]string{"nonsense"}); err == nil {
		t.Fatal("unknown attribute must be rejected")
	}
	if err := Validate([]string{"username", "email"}); err != nil {
		t.Fatalf("valid set rejected: %v", err)
	}
}

func TestDefaultBundleAndApproval(t *testing.T) {
	want := []string{"user_id", "username", "display_name", "email", "email_verified"}
	if !reflect.DeepEqual(DefaultBundle(), want) {
		t.Fatalf("default bundle = %v", DefaultBundle())
	}
	if RequiresApproval([]string{"user_id", "username"}) {
		t.Fatal("L1-only set must not need approval")
	}
	if !RequiresApproval([]string{"email"}) {
		t.Fatal("email is L2 and needs approval")
	}
	if got := Sensitive([]string{"chinese_name", "email"}); !reflect.DeepEqual(got, []string{"chinese_name"}) {
		t.Fatalf("sensitive = %v", got)
	}
}

func TestGroupedCoversEveryAttributeOnce(t *testing.T) {
	seen := 0
	for _, g := range Grouped() {
		seen += len(g.Attributes)
	}
	if seen != len(All()) {
		t.Fatalf("grouped %d attributes, catalog has %d", seen, len(All()))
	}
}
