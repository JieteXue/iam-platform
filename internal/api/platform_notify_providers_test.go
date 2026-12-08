package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// platformNotifyProviderFixture creates a fresh platform whose owner is alice
// (the seed's teaching super administrator) and returns its id plus the base
// path the platform-administrator surface would live under.
func platformNotifyProviderFixture(t *testing.T, e *platformAdminEnv) (uuid.UUID, string) {
	t.Helper()
	alice := "a1111111-1111-4111-8111-111111111111"
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code":           "smtp-" + uuid.NewString()[:8],
		"name":           "SMTP platform",
		"owner_user_ids": []string{alice},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	return created.ID, "/api/v1/platform-admin/" + created.ID.String() + "/notify-providers"
}

// TestPlatformNotifyProvidersGlobalSurfaceIsAdminOnly pins today's security
// boundary: SMTP delivery providers are a global-administrator resource, so a
// platform owner cannot reach them through the admin surface.
func TestPlatformNotifyProvidersGlobalSurfaceIsAdminOnly(t *testing.T) {
	e := newPlatformAdminEnv(t)
	platformID, base := platformNotifyProviderFixture(t, e)

	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/notify-providers", nil},
		{http.MethodPost, "/api/v1/notify-providers", map[string]any{
			"name":        "smuggled-" + uuid.NewString()[:8],
			"platform_id": platformID.String(),
			"config": map[string]any{
				"host": "smtp.example.test", "port": 587,
				"from": "iam@example.test", "tls": "starttls",
			},
		}},
	} {
		if rec := e.do(tc.method, tc.path, "alice", tc.body); rec.Code != http.StatusForbidden {
			t.Fatalf("platform owner %s %s: want 403, got %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// The platform-scoped surface exists and is reachable by the platform
	// owner, while the global surface above stays closed to her.
	if rec := e.do(http.MethodGet, base, "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("platform owner GET %s: want 200, got %d %s", base, rec.Code, rec.Body.String())
	}
}

// TestPlatformNotifyProvidersContract is the test-first contract for
// "a platform administrator maintains their own platform's SMTP provider".
func TestPlatformNotifyProvidersContract(t *testing.T) {
	e := newPlatformAdminEnv(t)
	platformID, base := platformNotifyProviderFixture(t, e)
	otherPlatformID, otherBase := platformNotifyProviderFixture(t, e)

	if rec := e.do(http.MethodGet, base, "alice", nil); rec.Code != http.StatusOK {
		t.Fatalf("list own providers: want 200, got %d %s", rec.Code, rec.Body.String())
	}

	// 1. Create a platform-owned provider. A platform_id in the body pointing
	// elsewhere must be ignored in favour of the path platform.
	name := "smtp-" + uuid.NewString()[:8]
	rec := e.do(http.MethodPost, base, "alice", map[string]any{
		"name":        name,
		"platform_id": otherPlatformID.String(),
		"config": map[string]any{
			"host": "smtp.own.test", "port": 587, "username": "own@example.test",
			"password": "s3cret", "from": "IAM <own@example.test>", "tls": "starttls",
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create own provider: want 201, got %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		ID          uuid.UUID  `json:"id"`
		PlatformID  *uuid.UUID `json:"platform_id"`
		PasswordSet bool       `json:"password_set"`
	}](t, rec)
	if created.PlatformID == nil || *created.PlatformID != platformID {
		t.Fatalf("provider not pinned to the path platform: %s", rec.Body.String())
	}
	// 4. Credential redaction.
	if !created.PasswordSet || strings.Contains(rec.Body.String(), "s3cret") || strings.Contains(rec.Body.String(), `"password"`) {
		t.Fatalf("create response leaked the SMTP credential: %s", rec.Body.String())
	}

	// 3. Another platform's provider is invisible through this path: the row is
	// created on the second platform and must answer 404 through the first.
	rec = e.do(http.MethodPost, otherBase, "alice", map[string]any{
		"name": "smtp-other-" + uuid.NewString()[:8],
		"config": map[string]any{
			"host": "smtp.other.test", "port": 587,
			"from": "IAM <other@example.test>", "tls": "starttls",
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create other-platform provider: %d %s", rec.Code, rec.Body.String())
	}
	other := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	if rec := e.do(http.MethodGet, base+"/"+other.ID.String(), "alice", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign provider via own path: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPatch, base+"/"+other.ID.String(), "alice", map[string]any{"enabled": false}); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign provider patch via own path: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	// A plain user (bob) is not an administrator of this platform.
	if rec := e.do(http.MethodGet, base, "bob", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin on platform surface: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Global providers are read-only for platform administrators.
	adminRec := e.do(http.MethodPost, "/api/v1/notify-providers", "", map[string]any{
		"name": "global-" + uuid.NewString()[:8],
		"config": map[string]any{
			"host": "smtp.global.test", "port": 465, "password": "global-secret",
			"from": "IAM <global@example.test>", "tls": "implicit",
		},
	})
	if adminRec.Code != http.StatusCreated {
		t.Fatalf("create global provider: %d %s", adminRec.Code, adminRec.Body.String())
	}
	global := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, adminRec)
	if rec := e.do(http.MethodPatch, base+"/"+global.ID.String(), "alice", map[string]any{"enabled": false}); rec.Code != http.StatusForbidden {
		t.Fatalf("platform admin patching a global provider: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodDelete, base+"/"+global.ID.String(), "alice", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("platform admin deleting a global provider: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Test sends are scoped and never echo the SMTP endpoint or password.
	bad := e.do(http.MethodPost, base, "alice", map[string]any{
		"name": "unreachable-" + uuid.NewString()[:8],
		"config": map[string]any{
			"host": "127.0.0.1", "port": 1, "password": "s3cret",
			"from": "IAM <own@example.test>", "tls": "none",
		},
	})
	if bad.Code != http.StatusCreated {
		t.Fatalf("create unreachable provider: %d %s", bad.Code, bad.Body.String())
	}
	unreachable := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, bad)
	rec = e.do(http.MethodPost, base+"/"+unreachable.ID.String()+"/test", "alice", map[string]any{"to": "receiver@example.test"})
	if rec.Code != http.StatusOK {
		t.Fatalf("test send: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	sent := decodeInto[struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}](t, rec)
	if sent.OK || sent.Error == "" {
		t.Fatalf("unreachable SMTP should report ok=false: %+v", sent)
	}
	if strings.Contains(sent.Error, "s3cret") || strings.Contains(sent.Error, "127.0.0.1") {
		t.Fatalf("test-send error leaks endpoint or credential: %q", sent.Error)
	}
}
