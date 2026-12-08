package api

import "testing"

// The vitals "route" arrives from an unauthenticated browser and becomes a
// Prometheus label, so it must collapse to a small fixed set of values.
func TestNormalizeVitalRoute(t *testing.T) {
	cases := map[string]string{
		"/#/account":             "/account",
		"/#/login?register=1":    "/login",
		"/#/admin/users":         "/admin/users",
		"/#/admin/global-groups": "/admin/global-groups",
		"/#/admin/platforms/665bea71-2de6-44b3-8651-ac1d2c81719e": "/admin/platforms/:id",
		"/#/admin/platforms":                     "/admin/platforms",
		"/#/admin/not-a-view":                    "/admin/other",
		"/#/admin":                               "/admin/other",
		"/evil-path":                             "other",
		"":                                       "/",
		"https://attacker.example/#/admin/users": "other",
	}
	for in, want := range cases {
		if got := normalizeVitalRoute(in); got != want {
			t.Errorf("normalizeVitalRoute(%q) = %q, want %q", in, got, want)
		}
	}
}

// The integration contract is static per process; both encodings must be
// byte-identical between requests and cacheable by the browser.
func TestIntegrationDocIsStableAndCacheable(t *testing.T) {
	env := newPlatformAdminEnv(t)

	first := env.do("GET", "/api/v1/public/integration", "", nil)
	if first.Code != 200 {
		t.Fatalf("json status = %d", first.Code)
	}
	if got := first.Header().Get("Cache-Control"); got == "" {
		t.Fatalf("json response has no Cache-Control")
	}
	second := env.do("GET", "/api/v1/public/integration", "", nil)
	if first.Body.String() != second.Body.String() {
		t.Fatalf("json body not stable between requests")
	}

	md := env.do("GET", "/api/v1/public/integration.md", "", nil)
	if md.Code != 200 || md.Header().Get("Cache-Control") == "" {
		t.Fatalf("markdown status = %d, cache = %q", md.Code, md.Header().Get("Cache-Control"))
	}
	md2 := env.do("GET", "/api/v1/public/integration.md", "", nil)
	if md.Body.String() != md2.Body.String() {
		t.Fatalf("markdown body not stable between requests")
	}
}
