# Module map

Entry point for new engineers: what each layer owns, which way dependencies point,
and where a new feature belongs. It mirrors the code; update it when the shape
changes. (Chinese version: [modules.md](modules.md).)

## 1. Layers and dependency direction

```
cmd/*  →  internal/app  →  internal/api  →  internal/{mailer,onboarding,…}  →  internal/store  →  internal/model
```

`internal/platform/errs` is the shared failure vocabulary (Kind → HTTP status is
mapped by `api`). Domain packages (`mailer`, `onboarding`, `groups`) depend on
`store`/`notify`/`model` and must never import `internal/api`. Pure policy
helpers may go the other way: `store` calls `groups.DecideMemberAdd` and
`groups.ValidateFilter`, which carry no database code, so there is no cycle.

`internal/arch/arch_test.go` enforces the rules with `go list`:

| Rule | Test |
| --- | --- |
| `store` must not import `api` / `cmd` | `TestStoreDoesNotDependOnTransport` |
| `model` may use only the stdlib + `github.com/google/uuid` | `TestModelStaysDependencyLight` |
| `api` must not import a pgx driver | `TestAPIHasNoDirectDatabaseDriver` |
| `cmd/*` must go through `internal/app` | `TestCommandsOnlyUseApp` |
| Only `internal/app` may import `api` | `TestOnlyAppImportsAPI` |

| Package | Responsibility | Imported by |
| --- | --- | --- |
| `internal/model` | Domain types (User/Platform/Group/Role…), no logic | everyone |
| `internal/store` | Business rules + the only PostgreSQL implementation; transactions, audit, events, `authz_version` | `api`, `app`, CLIs, tests |
| `internal/api` | HTTP: auth context → parsing → call → response | `app` |
| `internal/app` | Assembly: config/store/keycloak/openfga → one `Run*` per process | `cmd` |
| `internal/authn` | JWT/PAT/dev identity, `RequireAdmin` / `RequireAuthenticated` / `RequireService` | `api`, `app` |
| `internal/keycloak` | Admin API client, user profile, token mappers; the single writer for profile data (`UpdateUserProfile`, ADR 0004) | `app`, `api` (via Options) |
| `internal/openfga` | OpenFGA client; model source in `authorization/openfga-model/` | `app`, projectors |
| `internal/access` | Authorization vocabulary: code format for roles/permissions/resources (shared with tooling) | `store` |
| `internal/identity` | Registration policy: approval status, email-domain allowlist, usable display name | `store` |
| `internal/attributes` | Catalogue of shareable user attributes (category/L1–L4/claim/API field) | `api`, `store`, `app` |
| `internal/scim` | SCIM 2.0 types, filter parsing, meta | `api` |
| `internal/notify` | SMTP sender, templates, `Throttled` | `api`, `app` |
| `internal/mailer` | Delivery policy: per-recipient throttle, queue insert, audit | `api`, `onboarding` |
| `internal/onboarding` | Invitation lifecycle (create/resend, emailed-or-not, rendering) | `api` |
| `internal/webhook` | Outbound delivery (private/loopback blocked) | `app` |
| `internal/outbox` / `internal/reconcile` | Project events to OpenFGA tuples / reconcile | `app` |
| `internal/metrics` / `internal/telemetry` | Prometheus / OTel | everyone |
| `internal/secretbox` | AES-GCM sealing (GitHub tokens, SMTP passwords) | `store`, `app` |
| `internal/cache` | Authorization decision cache and shared rate-limit counter | `app`, `store` |
| `internal/config` | Environment parsing + `Validate()` | `app`, `cmd` |
| `internal/github` | GitHub REST calls (star/unstar) | `api`, `app` |
| `internal/profile` | IAM ↔ Keycloak drift compare and `-fix` backfill | `cmd/iam-profile-reconcile` |
| `internal/iamctl` | CLI catalogue (`catalog.json`) and declarative apply | `cmd/iamctl` |

## 2. Request lifecycle

1. **chi middleware** (`internal/api/routes.go`): RequestID → RealIP → otelhttp → metrics → Logger → Recoverer → Timeout(30s) → CORS.
2. **Audience groups**: `RequireAdmin` (global), `RequireAuthenticated` (self), `RequireService` (machine). Self/admin groups also add `requireLiveSession` and `recordSessionDevice`.
3. **Handler**: parse path/query/JSON, read `authn.Identity` (with `TokenPlatforms`), enforce ownership (`requirePlatformAdmin`, `tokenAllowsPlatform`).
4. **Store**: reads/writes inside `withTx`; writes call `auditAndOutbox` (audit + domain event + `iam_authz_version` bump) which invalidates the decision cache.
5. **Authorization**: `store.Check` computes the source (direct binding / group inheritance / inclusion / filter), result cached; the outbox projects tuples into OpenFGA in shadow/enforced mode.

## 3. Extension points

| Task | Code | Migration | Keycloak |
| --- | --- | --- | --- |
| Onboard a platform | `store/orgs_platforms.go`, `api/handlers_platform_oidc.go`, console `views/platform/tab-signin.tsx`, guide `docs/guides/platform-onboarding.md` | usually none | yes: `<code>-web` client + redirect allowlist |
| Add a shareable attribute | one entry in `internal/attributes/catalog.go`; honour its Level in `/me/profile` and invitation trimming | no (table `0034_attribute_sharing.sql`) | yes: `iam-attr-<claim>` mapper + client scope |
| Add a permission or role | data only (console/CLI); codes validated by `store/code_format.go`; decisions in `store/authz.go` | no | no |
| Add a write endpoint | handler + `routes_*.go` → store method (`withTx` + `auditAndOutbox`) → `api/openapi.yaml` → platform routes must appear in `internal/iamctl/catalog.json` (`TestCatalogCoversPlatformRoutes`) | maybe | no |
| Add a background process | `internal/app/<name>.go` exposing `Run<Name>(ctx)`; thin `cmd/<binary>`; deployment unit | no | no |
| Add a writable user field | register ownership → `internal/attributes/catalog.go` → realm user profile → `keycloak.UpdateUserProfile` → `/me/profile` trimming → drift list | no | yes |

## 4. Frontend (`web/auth-portal/src/`)

`src/features/<name>/` holds self-contained product areas (currently `me`: the
account surfaces). Features import the design system, console primitives and
API clients; only the router imports a feature. See `src/features/README.md`.

| Path | Contents |
| --- | --- |
| `features/*` | Product areas (me, groups, global-groups, platforms, users, onboarding, audit, templates); `admin/views/*.tsx` keeps only compatibility shells |
| `features/groups/*` | Groups feature: `index.tsx` container, `core.ts`/`derived.ts` pure logic, `actions/` mutations, `context.tsx` state |
| `features/platforms/*` | Platform list, detail container and tabs; `tabs/platform-email.tsx`, `tabs/platform-audit.tsx` cards |
| `admin/finder/*` | Finder primitives: columns/pane, `useFinderSelection`, `useKeyboard`, pure `selection.ts` |
| `admin/api/*` | Domain clients (`users` / `groups` / `platforms` / `audit` / `tokens` / `github`), aggregated in `index.ts` |
| `admin/ui/*` | Design-system components (`buttons` / `fields` / `card` / `row` / `badges` / `skeletons`) |
| `components/ui/*` | Business-free primitives (button/input/dialog/menu/switch, shadcn style) |

`views/groups.tsx`, `admin/api.ts`, `admin/ui.tsx` are compatibility re-export
shells: new code imports the directory, not the shell.

## 5. Testing conventions

- `internal/api/testkit_test.go` holds the shared fixtures (`newPlatformAdminEnv`, `apiCall`, `decodeInto`, factories `tkUserID`/`tkPlatform`/`tkRole`/`tkGroup`/`tkBinding`).
- One topic per file: `api/<topic>_test.go` with matching test prefixes, so top-level names do not collide.
- One database per workflow: `TEST_DATABASE_URL='postgres://localhost:5432/iam_test_<name>?sslmode=disable'`, run with `-p 1`.
- Gate: `make check` (layout guard → gofmt → deployment guard → go build → go vet → arch rules → `go test ./internal/... -p 1` → portal `tsc` + `vite build`), defined in `scripts/check.sh`.
- `make layout` fails on a Go file over 600 lines, a `.tsx` over 600 lines, an `internal/<pkg>` missing from this document, or an unexpected top-level entry — the cheap way to stop the tree from sprawling.
- Contract tests: `internal/api/catalog_contract_test.go` (platform routes ↔ iamctl catalogue); `api/openapi.yaml` is maintained by hand.

## 6. Where to start

| I want to… | Start at |
| --- | --- |
| Add an HTTP endpoint | `internal/api/routes_*.go` + handler + store method + `api/openapi.yaml` |
| Change an authorization decision | `internal/store/authz.go`, read `authz_matrix_test.go` first |
| Add a background process | `internal/app/` `Run*` + thin `cmd/<name>/` |
| Expose a field to platforms | `internal/attributes/catalog.go` + `/me/profile` trimming + Keycloak mapper |
| Change the console | `web/auth-portal/src/admin/views/*`; shared logic in `admin/finder` / `admin/api` |
| Add a CLI command | `internal/iamctl/catalog.json` + `catalog.go` + contract test |

## 7. Profile ownership

`iam_user` / `iam_identity` are the source of truth; Keycloak is a projection.
Credentials, MFA, `emailVerified` and sessions belong to Keycloak; name, Chinese
name, student/staff ID, email, username and `githubLogin` belong to IAM (see
ADR 0004).

- Writes go through `keycloak.UpdateUserProfile` (read-merge-write); never PUT a
  whole user object. `scripts/check.sh` blocks deployment scripts that do.
- A new attribute must exist both in the realm user profile and in
  `internal/attributes/catalog.go`, otherwise Keycloak drops it.
- Drift is repaired by `iam-profile-reconcile` (15 min, `-fix` writes Keycloak
  from IAM), metric `iam_profile_drift_total{field}`. It never writes back to IAM.
