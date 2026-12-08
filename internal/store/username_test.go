package store

import "testing"

func TestNormalizeUsernameGitHubRules(t *testing.T) {
	cases := []struct{ raw, email, subject, want string }{
		{"Jet", "", "", "Jet"},
		{"Jet.Xue", "", "", "Jet-Xue"},
		{"  Jet  ", "", "", "Jet"},
		{"Jet--Xue", "", "", "Jet-Xue"},
		{"-Jet-", "", "", "Jet"},
		{"", "Jiete@example.edu", "", "jiete"},
		{"", "", "abc-123", "user-abc-123"},
		{"Jet Xue", "", "", "Jet-Xue"},
		{"张三", "", "s1", "user"},
		{"a1-", "", "", "a1"},
	}
	for _, c := range cases {
		if got := NormalizeUsername(c.raw, c.email, c.subject); got != c.want {
			t.Fatalf("NormalizeUsername(%q,%q,%q) = %q, want %q", c.raw, c.email, c.subject, got, c.want)
		}
	}
	long := NormalizeUsername("a234567890123456789012345678901234567890", "", "")
	if len(long) != usernameMaxLen || !ValidUsername(long) {
		t.Fatalf("long username should be trimmed to %d valid chars, got %q", usernameMaxLen, long)
	}
}

func TestValidUsername(t *testing.T) {
	good := []string{"a", "alice", "W100001", "jet-xue", "J2", "a-b-c", "012345678901234567890123456789012345678"}
	for _, s := range good {
		if !ValidUsername(s) {
			t.Fatalf("expected %q to be valid", s)
		}
	}
	bad := []string{
		"", "-alice", "alice-", "alice--x", "a.b", "a_b", "a b", "alice@example.edu",
		"张三", "alice/../x", "alice?", "0123456789012345678901234567890123456789",
	}
	for _, s := range bad {
		if ValidUsername(s) {
			t.Fatalf("expected %q to be invalid", s)
		}
	}
}
