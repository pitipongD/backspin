# Backend workspace

Go + Fiber modular monolith. Suggested commands and module versions must be pinned during Phase 1 setup.

- `cmd/api`: HTTP API entry point.
- `cmd/worker`: background worker entry point.
- `internal/<domain>`: domain/application/infrastructure packages.
- `migrations`: ordered SQL migrations.
- `tests`: integration and architecture tests.

Keep Fiber handlers thin. Domain services must be testable without HTTP. PostgreSQL is authoritative for bookings, payments and results.


## Migrations and database tests (draft, Phase 1 item 2)
- `migrations/NNNN_name.sql`: ordered, forward-only SQL. Applied by `scripts/db.sh migrate` as the owner role; each file runs in one transaction with a checksum recorded in `schema_migrations`. A migration that changed after being applied is refused; add a new migration instead.
- `tests/sql/`: SQL assertions run by `scripts/db.sh test`, which exits non-zero on failure (currently tenant isolation for `organizations`).
- Local database: `scripts/db.sh up`, `migrate`, `roles`, `test`, `down` (needs Docker and a `.env` copied from `.env.example`; synthetic data only).
- The Go module, Fiber API and worker are not scaffolded yet because Go is not installed on the development machine; see ADR-015.


## API skeleton (draft, Phase 1 item 1)
Go 1.27.4 and Fiber v3.7.0 (pinned in `go.mod`). `cmd/api` starts the server (`API_ADDR`, `APP_ENV`); `internal/platform/httpapi` holds the Fiber app, the correlation-ID middleware (`X-Request-ID`), the error envelope from `docs/API/API_CONTRACT_STANDARDS.md` and `/healthz` and `/readyz`; `internal/platform/config` reads the environment. `/readyz` takes pluggable checks; none are registered yet because the PostgreSQL driver is not chosen. Run `scripts/check.sh` for format, vet, build and tests (race detector enabled).


## Database access (draft)
`internal/platform/database` wraps pgx v5 (`pgxpool`). All tenant data access goes through `WithTenantTx`, which sets `app.user_id` and `app.org_ids` per transaction so PostgreSQL RLS applies (ADR-013). Integration tests in that package run only when `TEST_DATABASE_URL` (runtime role) and `TEST_DATABASE_OWNER_URL` (owner, for seeding) point at localhost; `scripts/check.sh` sets them from `.env`. `DATABASE_URL` is required outside `APP_ENV=test` and is never logged.


## Outbox and worker (draft, Phase 1 item 10 framework)
`migrations/0003_outbox_inbox.sql` and `internal/platform/outbox`: `Enqueue` writes an event in the caller's transaction; the worker (`cmd/worker`, connects with `WORKER_DATABASE_URL` as role `tennisone_worker`) polls, claims events (`SKIP LOCKED`, one in-flight event per aggregate, in sequence order), applies each in one transaction with an `inbox_events` row (idempotent consumers), retries with exponential backoff and jitter, and marks events `dead` after the attempt limit. No handlers are registered yet. Tunables are provisional defaults in `DefaultWorkerConfig`. See the implementation notes in ADR-007 for limits (producers must hold the aggregate's row lock when enqueueing; a dead event does not block later ones).
