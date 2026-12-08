package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

// Test kit: shared HTTP harness + fixture factories used by every api test.
// Package-level identifiers here use the `tk` prefix (see README) so that
// per-feature test files can define their own helpers without collisions.

// platformAdminEnv is a fully wired API server backed by a seeded test database.
type platformAdminEnv struct {
	t       *testing.T
	handler http.Handler
	st      *store.Store
}

func newPlatformAdminEnv(t *testing.T) *platformAdminEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.Exec(ctx, `TRUNCATE iam.iam_user, iam.iam_identity, iam.iam_platform,
		iam.iam_group, iam.iam_group_member, iam.iam_role, iam.iam_permission, iam.iam_role_permission,
		iam.iam_resource, iam.iam_group_role_binding, iam.iam_user_role_binding,
		iam.iam_audit_log, iam.iam_outbox_event CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	seed, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if err := st.Exec(ctx, string(seed)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	auth, err := authn.New(ctx, config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	return &platformAdminEnv{t: t, handler: NewWithOptions(st, auth, Options{Registration: devPolicy()}), st: st}
}

// do performs a request as `actor` (empty actor == global admin in dev mode).
func (e *platformAdminEnv) do(method, path, actor string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatalf("encode: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func decodeInto[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

// newRequest/serve are small helpers shared by provisioning tests.
func newRequest(method, path string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func serve(e *platformAdminEnv, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, r)
	return rec
}

// devPolicy enables username linking so X-IAM-Dev-User can act as seeded users.
func devPolicy() store.ProvisionPolicy {
	return store.ProvisionPolicy{Mode: "invite", LinkByVerifiedEmail: true, LinkByUsername: true}
}

// apiCall performs a request and decodes the JSON body, failing on unexpected status.
func apiCall(t *testing.T, env *platformAdminEnv, method, path, actor string, body any) (int, map[string]any) {
	t.Helper()
	rec := env.do(method, path, actor, body)
	if rec.Code < 200 || rec.Code >= 300 {
		t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return rec.Code, out
}

// --- fixture factories (`tk` prefix) ---
// They call the store directly (same actor strings as the HTTP harness would)
// so tests can arrange state in one line without hand-rolling request bodies.

// tkUserID resolves a seeded username to its UUID; empty means "alice".
func tkUserID(t *testing.T, env *platformAdminEnv, username string) uuid.UUID {
	t.Helper()
	if username == "" {
		username = "alice"
	}
	u, err := env.st.FindUserByUsername(context.Background(), username)
	if err != nil {
		t.Fatalf("testkit: cannot resolve user %q: %v", username, err)
	}
	return u.ID
}

// tkPlatform creates a platform owned by `actor` (or alice when actor is "").
func tkPlatform(t *testing.T, env *platformAdminEnv, actor, code string) model.Platform {
	t.Helper()
	var owners []uuid.UUID
	if id := tkUserID(t, env, actor); id != uuid.Nil {
		owners = []uuid.UUID{id}
	}
	p, err := env.st.CreatePlatform(context.Background(), model.CreatePlatformInput{
		Code:         code,
		Name:         "Platform " + code,
		OwnerUserIDs: owners,
	}, "testkit")
	if err != nil {
		t.Fatalf("testkit: create platform %q: %v", code, err)
	}
	return p
}

// tkRole creates a role inside platformID as `actor`.
func tkRole(t *testing.T, env *platformAdminEnv, actor string, platformID uuid.UUID, code string) model.Role {
	t.Helper()
	r, err := env.st.CreateRole(context.Background(), platformID, model.CreateRoleInput{
		Code: code,
		Name: "Role " + code,
	}, tkActorName(actor))
	if err != nil {
		t.Fatalf("testkit: create role %q: %v", code, err)
	}
	return r
}

// tkGroup creates a PLATFORM group when platformID is set, GLOBAL otherwise.
func tkGroup(t *testing.T, env *platformAdminEnv, actor string, platformID *uuid.UUID, code string) model.Group {
	t.Helper()
	groupType := "GLOBAL"
	if platformID != nil {
		groupType = "PLATFORM"
	}
	g, err := env.st.CreateGroup(context.Background(), model.CreateGroupInput{
		Code:       code,
		Name:       "Group " + code,
		GroupType:  groupType,
		PlatformID: platformID,
	}, tkActorName(actor))
	if err != nil {
		t.Fatalf("testkit: create group %q: %v", code, err)
	}
	return g
}

// tkBinding binds groupID to roleID on platformID (GLOBAL scope).
func tkBinding(t *testing.T, env *platformAdminEnv, actor string, platformID, roleID, groupID uuid.UUID) model.GroupRoleBinding {
	t.Helper()
	b, err := env.st.CreateGroupBinding(context.Background(), model.CreateGroupBindingInput{
		GroupID:    groupID,
		PlatformID: platformID,
		RoleID:     roleID,
		Scope:      model.Scope{Type: "GLOBAL"},
	}, tkActorName(actor))
	if err != nil {
		t.Fatalf("testkit: create binding: %v", err)
	}
	return b
}

func tkActorName(actor string) string {
	if actor == "" {
		return "testkit-admin"
	}
	return actor
}
