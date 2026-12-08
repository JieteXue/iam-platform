package keycloak

import "testing"

func TestProfileRealNameIgnoresEmailAndUsername(t *testing.T) {
	legacy := Profile{
		Username:  "jet",
		FirstName: "Jiete",
		LastName:  "demo-user@example.edu",
	}
	if got := legacy.DisplayName(); got != "Jiete" {
		t.Fatalf("email-like last name must be ignored, got %q", got)
	}
	if got := legacy.BestEmail(); got != "demo-user@example.edu" {
		t.Fatalf("email should be recovered from the name field, got %q", got)
	}

	placeholder := Profile{Username: "alice", FirstName: "alice"}
	if placeholder.HasRealName() {
		t.Fatalf("username must not count as a real name: %q", placeholder.RealName())
	}

	chinese := Profile{
		Username:   "jsmith",
		FirstName:  "John",
		LastName:   "Smith",
		Attributes: map[string][]string{"chineseName": {"史约翰"}},
	}
	if got := chinese.DisplayName(); got != "史约翰" {
		t.Fatalf("chinese name should win, got %q", got)
	}

	legacyDisplay := Profile{
		Username:   "jsmith",
		FirstName:  "John",
		LastName:   "Smith",
		Attributes: map[string][]string{"displayName": {"John S."}},
	}
	if got := legacyDisplay.DisplayName(); got != "John Smith" {
		t.Fatalf("displayName attribute is no longer used, want first/last, got %q", got)
	}
}

func TestProfileBestEmailPrefersRealEmail(t *testing.T) {
	p := Profile{Email: "real@example.edu", LastName: "other@example.edu"}
	if got := p.BestEmail(); got != "real@example.edu" {
		t.Fatalf("real email should win, got %q", got)
	}
}
