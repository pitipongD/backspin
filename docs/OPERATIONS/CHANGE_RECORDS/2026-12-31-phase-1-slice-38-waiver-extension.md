# Change record: Extend the Phase 1 entry-gate waiver to slice 38 (expiry of stored replay answers)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; ADR-007 (scheduled jobs); slice 33 (idempotent replay); design `docs/superpowers/specs/2026-12-31-phase1-slice38-replay-cache-expiry-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice38-replay-cache-expiry.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_38_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 38"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": migration 0027 stacked on the slice 37 branch; a 24-hour provisional window, hourly runs and batches of 1,000; notifications left out until DR-21) and told me to execute the plan ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration 0027** (forward-only): an index on `idempotent_responses (created_at)`; policies `idempotent_responses_worker_select` and `idempotent_responses_worker_delete` for the worker role; `GRANT SELECT (id, created_at), DELETE` to the worker (it cannot read a body or a request hash, insert or update); the seeded `scheduled_jobs` row `idempotency.expire` (every 3,600 s).
- **Job** `idempotency.expire` (package `internal/platform/replay`, registered in `cmd/worker`): deletes stored answers older than 24 hours by the database clock, 1,000 rows per transaction, at most 20 transactions per run; the next run continues.
- After the window a retry with the same key is a new request and executes again (as before slice 33). Inside the window nothing changes. No route, contract or response changes.

## Why
The table held a response body per keyed write for ever (migration 0025: "no expiry and no cleanup yet"); a body can hold a player's booking or payment data, and a retry only matters for a short time.

## Impact and risk
The worker role gains delete power over one table (the first worker delete on a table of user data) and a read of two columns. The 24-hour window is provisional and is an engineering rule for a cache, **not** a retention policy. A client that retries after 24 hours runs the write again.

## Follow-up
- Enter approver name and end date.
- **Open decision, not made here:** the retention of notifications (user-facing history) and of other data classes belongs to the approved schedule (BR-017, DR-21). No notification delete grant or job exists.
- The pull request is stacked on slice 37 (pull request 42, on 40, 39, 38, 37, 36, 34).
