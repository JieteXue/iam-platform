package scim

import "testing"

func TestParseFilter(t *testing.T) {
	cases := []struct {
		raw     string
		attr    string
		value   string
		wantErr bool
	}{
		{raw: `userName eq "Alice"`, attr: "userName", value: "Alice"},
		{raw: `USERNAME EQ "alice"`, attr: "userName", value: "alice"},
		{raw: `emails.value eq "a@b.c"`, attr: "emails.value", value: "a@b.c"},
		{raw: `displayName eq "研发"`, attr: "displayName", value: "研发"},
		{raw: `userName eq alice`, attr: "userName", value: "alice"},
		{raw: ``, attr: ""},
		{raw: `userName co "a"`, wantErr: true},
		{raw: `displayName eq`, wantErr: true},
		{raw: `unknown eq "x"`, wantErr: true},
	}
	for _, tc := range cases {
		f, err := ParseFilter(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if tc.attr == "" {
			if f != nil {
				t.Fatalf("%q: expected nil filter", tc.raw)
			}
			continue
		}
		if f == nil || f.Attribute != tc.attr || f.Value != tc.value {
			t.Fatalf("%q: got %+v", tc.raw, f)
		}
	}
}

func TestFilterMatching(t *testing.T) {
	f, err := ParseFilter(`userName eq "Alice"`)
	if err != nil {
		t.Fatal(err)
	}
	if !f.MatchesUser("alice", "") || f.MatchesUser("alicia", "") {
		t.Fatalf("userName matching is not exact case-insensitive")
	}
	if !f.ValidForUsers() || f.ValidForGroups() {
		t.Fatalf("userName must be valid for users only")
	}
	g, err := ParseFilter(`displayName eq "研发"`)
	if err != nil {
		t.Fatal(err)
	}
	if !g.MatchesGroup("研发") || g.MatchesGroup("研发部") {
		t.Fatalf("displayName matching is not exact")
	}
}
