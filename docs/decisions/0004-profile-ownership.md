# ADR 0002 — Who owns the user profile: IAM writes, Keycloak projects

Status: accepted · 2026-12 · supersedes the implicit "whichever service wrote last"

## Context

IAM keeps a row per user (`iam.iam_user` + `iam.iam_identity`) and mirrors the
same person into the Keycloak realm so that OIDC clients can log in. Both sides
carry `firstName` / `lastName` / `email` / `username`, so "who is right" was
undefined. Three concrete incidents made that costly:

1. `sync-github-claims.sh` fetched a user and PUT the whole representation back
   (`kcadm update users/<id> -f file.json`). Keycloak treats that as a **full
   replace**, so the fields the script did not carry (`chineseName`,
   `employeeId`, custom attributes) were silently cleared. Users then saw the
   "complete your profile" form for data they had already entered.
2. The profile completion form wrote to Keycloak only; IAM's row kept the old
   values, so `/me/profile`, admin lists and token claims disagreed.
3. Renames flowed in one direction only: an IAM-side change (username case,
   display name) never reached Keycloak until the next login, so the account
   page showed one name and the OIDC claim another.

## Decision

**IAM is the single source of truth for profile data. Keycloak is a projection
that IAM writes into.**

### Field ownership matrix

| Field | Owner | Notes |
|---|---|---|
| credentials (password, OTP/MFA factors) | Keycloak | IAM never reads or stores them |
| `emailVerified` | Keycloak | set by the verification flow, not by IAM |
| sessions, login events, brute-force counters | Keycloak | IAM reads them through the Admin API only |
| realm roles, client scopes, mappers | Keycloak | configured by deployment scripts |
| `firstName`, `lastName` | **IAM** | projected to Keycloak on every write |
| `chineseName` | **IAM** | stored as a Keycloak attribute, projected |
| `employeeId` (学号/工号) | **IAM** | required by the registration policy, projected |
| `email` | **IAM** | must equal Keycloak's login email; `emailVerified` still Keycloak's |
| `username` (login name, case-insensitive unique) | **IAM** | projected; the case-preserving rule lives in the store |
| `githubLogin` / GitHub link | **IAM** (`iam_github_identity`) | projected to the `githubLogin` attribute for claims |
| group membership, roles, permissions | **IAM** | never mirrored to Keycloak |

### Rules

1. **One write path.** Profile writes go through `keycloak.UpdateUserProfile`
   (`internal/keycloak/users.go`): it reads the current user, merges the changed
   fields and the full attribute map, and PATCHes only what IAM owns. No caller
   builds a user object from scratch.
2. **No whole-object PUT from scripts.** `kcadm update users/<id> -f …` is
   forbidden in `deployment/prod/*.sh`; scripts send targeted
   `-s key=value` / `-s attributes=<json>` updates. `scripts/check.sh` gates
   this (`deployment scripts must not PUT a whole Keycloak user`).
   The only exception is `users/profile` — that is the realm's user-profile
   *schema*, not a user.
3. **Registration is the bootstrap exception.** The very first insert creates
   the Keycloak user from the verified token; from then on the rules above
   apply. Bootstrap must still merge into the IAM row, never overwrite an
   existing one.
4. **Reads never trust Keycloak for owned fields.** `/me/profile`, admin lists,
   SCIM output and token claims are sourced from IAM (claims via mappers that
   read the projected attributes).
5. **Schema changes are declared, not assumed.** A new attribute must be
   declared in the realm's user profile *and* added to
   `internal/attributes/catalog.go`; otherwise Keycloak drops it on write
   (the `githubLogin` incident, fixed in `7e3b9da`).

### Drift handling

Writes can still be lost (a Keycloak restore, a manual admin edit in the
Keycloak console, a crashed process between the IAM commit and the projection).

Drift is repaired by a scheduled job, never by "last writer wins":

- `iam-profile-reconcile` — runs every 15 minutes; compares IAM's row with the
  Keycloak user and, with `-fix`, rewrites Keycloak to match IAM (never the
  other way around). Same shape as `iam-reconcile` for OpenFGA tuples:
  read-only by default, `-fix` to repair, exits non-zero when drift remains.
- Metric `iam_profile_drift_total{field}` counts repaired/observed drifts per
  field so the condition is visible in Prometheus instead of being discovered
  by a user filling in a form twice.
- Manual command for an operator: `sudo iam-profile-reconcile` (dry-run table) then
  `sudo iam-profile-reconcile -fix`; `-issuer` picks the managed identity issuer and
  `-include-github=false` skips the `githubLogin` attribute.

Projection is **additive**: IAM stores one `display_name`, so a Latin name is
split into `firstName`/`lastName`, a CJK name fills `chineseName`, and an absent
IAM value means "nothing to say" rather than "clear it". The job therefore never
erases a romanized name Keycloak learned at registration (the bug where Jet was
asked to complete their profile) and converges to zero drift on the second run.

If Keycloak is unreachable the job fails open (logs, no writes); IAM stays
authoritative and the next run retries.

## Why not physically merge the two stores

Three options were considered:

1. **Keycloak as the only store** — would mean IAM groups/roles/permissions and
   the audit log living inside Keycloak's schema. Keycloak has no place for
   them; extending it means a custom SPI, which is version-fragile (26 → 27
   breaks SPIs regularly) and turns every IAM migration into a Keycloak upgrade
   risk.
2. **Custom OIDC server instead of Keycloak** — re-implementing authorization
   code flow, PKCE, refresh rotation, MFA, session and brute-force protection
   is months of security-critical work with no product gain.
3. **Two stores, one owner (chosen)** — the cost is a projection that can
   drift, which is bounded, observable (metric) and repairable (job). Everything
   security-critical (credentials, MFA, sessions) stays in the hardened
   component; everything product-specific stays in IAM's SQL.

Physical merging is a rewrite of the identity layer for a problem that a
15-minute reconciler solves. That trade is not worth taking.

## Checklist for a new profile write path

1. Does the field have an owner in the matrix above? If not, add it here first.
2. Is it declared in the realm user profile (`deployment/prod/configure-registration.sh`)
   and in `internal/attributes/catalog.go`? Undeclared attributes are dropped.
3. Does the write go through `keycloak.UpdateUserProfile` (merge) rather than
   building a user object or calling `kcadm … -f`?
4. Is the IAM row written in the same transaction, and does the response echo
   what was persisted (no optimistic local copy)?
5. Is there a test that asserts the other fields survive the write? (Look at
   `internal/api/profile_completion_test.go` for the pattern.)
