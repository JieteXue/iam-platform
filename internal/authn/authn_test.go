package authn

import "testing"

func TestParseClientPlatforms(t *testing.T) {
	got := parseClientPlatforms("platform-a-api=teaching, platform-b-api=research+project,broken,")
	if len(got) != 2 {
		t.Fatalf("expected 2 clients, got %+v", got)
	}
	if !got["platform-a-api"]["teaching"] || len(got["platform-a-api"]) != 1 {
		t.Fatalf("unexpected platform-a mapping: %+v", got["platform-a-api"])
	}
	if !got["platform-b-api"]["research"] || !got["platform-b-api"]["project"] {
		t.Fatalf("unexpected platform-b mapping: %+v", got["platform-b-api"])
	}
}

func TestAllowedPlatformsDefaultDeny(t *testing.T) {
	all, set := AllowedPlatforms(t.Context())
	if all || len(set) != 0 {
		t.Fatalf("expected default deny, got all=%v set=%v", all, set)
	}
}

func TestClaimsCarryProfileAttributes(t *testing.T) {
	c := claims{
		PreferredUsername: "jsmith",
		Name:              "John Smith",
		GivenName:         "John",
		FamilyName:        "Smith",
		EmployeeID:        "W-1001",
		ChineseName:       "史约翰",
	}
	if got := c.displayName(); got != "John Smith" {
		t.Fatalf("display name from name claim: %q", got)
	}
	if got := c.fullName(); got != "John Smith" {
		t.Fatalf("full name: %q", got)
	}
	if got := firstNonEmpty(c.EmployeeID, c.EmployeeIDAlt); got != "W-1001" {
		t.Fatalf("employee id: %q", got)
	}
	if got := firstNonEmpty(c.ChineseName, c.ChineseNameAlt); got != "史约翰" {
		t.Fatalf("chinese name: %q", got)
	}

	legacy := claims{GivenName: "Jiete", FamilyName: "Xue"}
	if got := legacy.fullName(); got != "Jiete Xue" {
		t.Fatalf("name built from given/family: %q", got)
	}
}
