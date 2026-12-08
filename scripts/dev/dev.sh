#!/usr/bin/env bash
# Seed the demo database and run the IAM API in the foreground.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

export DATABASE_URL="${DATABASE_URL:-postgres://localhost:5432/iam_dev?sslmode=disable}"
export AUTH_MODE="${AUTH_MODE:-dev}"
# dev only: let X-IAM-Dev-User act as a seeded username
export IAM_LINK_BY_USERNAME="${IAM_LINK_BY_USERNAME:-true}"
export ADDR="${ADDR:-127.0.0.1:8080}"

go run ./cmd/iam-seed
exec go run ./cmd/iam-server
