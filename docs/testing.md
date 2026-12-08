# Testing

> 手工 UI 验收清单在 operations/manual-test-checklist.md（仅私有仓）。

Two layers run in CI-sized bites: fast structural checks, then the full suite on
a throwaway database.

## `make check` — run before every commit

```bash
make check
```

Runs, in order, failing at the first problem:

| step | command | notes |
|---|---|---|
| format | `gofmt -l ./cmd ./internal ./database` | prints offenders, never rewrites |
| deploy guard | `grep` over `deployment/prod/*.sh` | fails if a script PUTs a whole Keycloak user (`kcadm update users/<id> -f`); see below |
| build | `go build ./...` | |
| vet | `go vet ./...` | |
| layering | `go test ./internal/arch -count=1` | import-direction rules (see `docs/decisions/0002-layering.md`) |
| Go tests | `dropdb/createdb iam_test_check` + `go test ./internal/... -p 1` | throwaway DB, safe next to other work |
| portal | `tsc --noEmit` + `vite build` | `VITE_AUTH_MODE=oidc` build settings |

`scripts/check.sh` prints per-step timings and a summary table. Useful knobs:

- `CHECK_DB=iam_test_other make check` — different database name.
- `KEEP_DB=1 make check` — reuse the existing check database (skips recreate).
- `make fmt-check` — only the gofmt gate.
- `make test-fresh` — only recreate `iam_test_check` and run the Go suite.

## Deployment guard: no whole-user PUTs

Keycloak treats `kcadm update users/<id> -f file.json` as a **full replace** and
clears every field the file does not carry — that is how profiles were wiped
before. `scripts/check.sh` therefore greps `deployment/prod/*.sh` for
`update users/<id> … -f` and fails with the offending lines; scripts must send
targeted `-s key=value` or `-s attributes=<json>` updates instead.
`update users/profile` is the realm's user-profile *schema*, not a user, and is
exempt. Ownership of each field (IAM writes, Keycloak projects) is in
`docs/decisions/0004-profile-ownership.md`.

## Rules of thumb

- One feature, one `*_test.go`; helpers live in `internal/api/testkit_test.go` (`apiCall`, `decodeInto`, `tk*` fixtures).
- Package-level test symbols carry a file prefix (`tk_`, `mf_`, `as_`, `wp_`) so parallel edits never collide.
- Every test truncates or registers `t.Cleanup`; parallel workers must each use their own database (`iam_test_w1`…`iam_test_w4`), never a shared one.
- Behaviour changes need a test that fails before and passes after; refactors need the tests to stay green untouched.

## Browser end-to-end (`make e2e`)

The Playwright suite drives the **deployed** portal through the real Keycloak
login, so it catches what unit tests cannot: a broken redirect, a dialog that
never opens, a toast that never fires.

```bash
make e2e                        # every spec in web/auth-portal/e2e
bash scripts/e2e.sh e2e/login.spec.ts   # one file
bash scripts/e2e.sh --headed            # watch it run
```

Specs: `login` (OIDC redirect + registration block), `console` (shell, sidebar,
command palette), `finder` (columns, keyboard, rubber-band, context menu),
`platform` (tabs, roles, sign-in panel), `session` (device list, sign-out),
`rules` (join-code/registration copy) and `responsive` (iPhone 390×844 and
360×780: no page-level overflow, no console errors).

Credentials live in an untracked `.env.e2e` at the repo root (git-ignored; the
specs read Keycloak-safe defaults if absent, and fail fast with a clear message):

```bash
E2E_BASE=https://iam.example.com
E2E_USER=e2e-runner
E2E_PASSWORD=<password>
```

**Test account.** `e2e-runner` is a throwaway Keycloak user in realm `main`
(`e2e-runner@example.edu`, `employeeId=E2E0001`, realm role `iam-admin`).
Recreate it on prod with `kcadm create users` + `kcadm set-password` +
`kcadm add-roles --rolename iam-admin`, then rotate `.env.e2e` via `bash scripts/rotate-e2e-password.sh`
(runs `kcadm set-password`, rewrites the git-ignored `.env.e2e`, prints the new
password once; run it on prod or set `KCADM`/`KC_ADMIN_PASSWORD`). It is not an
IAM-platform administrator, so specs must not assume editing state beyond what a
global admin can read (Profile Sync is a dry run that reports "Already in sync").

**Rules.** Workers run serially (`workers: 1`) against production, one browser at
a time; traces and screenshots are kept only on failure. Each run writes to its
own `test-results/run-*/` directory so parallel workers on one checkout never
clobber each other's traces. Do not weaken an assertion to make a spec pass —
fix the product, or file the finding.

**Fixtures.** Specs that need sibling/nested groups build them through the admin
API first (`web/auth-portal/e2e/fixtures.ts`), prefixed `e2e-fx-`, and delete them
afterwards even when an assertion throws. Deletion is the normal soft delete, so
each run leaves a few tombstones behind; reclaim them with
`iam-maintenance -purge-deleted-groups-older-than 30d` (see
`docs/operations/monitoring.md`).

**Updating a baseline.** When a page intentionally changes copy or layout,
update the spec in the same commit and re-run `make e2e`; a spec that only
passes because its selector was loosened is worse than no spec.

## Deploy-time verification

`deploy-all` is the integration gate: it runs `verify-all.sh` (health, edge
headers, services, authorization, metrics, OpenFGA, guarded endpoints, timers,
iamctl checksums, backups) and then `doctor.sh` (consistency). Only
`deploy-all complete` means verify+doctor both passed; optional `configure-*`
steps that print `WARNING: <script> failed` do **not** abort the deploy, so grep
the log for `WARNING` after every run and fix what it names. After
deploying, probe `/healthz`, `/readyz`, the portal asset hash and `/metrics`
before calling a release done.
