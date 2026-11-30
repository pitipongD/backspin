# Change record: PostgreSQL transactional outbox and worker

- **Date:** 2026-11-30
- **Decision or change ID:** DR-06, ADR-007 (`docs/ADR/ADR-0007-JOB-QUEUE-OUTBOX.md`)
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: asynchronous work uses a transactional outbox in PostgreSQL with a worker polling via `SELECT ... FOR UPDATE SKIP LOCKED`, at-least-once delivery with idempotent consumers (`inbox_events`), per-aggregate ordering, exponential backoff with a dead status, and a `scheduled_jobs` table. Redis is used for cache and rate limits only. The default is a small in-repo implementation; adopting a queue library needs the dependency approval in `CLAUDE.md`.

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
Notifications (REQ-017), webhook processing (REQ-007), hold-expiry sweep, retention and reconciliation jobs. Documents updated: ADR-007, `DECISION_REGISTER.md`, `DATABASE_DESIGN.md` §8, `SYSTEM_ARCHITECTURE.md`.

## Risks and rollback
Per-aggregate ordering needs more than `SKIP LOCKED`, and `LISTEN/NOTIFY` does not work through a transaction-mode pooler (DR-54). Queue latency is bounded by polling interval and database load.

## Follow-up
Resolve DR-54 before Phase 1 item 10.
