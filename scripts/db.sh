#!/usr/bin/env bash
# Local development database helper (Docker, synthetic data only). Draft for Phase 1 item 2.
# Usage: scripts/db.sh up | down | migrate | roles | test | seed | psql [psql args]
# Requires: Docker with the compose plugin, and a .env file at the repository root (copy .env.example).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="$ROOT/infrastructure/docker/docker-compose.yml"
MIGRATIONS_DIR="$ROOT/backend/migrations"
TESTS_DIR="$ROOT/backend/tests/sql"
CONTAINER="backspin-postgres"

# Docker Desktop on macOS keeps its CLI and credential helper here; add it if docker is not on PATH.
if ! command -v docker >/dev/null 2>&1 && [ -d /Applications/Docker.app/Contents/Resources/bin ]; then
  export PATH="/Applications/Docker.app/Contents/Resources/bin:$PATH"
fi

if [ ! -f "$ROOT/.env" ]; then
  echo "missing $ROOT/.env: copy .env.example to .env and set the values" >&2
  exit 2
fi
set -a
# shellcheck disable=SC1091
. "$ROOT/.env"
set +a

compose() { docker compose --env-file "$ROOT/.env" -f "$COMPOSE_FILE" "$@"; }
psql_owner() {
  docker exec -i "$CONTAINER" psql -X -q -v ON_ERROR_STOP=1 \
    -U "$POSTGRES_OWNER_USER" -d "$POSTGRES_DB" "$@"
}

wait_ready() {
  for _ in $(seq 1 60); do
    if docker exec "$CONTAINER" pg_isready -q -U "$POSTGRES_OWNER_USER" -d "$POSTGRES_DB"; then return 0; fi
    sleep 1
  done
  echo "postgres did not become ready" >&2
  return 1
}

cmd_migrate() {
  psql_owner -c "CREATE TABLE IF NOT EXISTS schema_migrations (
    version text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())"
  local file version sum applied
  for file in "$MIGRATIONS_DIR"/*.sql; do
    version="$(basename "$file" .sql)"
    sum="$(shasum -a 256 "$file" | cut -d' ' -f1)"
    applied="$(psql_owner -At -c "SELECT checksum FROM schema_migrations WHERE version = '$version'")"
    if [ -n "$applied" ]; then
      if [ "$applied" != "$sum" ]; then
        echo "migration $version was changed after it was applied (forward-only: add a new migration)" >&2
        return 1
      fi
      echo "skip   $version"
      continue
    fi
    { echo "BEGIN;"; cat "$file"; echo; echo "INSERT INTO schema_migrations (version, checksum) VALUES ('$version', '$sum');"; echo "COMMIT;"; } | psql_owner
    echo "apply  $version"
  done
}

cmd_roles() {
  # Passwords come from .env and are sent over stdin so they never appear in process arguments.
  printf "ALTER ROLE backspin_app LOGIN PASSWORD '%s';\nALTER ROLE backspin_worker LOGIN PASSWORD '%s';\n" \
    "$DB_APP_PASSWORD" "$DB_WORKER_PASSWORD" | psql_owner
  echo "roles  login enabled for backspin_app and backspin_worker"
}

cmd_seed() {
  # Synthetic development data only (backend/seeds); idempotent. Never run against a shared database.
  local file
  for file in "$ROOT"/backend/seeds/*.sql; do
    echo "seed   $(basename "$file")"
    psql_owner < "$file"
  done
}

cmd_test() {
  local file
  for file in "$TESTS_DIR"/*.sql; do
    echo "test   $(basename "$file")"
    psql_owner < "$file"
  done
}

case "${1:-}" in
  up)      compose up -d --wait; wait_ready ;;
  down)    compose down ;;
  migrate) cmd_migrate ;;
  roles)   cmd_roles ;;
  test)    cmd_test ;;
  seed)    cmd_seed ;;
  psql)    shift; psql_owner "$@" ;;
  *)       echo "usage: $0 up|down|migrate|roles|test|seed|psql" >&2; exit 2 ;;
esac
