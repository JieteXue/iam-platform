# Security policy

## Reporting a vulnerability

Please do **not** open a public issue for a security problem.

Email **security@westlakehive.com** with:

- a short description and the affected endpoint/version,
- reproduction steps (a request, a screenshot, or a failing test),
- the impact you expect, and whether you plan to publish.

You can expect an acknowledgement within 72 hours and a status update within
seven days. Please give us 90 days before disclosing publicly; we will credit
you in the release notes unless you prefer otherwise.

## Scope

- The Go API in `internal/` and `cmd/`, the React portal in `web/auth-portal`,
  and the Keycloak theme in `deployment/keycloak/themes`.
- Out of scope: findings that require a compromised host, brute-forcing an
  operator's own credentials, or vulnerabilities in Keycloak/PostgreSQL
  themselves (report those upstream).

## Handling secrets

This repository contains no credentials. Configuration is read from the
environment; secret files are referenced by path (see `docs/operations`).
If you find a credential that leaked into git history, report it privately and
we will rotate it and rewrite the history.
