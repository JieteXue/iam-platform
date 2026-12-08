package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func mintWithScopes(t *testing.T, env *patHTTPEnv, name string, scopes []string) patHTTPCreated {
	t.Helper()
	body := map[string]any{"name": name}
	if scopes != nil {
		body["scopes"] = scopes
	}
	rec := env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint %q: %d %s", name, rec.Code, rec.Body.String())
	}
	return decodeInto[patHTTPCreated](t, rec)
}

func TestAPITokenHTTPScopes(t *testing.T) {
	env := newPATHTTPEnv(t)

	t.Run("default is capability-filtered", func(t *testing.T) {
		tok := mintWithScopes(t, env, "default-"+uuid.NewString(), nil)
		has := func(s string) bool {
			for _, v := range tok.Token.Scopes {
				if v == s {
					return true
				}
			}
			return false
		}
		if !has("profile:read") || !has("tokens:write") {
			t.Fatalf("default scopes must include read + tokens:write, got %v", tok.Token.Scopes)
		}
		if has("admin:read") || has("admin:write") {
			t.Fatalf("a non-admin's default token must not carry admin scopes: %v", tok.Token.Scopes)
		}
	})

	t.Run("unknown or over-privileged scope rejected", func(t *testing.T) {
		rec := env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", map[string]any{"name": "bad", "scopes": []string{"nonsense"}})
		if rec.Code != http.StatusUnprocessableEntity || authzErr(t, rec).Error.Code != "validation_failed" {
			t.Fatalf("unknown scope: %d %s", rec.Code, rec.Body.String())
		}
		rec = env.do(http.MethodPost, "/api/v1/me/api-tokens", "alice", map[string]any{"name": "admin", "scopes": []string{"admin:read"}})
		if rec.Code != http.StatusUnprocessableEntity || authzErr(t, rec).Error.Code != "scope_not_allowed" {
			t.Fatalf("admin scope as non-admin: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("read scope cannot write", func(t *testing.T) {
		tok := mintWithScopes(t, env, "reader-"+uuid.NewString(), []string{"profile:read"})
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/profile", tok.Secret, nil); rec.Code != http.StatusOK {
			t.Fatalf("read scope should allow GET: %d %s", rec.Code, rec.Body.String())
		}
		rec := doBearer(t, env.oidc, http.MethodPatch, "/api/v1/me/profile", tok.Secret, map[string]any{"first_name": "X"})
		if rec.Code != http.StatusForbidden || authzErr(t, rec).Error.Code != "insufficient_scope" {
			t.Fatalf("read-only token must not write: %d %s", rec.Code, rec.Body.String())
		}
		if msg := authzErr(t, rec).Error.Message; !strings.Contains(msg, "profile:write") {
			t.Fatalf("error should name the missing scope, got %q", msg)
		}
	})

	t.Run("write scope does not imply read across groups", func(t *testing.T) {
		tok := mintWithScopes(t, env, "writer-"+uuid.NewString(), []string{"tokens:write"})
		if rec := doBearer(t, env.oidc, http.MethodGet, "/api/v1/me/api-tokens", tok.Secret, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("tokens:write must not grant read: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("child cannot widen scopes", func(t *testing.T) {
		parent := mintWithScopes(t, env, "parent-"+uuid.NewString(), []string{"tokens:write"})
		rec := doBearer(t, env.oidc, http.MethodPost, "/api/v1/me/api-tokens", parent.Secret, map[string]any{
			"name": "wide", "scopes": []string{"profile:read"},
		})
		if rec.Code != http.StatusForbidden || authzErr(t, rec).Error.Code != "forbidden" {
			t.Fatalf("child widening scopes must be forbidden: %d %s", rec.Code, rec.Body.String())
		}
	})
}

func TestAPITokenChildInheritsScopesWhenOmitted(t *testing.T) {
	env := newPATHTTPEnv(t)
	parent := mintWithScopes(t, env, "parent-inherit-"+uuid.NewString(), []string{"tokens:write", "profile:read"})
	rec := doBearer(t, env.oidc, http.MethodPost, "/api/v1/me/api-tokens", parent.Secret, map[string]any{"name": "child"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("child with omitted scopes: %d %s", rec.Code, rec.Body.String())
	}
	child := decodeInto[patHTTPCreated](t, rec)
	have := map[string]bool{}
	for _, s := range child.Token.Scopes {
		have[s] = true
	}
	if !have["profile:read"] || !have["tokens:write"] {
		t.Fatalf("child must inherit parent scopes, got %v", child.Token.Scopes)
	}
	if have["sessions:read"] || have["admin:read"] {
		t.Fatalf("child must not gain scopes the parent lacks, got %v", child.Token.Scopes)
	}
}
