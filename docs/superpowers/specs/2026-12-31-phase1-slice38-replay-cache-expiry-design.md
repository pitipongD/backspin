# Phase 1 slice 38 (Troops): expiry of stored replay answers (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice38-retention`, cut from `phase1-slice37-notification-unread` (pull request 42; chain 34, 36 to 40, 42, none merged). Requirements: ADR-007 (scheduled jobs), slice 33 (idempotent replay). Needs a **new migration (0027)**, which the project rules say to ask about first: see question 1.

## Intent and why
Since slice 33 every keyed write stores its first answer in `idempotent_responses` and never removes it. The table holds a response body per write for ever. That is a cost that only grows, and each body can contain a player's booking or payment data, so it is data that sits longer than any retry could need. Slice 37 added an uncapped count over the notifications table, which raised the same question for old notifications; I looked at that too and propose to leave it out (see Findings).

## Findings from the code and docs
- The replay lookup is by `(actor_id, key_hash)` (unique). A retry only matters while a client might still be retrying the same request: minutes to hours, not months.
- `idempotent_responses` is reachable only by the application role (`SELECT`, `INSERT`, rows of the caller); the worker and customer roles have no grant. Migration 0025 states "no expiry and no cleanup yet".
- The worker already runs scheduled jobs: `scheduled_jobs` rows (migration 0016, a row per job with an interval) claimed with `FOR UPDATE SKIP LOCKED`; the registry in `cmd/worker/main.go` holds one job today (`booking.expire_due`, every 30 s). A new job needs its registered body and a seeded row (a migration, as 0016 did for the first).
- Precedent for a worker delete: `court_occupancy` gives the worker `SELECT, DELETE` with a delete policy.
- **Notifications are different.** BR-017 and DR-21 say retention periods are configurable by data class and set by an approved legal policy; DATA_CLASSIFICATION marks retention "DR-21 when it needs the approved schedule". DR-21 is open. A player's notification history is user-facing data (the list, the badge), so its period is not mine to choose; the replay cache is a technical cache whose lifetime is an engineering rule.

## Goals
- Rows of `idempotent_responses` older than a fixed window are deleted by a scheduled worker job, in bounded batches, so one run never holds a long lock.
- The window is **24 hours** (provisional, a constant with a test; a place to change it, not a decided policy). A retry within the window behaves as today; after it the key is simply new (a retry after 24 h executes again, as it would have before slice 33).
- Migration 0027 (forward-only): an index on `created_at`; a worker grant limited to what the job needs (`SELECT (created_at)`? see Design; `DELETE`) with policies for the worker role only; the seeded `scheduled_jobs` row (`idempotency.expire`, hourly); the completeness lists of the two RLS SQL tests updated for the new policies.
- Tests: expired rows go, fresh rows stay; the boundary (a row just inside the window stays); batching removes all rows over several rounds; a second run does nothing; a retry after expiry executes again while a retry inside the window still replays; the job runs through the real runner; the worker role cannot touch `notifications`, `payments` or anything else through the new grant; the application and customer roles still cannot delete.

## Non-goals and anti-goals
- **Notifications are not touched** (no delete grant, no job). Anti-goal: deciding a retention period for user-facing data without DR-21. The handoff says so and lists it as an open decision.
- No change to the replay wrapper's read path, its mismatch rule, or any response.
- No new role, no new dependency, no external service, no configuration surface (the window is a constant).
- Anti-goal: the job must never delete a row younger than the window, and never touch another table; a clock error must fail safe (use the database clock, `now()`, not the application's).

## Approaches
- **A. Scheduled worker job deleting in batches (recommended).** Fits ADR-007, needs one grant and one seeded row. Trade-off: a migration, and the worker gains delete power over one table.
- **B. Lazy expiry in the wrapper** (ignore an expired row on read; replace it on write). No worker grant. Trade-off: rows are never freed unless a key is reused, so the table still grows; it only hides the staleness.
- **C. Partition the table by day and drop old partitions.** Cheapest delete at very large scale. Trade-off: partition management for one pilot venue is far more machinery than the problem needs, and the unique `(actor_id, key_hash)` would have to include the partition key.

I recommend A.

## Design (approach A)
- Package placement: the job body lives beside the wrapper's data, in a small package or file in `httpapi` or `platform` that the worker can import without importing HTTP code; the builder chooses (a ruling to ledger). Name `idempotency.expire`.
- Delete in batches inside one transaction per batch: `DELETE FROM idempotent_responses WHERE id IN (SELECT id FROM idempotent_responses WHERE created_at < now() - $window ORDER BY created_at LIMIT $batch)`, repeated until a batch removes fewer rows than the limit (a cap on rounds per run keeps a run short; the next run continues). The worker needs `SELECT` on the columns the subquery reads (`id`, `created_at`) and `DELETE`; the policies for the worker role are `FOR SELECT ... USING (true)` and `FOR DELETE ... USING (true)` on this table only, and the actor-mode restrictive policy keeps denying the application role in actor mode as before.
- Window and batch size are constants (24 h, 1,000 rows), with the job interval seeded at 3,600 seconds.
- Records: contract unchanged (no route change); change record (Extension 38) naming the migration, the grant and the open DR-21 decision; backlog and gate rows; changelog; handoff.

## Constraints
- Stdlib only. Tests first and watched red; negative controls restored and diff-checked; migration applied to the local database; `scripts/check.sh` exit 0 before wrap-up. Stop and ask if the work turns out to need more than the one migration, any other table, or a new role.

## Left to the builder
Exact SQL and policy names, the package for the job body, the batch loop's round cap, and the test fixtures for rows with chosen ages.

## Questions for approval
1. May this slice add migration 0027 (an index, a worker-only select and delete grant with policies on `idempotent_responses`, and the seeded `idempotency.expire` job row), stacked on the slice 37 branch, and stop to ask if anything more is needed?
2. Is a 24-hour window (provisional, a constant), hourly runs and batches of 1,000 right for the replay cache?
3. Do you agree that notifications stay out of this slice, with their retention left to DR-21 and noted as an open decision in the handoff?
