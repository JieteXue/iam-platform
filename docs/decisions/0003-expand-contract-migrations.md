# ADR 0003: Expand–contract migrations

Status: accepted · 2026-12-06

## Context

IAM runs one instance of the API against a single PostgreSQL database, but the
binary is deployed ahead of the schema change and rolled back independently.
A migration that renames or drops a column in place makes the running binary
fail for the duration of the deploy, and makes a rollback impossible.

## Decision

Every schema change is split into steps that are individually safe for the
previous and the next binary:

1. **Expand** — add tables, columns, indexes and constraints with `IF NOT
   EXISTS`; never rewrite existing data in the same migration. New columns are
   nullable or have a default.
2. **Backfill** — a separate, idempotent statement (or a maintenance command)
   fills the new shape. Large tables are filled in batches.
3. **Switch** — the application starts reading and writing the new shape; old
   data remains readable because nothing was dropped.
4. **Contract** — only after every deployment target has run the switch for at
   least one release may a later migration drop the old column, and only with a
   rollback note in the release description.

## Rules

- Migrations are append-only: an applied file is never edited (the runner keys
  on the file name in `schema_migrations`).
- No `NOT NULL` without a default on an existing table.
- Index creation uses plain `CREATE INDEX` inside the transaction; concurrent
  index builds are a runbook step, not a migration.
- Data fixes that are large or need business logic live in
  `iam-maintenance`, not in SQL migrations.
- Each phase ships with a test: expand → migrate on the test database, backfill
  → idempotency check, contract → query that would fail if the column were
  still read.

## Consequences

- Deploys are rollback-safe: the previous binary keeps working after the
  expand step, and no migration blocks the API.
- Cleanup is deferred; on-disk schema can lag the code by one release. The
  trade-off is accepted in exchange for zero-downtime deploys.
