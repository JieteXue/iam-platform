# ADR 0001 — Layering and import direction

Status: accepted · 2026-12

## Decision

The backend is layered `cmd → internal/app → internal/api → internal/store → internal/model`:

- `internal/model` — plain data types, no I/O, no third-party deps except `google/uuid`.
- `internal/store` — SQL and business rules; owns transactions (`withTx`), returns domain errors; never imports HTTP.
- `internal/api` — authentication/authorization context, parameter decoding, calling store, writing JSON; never talks to `pgx` directly.
- `internal/app` — process wiring (`bootstrap`, `server`, outbox, webhook, sync workers). `cmd/*/main.go` stays flag parsing + `app.Run*`.
- `internal/keycloak`, `internal/notify`, `internal/webhook`, `internal/scim`, `internal/authn` are adapters; they may be imported by `api`/`app` but must not import `api`.

These rules are enforced by `internal/arch/arch_test.go` via `go list -deps`:

1. `store` ⇏ `api`, `cmd`.
2. `model` imports only the standard library plus `google/uuid`.
3. `api` ⇏ `pgx`.
4. `cmd` ⇏ `api`, `pgx` (wiring lives in `internal/app`).

## Why no sub-packages inside `internal/api` / `internal/store` (yet)

Both packages share unexported plumbing — `withTx`, `mapError`, `writeJSON`,
`fail`, `decodeJSON`, `platformGroupFor` — that every handler/slice uses.
Splitting into `api/handlers/...` would require exporting that plumbing (or a
parallel mirrored layer), which is a wide, mechanical-but-risky change for no
behavioural gain. Until an API slice is genuinely independent, the rule is
**file-level separation only**: one domain per file with a stable prefix
(`handlers_*`, `platform_admin_*`, `groups_*`), < 420 lines for Go and < 450 for
TSX.

## Adding a layer or a package

1. New adapter (external system): `internal/<name>`, no imports from `api`/`store`.
2. New domain inside `store`: new file with a domain prefix; reuse `withTx`.
3. New HTTP surface: new `routes_*.go` + `handlers_*.go`; keep `routes.go` as wiring only.
4. Any new package must be added to the arch test's allow-list only with a written reason.
