# ADR-007: Job queue and transactional outbox

- **Status:** Accepted (2026-11-30), as drafted, by the product owner via chat instruction; a named individual should be entered below for the record
- **Register entry:** `docs/ADR/ADR-0002-OPEN-DECISIONS.md`, decision DR-06
- **Owners (role):** Architecture
- **Related:** BR-015; REQ-017, REQ-007, REQ-005, REQ-021, REQ-024; ADR-014, ADR-015

## Context
Notifications (REQ-017, P0), payment webhook processing (REQ-007), hold-expiry cleanup, retention jobs (REQ-021), reconciliation and read-model updates need reliable asynchronous work. Domain events must never be lost or published for a transaction that rolled back, and retries must never duplicate a business action. The architecture already mandates a durable job/outbox pattern with retries, dead-letter visibility and idempotency, and states Redis is not the only record of anything important.

## Decision
1. **Transactional outbox in PostgreSQL.** Every domain change that needs async work writes an `outbox_events` row in the same transaction: `(id, aggregate_type, aggregate_id, event_type, payload, correlation_id, dedupe_key, available_at, attempts, status, locked_until, last_error_class, created_at)`. Payloads carry identifiers and non-sensitive fields, never secrets or unnecessary personal data.
2. **Worker polling** claims rows with `SELECT ... FOR UPDATE SKIP LOCKED`, processes them, and records the outcome. `LISTEN/NOTIFY` may wake workers early; polling remains the fallback.
3. **At-least-once delivery, idempotent consumers.** Each consumer records processed event IDs in `inbox_events (consumer, event_id UNIQUE)` in the same transaction as its effect. Notification dedupe keys follow T1-AC-104.
4. **Ordering** is guaranteed per aggregate (events for one booking or payment are processed in sequence) and not globally. Workers claim the oldest unprocessed event per aggregate.
5. **Retry:** exponential backoff with jitter and a maximum attempt count; after the limit the row moves to `dead` status, which is visible in admin tooling and alerts (T1-AC-106, T1-AC-141). Retry never re-runs the originating business action.
6. **Scheduled jobs** (hold expiry sweep, retention, reconciliation import) live in a `scheduled_jobs` table with `next_run_at`, claimed with `SKIP LOCKED` so any worker instance can run them without a separate leader.
7. **Redis** is used for caching and rate limiting only, not for durable job state.
8. **Retention:** processed outbox rows are pruned after a configured period; dead rows are retained until resolved.
9. **Implementation:** a small in-repo implementation on the standard database driver is the default. Adopting a third-party Go queue library is an option only after the dependency approval required by `CLAUDE.md` and an ADR-015 review.

## Alternatives considered
- **Redis-based queue:** fast, but durability depends on Redis persistence and creates a dual-write problem with PostgreSQL. Rejected as the system of record.
- **Managed cloud queue:** operational convenience, but needs an outbox anyway to avoid dual writes, adds cost and data-residency questions (ADR-005). Revisit at scale.
- **Direct publishing after commit:** loses events on crash between commit and publish. Rejected.

## Consequences
- Queue latency is bounded by polling interval and database load; acceptable for notifications and webhooks, and reviewed if booking throughput grows.
- Outbox table growth needs pruning and index design; partition only after measured volume.
- Worker and API share the PostgreSQL deployment; saturation alerts must cover queue lag (REQ-024).
- Consumers must be written idempotently and tested against duplicate delivery.

## Required verification
- Crash between commit and processing: event still processed once.
- Duplicate delivery and concurrent workers: single effect (T1-AC-104, T1-AC-023).
- Backoff and dead-letter behaviour; no business action repeated (T1-AC-054).
- Per-aggregate ordering under parallel workers.
- Load test of queue lag during a mass-cancellation burst.

## Open points
- Polling interval and batch size (set from load tests).
- Maximum attempts and dead-letter retention (REQ-017 OD-2).
- Whether to adopt a library instead of the in-repo implementation.
- **Per-aggregate ordering (item 4):** `SELECT ... FOR UPDATE SKIP LOCKED` alone can hand a worker a later event for an aggregate whose earlier event is locked by another worker. The claim query must exclude aggregates with an in-flight or earlier unprocessed event, or serialise per aggregate (for example an advisory lock); this is covered by the ordering test below.
- **`LISTEN/NOTIFY` (item 2)** needs a long-lived session connection and does not work through a transaction-mode connection pooler; decide with ADR-015 (pooler) or rely on polling alone.

## Approval
Approver: product owner (name to be recorded) Date: 2026-11-30 Decision: Accepted as drafted, no changes. Open points listed above remain to be resolved during schema review.

## Implementation notes (draft scaffold, 2026-11-30; this ADR's decision is unchanged)
Written while building Phase 1 item 10 under the entry-gate waiver (`docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`). These are findings, not new decisions; DR-54 stays open.
- **Per-aggregate ordering (item 4):** implemented as "an event is claimable only if no earlier event of the same aggregate is `pending` or `processing`", together with `FOR UPDATE SKIP LOCKED`. A negative control (removing that guard) makes the ordering tests fail. It assumes producers insert an aggregate's events while holding that aggregate's row lock, because the sequence number is assigned at insert, not at commit.
- **Failed and dead events:** a failed event waits for its retry and blocks later events of the same aggregate; a `dead` event does not block them. Whether it should is an open decision.
- **Fencing:** claiming increments `attempts`; the final update requires the same value, so a worker whose lease expired cannot complete an event another worker re-claimed (its transaction, inbox row and effects roll back).
- **Privileges:** the API role may only insert into `outbox_events` (no read, update or delete); `INSERT ... ON CONFLICT (dedupe_key)` fails for that role because naming the conflict target needs SELECT, so `ON CONFLICT DO NOTHING` without a target is used. The worker role reads and updates events and writes `inbox_events`; neither role deletes.
- **Stored error data:** only an error class is stored in `last_error_class`, never the error message.
- **Registry test (slice 39, 2026-12-31):** the jobs the worker registers and the rows of `scheduled_jobs` must be the same set of names; a database test fails by name otherwise. A new job needs both a seeded row and a registered body.
- **Second scheduled job (slice 38, 2026-12-31):** `idempotency.expire` (hourly) deletes stored replay answers older than 24 hours, in batches; the worker holds `SELECT (id, created_at)` and `DELETE` on `idempotent_responses` only (migration 0027).
- **Scheduled jobs (slice 9, 2026-12-21):** `scheduled_jobs` is built (migration 0016): one row per job (`next_run_at`, `interval_seconds`), claimed with `FOR UPDATE SKIP LOCKED` under a lease, fenced by `lock_token` so a stale runner cannot overwrite the schedule; a failed or panicked run stores an error class only and waits for the normal interval. The only job is `booking.expire_due` (30 s, lease 60 s, poll 5 s, all provisional). Jobs must be idempotent. Not done: other jobs, metrics, per-job retry or backoff.
- **Not done:** pruning of processed rows, one consumer per event type only (no fan-out), no `LISTEN/NOTIFY`, no metrics, polling interval, batch size, lease and retry values are provisional defaults.
