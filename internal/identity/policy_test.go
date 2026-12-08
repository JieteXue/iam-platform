package identity

import "testing"

func TestApprovalStatus(t *testing.T) {
	if got := ApprovalStatus("open"); got != "active" {
		t.Fatalf("open = %q", got)
	}
	for _, mode := range []string{"invite", "closed", ""} {
		if got := ApprovalStatus(mode); got != "pending" {
			t.Fatalf("%q = %q", mode, got)
		}
	}
}

func TestDomainAllowed(t *testing.T) {
	allowed := []string{"example.edu", "@sub.example.org"}
	cases := map[string]bool{
		"a@example.edu":     true,
		"A@Example.EDU":     true,
		"a@cs.example.edu":  true,
		"a@sub.example.org": true,
		"a@example.com":     false,
		"a@notexample.edu":  false,
		"a@":                false,
		"":                  false,
	}
	for email, want := range cases {
		if got := DomainAllowed(email, allowed); got != want {
			t.Errorf("%q = %v, want %v", email, got, want)
		}
	}
	if DomainAllowed("a@example.edu", nil) {
		t.Error("empty allowlist must not allow anything")
	}
}

func TestUsableDisplayName(t *testing.T) {
	cases := []struct {
		value, username string
		want            bool
	}{
		{"Test User", "demo-user", true},
		{"", "demo-user", false},
		{"  demo-user ", "demo-user", false},
		{"demo-user@example.edu", "demo-user", false},
	}
	for _, tc := range cases {
		if got := UsableDisplayName(tc.value, tc.username); got != tc.want {
			t.Errorf("%q/%q = %v", tc.value, tc.username, got)
		}
	}
}
