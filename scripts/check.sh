#!/usr/bin/env bash
# Local checks for the Phase 1 scaffold (draft). Exits non-zero at the first failure.
# Runs: Go format check, vet, build and tests (race detector); frontend typecheck, build and audit;
# database migrations and RLS tests (needs `scripts/db.sh up` first).
# Also runs the gitleaks secret scan of the working tree (tools/gitleaks; see scripts/secret-scan.sh).
# Not yet covered: frontend lint and unit tests, Go vulnerability scan and SAST (tooling pending ADR-015 / DR-52).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Go: use the standard install location if go is not on PATH, and never download another toolchain silently.
if ! command -v go >/dev/null 2>&1 && [ -x /usr/local/go/bin/go ]; then export PATH="$PATH:/usr/local/go/bin"; fi
export GOTOOLCHAIN=local

# Database integration tests for the Go code need the local database from scripts/db.sh (never a remote one).
set -a
# shellcheck disable=SC1091
. "$ROOT/.env"
set +a
export TEST_DATABASE_URL="$DATABASE_URL"
export TEST_DATABASE_WORKER_URL="postgres://backspin_worker:${DB_WORKER_PASSWORD}@127.0.0.1:5432/${POSTGRES_DB}?sslmode=disable"
export TEST_DATABASE_OWNER_URL="postgres://${POSTGRES_OWNER_USER}:${POSTGRES_OWNER_PASSWORD}@127.0.0.1:5432/${POSTGRES_DB}?sslmode=disable"

echo "== secret scan (working tree)"
"$ROOT/scripts/secret-scan.sh" tree

echo "== traceability (AC IDs and test tags)"
"$ROOT/scripts/check-traceability"

echo "== database: migrate and roles (needed by the Go integration tests)"
"$ROOT/scripts/db.sh" migrate
"$ROOT/scripts/db.sh" roles

echo "== backend: gofmt, vet, build, tests"
(
  cd "$ROOT/backend"
  unformatted="$(gofmt -l .)"
  if [ -n "$unformatted" ]; then echo "gofmt needed for:" >&2; echo "$unformatted" >&2; exit 1; fi
  go vet ./...
  go build ./...
  # -p 1: the integration tests of several packages share one local database and clean up the same synthetic
  # organizations, so packages must not run at the same time.
  go test -count=1 -race -p 1 ./...
)

echo "== frontend: typecheck and build"
(cd "$ROOT/frontend" && npm run --silent build)

echo "== frontend: audit of production dependencies"
(cd "$ROOT/frontend" && npm audit --omit=dev)

echo "== database: RLS tests (SQL)"
"$ROOT/scripts/db.sh" test

echo "all local checks passed"
