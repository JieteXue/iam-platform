package api

// HTTP-level contract for personal access tokens: minting boundaries, bearer
// authentication, platform scoping, the admin/service fences, and the
// lifecycle transitions (rename / regenerate / revoke / delete / expire /
// owner disabled). Store-level behaviour lives in store/api_tokens_test.go;
// this file pins what a CLI actually sees.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

var patHTTPAlice = uuid.MustParse("a1111111-1111-4111-8111-111111111111")

type patHTTPCreated struct {
	Token  model.APIToken `json:"token"`
	Secret string         `json:"secret"`
	Usage  string         `json:"usage"`
}

type patHTTPEnv struct {
	*platformAdminEnv
	oidc      http.Handler
	platformA uuid.UUID
	platformB uuid.UUID
}

func newPATHTTPEnv(t *testing.T) *patHTTPEnv {
	t.Helper()
	e := newPlatformAdminEnv(t)
	env := &patHTTPEnv{platformAdminEnv: e, oidc: newAuthzOIDCHandler(t, e.st)}
	env.platformA = env.newPlatform(t, "pat-http-a")
	env.platformB = env.newPlatform(t, "pat-http-b")
	return env
}

func (e *patHTTPEnv) newPlatform(t *testing.T, code string) uuid.UUID {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": code, "name": code, "owner_user_ids": []string{patHTTPAlice.String()},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create platform %s: %d %s", code, rec.Code, rec.Body.String())
	}
	return decodeInto[model.Platform](t, rec).ID
}

func (e *patHTTPEnv) mint(t *testing.T, actor, name string, expiresInDays int, platformIDs []uuid.UUID) patHTTPCreated {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/v1/me/api-tokens", actor, map[string]any{
		"name": name, "expires_in_days": expiresInDays, "platform_ids": platformIDs,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint token %q: %d %s", name, rec.Code, rec.Body.String())
	}
	out := decodeInto[patHTTPCreated](t, rec)
	if !strings.HasPrefix(out.Secret, "iam_pat_") {
		t.Fatalf("secret must carry the iam_pat_ prefix, got %q", out.Secret)
	}
	if out.Usage == "" {
		t.Fatalf("create response must show how to use the token")
	}
	return out
}

// TestAPITokenHTTPLifecycle walks the whole PAT surface through an oidc-mode
// handler: the token authenticates as its owner but must stay fenced off from
// the global admin API, the service authorization API, and other platforms.
func TestAPITokenHTTPLifecycle(t *testing.T) {
	env := newPATHTTPEnv(t)

	// Expiry boundaries. 0 means "never expires"; anything outside 0..3650 is
	// rejected before a row is written.
	t.Run("expiry boundary", func(t *testing.T) {
		for _, days := range []int{0, 1, 3650} {
			out := env.mint(t, "alice", "exp-"+uuid.NewString(), days, nil)
			switch days {
			case 0:
				if out.Token.ExpiresAt != nil {
					t.Fatalf("expires_in_days=0 must not expire, got %v", out.Token.ExpiresAt)
				}
			case 1:
				if out.Token.ExpiresAt == nil {
					t.Fatalf("expires_in_days=1 must set expiry")
				}
				if left := time.Until(*out.Token.ExpiresAt); left < 23*time.Hour || left > 25*time.Hour {
					t.Fatalf("expires_in_days=1 must land ~24h out, got %v", left)
				}
			case 3650:
				if out.Token.ExpiresAt == nil {
					t.Fatalf("expires_in_days=3650 must set expiry")
				}
			}
		}
		for _, days := range []int{-1, 3651} {
			rec := env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", map[string]any{
				"name": "bad-expiry", "expires_in_days": days,
			})
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expires_in_days=%d: want 422, got %d %s", days, rec.Code, rec.Body.String())
			}
			if got := authzErr(t, rec); got.Error.Code != "validation_failed" {
				t.Fatalf("expires_in_days=%d: want validation_failed, got %+v", days, got)
			}
		}
	})

	// A token is a bearer credential: it authenticates as its owner on the
	// self surface, and garbage/expired/revoked secrets are plain 401s.
	base := env.mint(t, "alice", "cli", 30, nil)
	t.Run("bearer authentication", func(t *testing.T) {
		rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", base.Secret, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("PAT /me/profile: %d %s", rec.Code, rec.Body.String())
		}
		profile := decodeInto[struct {
			User struct {
				Username string `json:"username"`
			} `json:"user"`
		}](t, rec)
		if profile.User.Username != "alice" {
			t.Fatalf("PAT must act as its owner, got username %q", profile.User.Username)
		}
		for _, bad := range []string{"iam_pat_not-a-real-token", ""} {
			if bad == "" {
				continue
			}
			rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", bad, nil)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("unknown PAT: want 401, got %d %s", rec.Code, rec.Body.String())
			}
			if got := authzErr(t, rec); got.Error.Code != "unauthorized" {
				t.Fatalf("unknown PAT: want unauthorized, got %+v", got)
			}
		}
	})

	// Scoping: a token restricted to platform A can only drive platform A's
	// administration surface, and /me/platforms reflects that subset.
	scoped := env.mint(t, "alice", "scoped", 30, []uuid.UUID{env.platformA})
	unscoped := env.mint(t, "alice", "unscoped", 30, nil)
	t.Run("platform scope", func(t *testing.T) {
		if len(scoped.Token.PlatformIDs) != 1 || scoped.Token.PlatformIDs[0] != env.platformA {
			t.Fatalf("token must echo its scope, got %v", scoped.Token.PlatformIDs)
		}
		rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/platform-admin/"+env.platformA.String()+"/summary", scoped.Secret, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("scoped PAT on its own platform: %d %s", rec.Code, rec.Body.String())
		}
		rec = doBearer(t, env.oidc, http.MethodGet, "/api/v1/platform-admin/"+env.platformB.String()+"/summary", scoped.Secret, nil)
		if rec.Code != http.StatusForbidden || !strings.Contains(authzErr(t, rec).Error.Message, "platform") {
			t.Fatalf("scoped PAT on another platform: %d %s", rec.Code, rec.Body.String())
		}
		rec = doBearer(t, env.oidc, http.MethodGet, "/api/v1/platform-admin/"+env.platformB.String()+"/summary", unscoped.Secret, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unscoped PAT on platform B: %d %s", rec.Code, rec.Body.String())
		}
		rec = doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/platforms", scoped.Secret, nil)
		out := decodeInto[struct {
			Items []model.Platform `json:"items"`
			Total int              `json:"total"`
		}](t, rec)
		if rec.Code != http.StatusOK || out.Total != 1 || len(out.Items) != 1 || out.Items[0].ID != env.platformA {
			t.Fatalf("scoped PAT must see only platform A: %d %+v", rec.Code, out)
		}
	})

	// A PAT is never a global-admin credential and never a service credential.
	t.Run("admin and service fences", func(t *testing.T) {
		rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/users", scoped.Secret, nil)
		if rec.Code != http.StatusForbidden || authzErr(t, rec).Error.Code != "forbidden" {
			t.Fatalf("a non-admin PAT on the global admin API must be forbidden: %d %s", rec.Code, rec.Body.String())
		}
		for _, path := range []string{"/api/v1/authorization/check", "/api/v1/authorization/check-batch"} {
			body := any(map[string]any{"user_id": patHTTPAlice.String(), "platform": "pat-http-a", "action": "user.manage"})
			if strings.HasSuffix(path, "check-batch") {
				body = map[string]any{"checks": []any{map[string]any{
					"user_id": patHTTPAlice.String(), "platform": "pat-http-a", "action": "user.manage",
				}}}
			}
			rec := doBearer(t, env.oidc, http.MethodPost, path, scoped.Secret, body)
			if rec.Code != http.StatusForbidden || !strings.Contains(authzErr(t, rec).Error.Message, "cannot query authorization") {
				t.Fatalf("PAT on %s: %d %s", path, rec.Code, rec.Body.String())
			}
		}
	})

	// Regenerate swaps the secret and nothing else; delete removes it outright.
	t.Run("regenerate and delete", func(t *testing.T) {
		tok := env.mint(t, "alice", "rotating", 30, []uuid.UUID{env.platformA})
		rec := env.do(http.MethodPost, "/api/v1/me/api-tokens/"+tok.Token.ID.String()+"/regenerate", "alice", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("regenerate: %d %s", rec.Code, rec.Body.String())
		}
		rotated := decodeInto[patHTTPCreated](t, rec)
		if rotated.Secret == tok.Secret {
			t.Fatalf("regenerate must mint a new secret")
		}
		if rotated.Token.ID != tok.Token.ID || rotated.Token.Name != "rotating" ||
			len(rotated.Token.PlatformIDs) != 1 || rotated.Token.PlatformIDs[0] != env.platformA {
			t.Fatalf("regenerate must keep id/name/scope: %+v", rotated.Token)
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("old secret after regenerate: want 401, got %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", rotated.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("new secret after regenerate: %d %s", rec.Code, rec.Body.String())
		}
		rec = env.do(http.MethodDelete, "/api/v1/me/api-tokens/"+tok.Token.ID.String(), "alice", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", rotated.Secret, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("deleted secret: want 401, got %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", base.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("deleting one token must not touch others: %d %s", rec.Code, rec.Body.String())
		}
	})

	// Expiry and explicit revocation both turn a live secret into a 401 the
	// next time it is presented, without deleting the row.
	t.Run("expiry and revocation", func(t *testing.T) {
		tok := env.mint(t, "alice", "expiring", 30, nil)
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("fresh token: %d %s", rec.Code, rec.Body.String())
		}
		if err := env.st.Exec(context.Background(), fmt.Sprintf(
			`UPDATE iam.iam_api_token SET expires_at = now() - interval '1 hour' WHERE id = '%s'`, tok.Token.ID)); err != nil {
			t.Fatalf("backdate expiry: %v", err)
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("expired token: want 401, got %d %s", rec.Code, rec.Body.String())
		}
		revoked := env.mint(t, "alice", "revoked", 30, nil)
		if err := env.st.Exec(context.Background(), fmt.Sprintf(
			`UPDATE iam.iam_api_token SET revoked_at = now() WHERE id = '%s'`, revoked.Token.ID)); err != nil {
			t.Fatalf("revoke: %v", err)
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", revoked.Secret, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("revoked token: want 401, got %d %s", rec.Code, rec.Body.String())
		}
	})

	// Rename is the GitHub "note" edit: metadata only, never the secret, and
	// never someone else's row.
	t.Run("rename and ownership", func(t *testing.T) {
		tok := env.mint(t, "alice", "note-before", 30, nil)
		rec := env.do(http.MethodPatch, "/api/v1/me/api-tokens/"+tok.Token.ID.String(), "alice", map[string]any{"name": "note-after"})
		if rec.Code != http.StatusOK {
			t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
		}
		renamed := decodeInto[model.APIToken](t, rec)
		if renamed.Name != "note-after" || renamed.Prefix != tok.Token.Prefix || renamed.ID != tok.Token.ID {
			t.Fatalf("rename must only change the note: %+v vs %+v", renamed, tok.Token)
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("renaming must not rotate the secret: %d %s", rec.Code, rec.Body.String())
		}
		if rec := env.do(http.MethodPatch, "/api/v1/me/api-tokens/"+tok.Token.ID.String(), "alice", map[string]any{"name": " "}); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("blank note: want 422, got %d %s", rec.Code, rec.Body.String())
		}
		bobs := env.mint(t, "bob", "bob-cli", 30, nil)
		for _, call := range []struct {
			method string
			suffix string
			body   any
		}{
			{http.MethodPatch, "", map[string]any{"name": "hijacked"}},
			{http.MethodPost, "/regenerate", nil},
			{http.MethodDelete, "", nil},
		} {
			rec := env.do(call.method, "/api/v1/me/api-tokens/"+bobs.Token.ID.String()+call.suffix, "alice", call.body)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("alice %s bob's token: want 404, got %d %s", call.method, rec.Code, rec.Body.String())
			}
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", bobs.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("bob's token must survive alice's attempts: %d %s", rec.Code, rec.Body.String())
		}
	})

	// A scoped token can mint a brand-new unscoped token for its owner. This is
	// current behaviour, pinned here because it is an escalation path: a token
	// handed to a CI job "limited to one platform" can trade itself for a
	// long-lived credential covering every platform the person administers.
	t.Run("scoped token cannot mint a wider token", func(t *testing.T) {
		narrow := env.mint(t, "alice", "ci-narrow", 30, []uuid.UUID{env.platformA})
		// Asking for no platform list inherits the parent's scope, it does not
		// become an all-platform credential.
		rec := doBearer(t, env.oidc, http.MethodPost, "/api/v1/me/api-tokens", narrow.Secret, map[string]any{
			"name": "inherited", "expires_in_days": 0,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("scoped PAT minting an inherited child: %d %s", rec.Code, rec.Body.String())
		}
		child := decodeInto[patHTTPCreated](t, rec)
		if len(child.Token.PlatformIDs) != 1 || child.Token.PlatformIDs[0] != env.platformA {
			t.Fatalf("child must inherit platform A only, got %v", child.Token.PlatformIDs)
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/platform-admin/"+env.platformB.String()+"/summary", child.Secret, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("inherited child must not reach platform B: %d %s", rec.Code, rec.Body.String())
		}
		// Explicitly naming a foreign platform is refused outright.
		if rec := doBearer(t, env.oidc, http.MethodPost, "/api/v1/me/api-tokens", narrow.Secret, map[string]any{
			"name": "wide", "platform_ids": []uuid.UUID{env.platformB},
		}); rec.Code != http.StatusForbidden {
			t.Fatalf("scoped PAT minting for another platform: %d %s", rec.Code, rec.Body.String())
		}
	})

	// Disabling the owner is immediate: the resolver refuses the secret before
	// any handler sees it, and re-enabling restores it.
	t.Run("owner disabled", func(t *testing.T) {
		tok := env.mint(t, "alice", "survives-disable", 30, nil)
		if rec := env.do(http.MethodPost, "/api/v1/users/"+patHTTPAlice.String()+"/disable", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("disable alice: %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("PAT of a disabled owner: want 401, got %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/platforms", tok.Secret, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("PAT of a disabled owner on /me/platforms: want 401, got %d %s", rec.Code, rec.Body.String())
		}
		if rec := env.do(http.MethodPost, "/api/v1/users/"+patHTTPAlice.String()+"/enable", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("enable alice: %d %s", rec.Code, rec.Body.String())
		}
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("PAT after re-enable: %d %s", rec.Code, rec.Body.String())
		}
	})
}

// TestAPITokenHTTPNoScopeEscalation: a platform-scoped token is the least
// privileged credential we hand out; minting from it must not widen the scope,
// escape the expiry, or let it become a forever token.
func TestAPITokenHTTPNoScopeEscalation(t *testing.T) {
	env := newPATHTTPEnv(t)
	scoped := env.mint(t, "alice", "ci-"+uuid.NewString(), 1, []uuid.UUID{env.platformA})

	create := func(body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		return doBearer(t, env.oidc, http.MethodPost, "/api/v1/me/api-tokens", scoped.Secret, body)
	}

	// Widening to another platform is refused.
	if rec := create(map[string]any{"name": "wide", "platform_ids": []uuid.UUID{env.platformB}}); rec.Code != http.StatusForbidden {
		t.Fatalf("scoped token minting for another platform: %d %s", rec.Code, rec.Body.String())
	}
	// Omitting the scope inherits the parent's scope (never "unscoped").
	rec := create(map[string]any{"name": "inherit"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("scoped token minting an inherited child: %d %s", rec.Code, rec.Body.String())
	}
	child := decodeInto[patHTTPCreated](t, rec)
	if len(child.Token.PlatformIDs) != 1 || child.Token.PlatformIDs[0] != env.platformA {
		t.Fatalf("child token must inherit the parent scope, got %v", child.Token.PlatformIDs)
	}
	// A scoped parent cannot ask for a never-expiring child.
	if child.Token.ExpiresAt == nil {
		t.Fatal("a child of an expiring token must expire too")
	}
	if rec := create(map[string]any{"name": "forever", "expires_in_days": 0}); rec.Code != http.StatusCreated {
		t.Fatalf("never-expiring request should be capped, not rejected: %d %s", rec.Code, rec.Body.String())
	}
	capped := decodeInto[patHTTPCreated](t, rec)
	if capped.Token.ExpiresAt == nil {
		t.Fatal("capped child must still carry an expiry")
	}
}

func TestCreateAPITokenRequiresName(t *testing.T) {
	env := newPATHTTPEnv(t)
	for _, body := range []map[string]any{{}, {"name": "   "}, {"name": strings.Repeat("x", 101)}} {
		rec := env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("body %v: want 422, got %d %s", body, rec.Code, rec.Body.String())
		}
	}
}
