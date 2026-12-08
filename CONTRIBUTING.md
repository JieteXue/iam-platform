# Contributing

## Before you start

- Read `docs/architecture/overview.md` for the layering rules.
- Run `bash scripts/check.sh` (or `make check`) before opening a pull request;
  it is the gate used by the maintainers (gofmt, build, vet, architecture
  rules, Go tests, portal type-check and build).
- `make audit` runs `govulncheck` and `npm audit`; it needs network access, so
  it is kept out of `make check`.
- Keep HTTP routes, request/response shapes and error codes backwards
  compatible unless the change is discussed in an issue first.

## Developer Certificate of Origin (DCO)

Every commit must be signed off:

```bash
git commit -s -m "feat(groups): ..."
```

The sign-off certifies you wrote the change or have the right to submit it
under the project's license (Apache-2.0). Contributions without a sign-off are
not merged.

## Pull requests

1. One logical change per pull request; include the reasoning in the description.
2. Add or update tests. Database changes need a new migration in
   `database/migrations` and must be reversible-by-expansion.
3. Do not include credentials, production hostnames or personal data in code,
   tests, fixtures or screenshots.

## Commit messages

`type(scope): summary` — `feat`, `fix`, `refactor`, `docs`, `chore`, `test`.
Describe behaviour, not files.
