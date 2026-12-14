# Phase 1 slice 9 (Troops): handoff note for review

**Status:** Draft, written 2026-12-21 on branch `phase1-slice9-expiry-sweeper`. Built under `CHANGE_RECORDS/2026-12-21-phase-1-slice-9-waiver-extension.md`; nothing here is a decision. Design: `docs/superpowers/specs/2026-12-21-phase1-slice9-expiry-sweeper-design.md`. Plan: `docs/superpowers/plans/2026-12-21-phase1-slice9-expiry-sweeper.md`. Nothing is committed yet.

**What this is not:** a notification system or a general scheduler. Customers are not told that a booking expired, and there is one job.

## What was built
| Area | Files |
|---|---|
| `scheduled_jobs` (global, worker-only `SELECT, UPDATE`), seed job `booking.expire_due` (30 s), `app.orgs_with_due_holds` (definer, UUIDs only, worker-only), worker insert policy and grant on `booking_events` | `backend/migrations/0016_scheduled_jobs.sql` |
| Runner: claim with `SKIP LOCKED`, lease, `lock_token` fencing, panic containment, class-only errors | `backend/internal/platform/jobs/jobs.go` |
| `booking.Sweep` (per-organization tenant transaction, failures isolated, counts-only error), `SweepJob`, `SweepJobName` | `backend/internal/booking/sweep.go` |
| Worker runs the outbox loop and the job runner together | `backend/cmd/worker/main.go` |
| Test support `testdb.OpenWorker` | `backend/internal/platform/testdb/testdb.go` |
| Tests | `tests/sql/scheduled_jobs_test.sql`, `jobs/jobs_integration_test.go` (11), `booking/sweep_integration_test.go` (6), `booking/sweep_job_integration_test.go` (1) |

## Verified by actual runs (2026-12-21)
- `bash scripts/check.sh` exit 0; `go test -race -p 1 -v ./...`: **248 passed, 0 failed, 0 skipped** (baseline 230; 18 new); 13 SQL test files (baseline 12). `scripts/db.sh migrate` run twice (second skipped).
- Each new test was seen failing first (SQL: relation missing; Go: undefined package, `Sweep`, `SweepJob`).
- Real worker process (`go run ./cmd/worker`, local database, seeded expired hold of a synthetic organization): the log had one `expiry sweep` line (organizations 1, expired 1, failed 0, no booking or customer data); the booking became `expired`, its occupancy row was gone, `booking_events` held `hold expired` with no actor, `next_run_at` moved 30 s ahead. Seed data removed and the worker stopped by its process id afterwards.
- Six negative controls, each failed the intended test and was restored: `SKIP LOCKED` removed (`OnlyOneRunnerRunsADueJob`; the lease condition removed instead fails `OnlyOneRunner` and `LockedJobIsSkipped`), `lock_token` condition removed from the finish (`StaleRunnerCannotOverwriteSchedule`), function widened to two columns (SQL type assertion), worker insert policy and grant dropped (`ExpiresDueBookingsOfTwoOrganizations` and the SQL test), `Sweep` stops at the first failed organization (`OneOrganizationFailureDoesNotBlockOthers`), error text stored as the class (`JobErrorStoresClassOnly`). A first attempt at the function control failed for another reason (my replacement lacked `REVOKE ... FROM PUBLIC`, which the SQL test caught) and was redone.

## Not built, not verified
- Notification or outbox event for an expired booking; other jobs (retention, reconciliation, outbox pruning); a per-organization batch limit; job metrics, queue lag and alerts; retry before the next interval; an admin view; the late-payment re-claim (DR-55 part B).
- Not run: several worker processes at once against one database (the race is covered inside one process with eight runners), a long soak, a very large number of due holds in one organization.
- No fresh-context review of the slice yet.

## Rulings made while building
1. Definer function for tenant discovery (approved in the design); opening `organizations` to the worker was rejected. The function only works if its owner bypasses RLS (superuser locally): **the production owner role is open (ADR-015)**; a bound owner makes the sweep silently do nothing. A test with a bound owner does not exist.
2. No audit event for the sweep: a system action with no actor, recorded in `booking_events`. REQ-021 may want one.
3. Provisional values: interval 30 s (row), lease 60 s, poll 5 s, finish uses a 10 s timeout that survives shutdown.
4. A plan test (blackout row with a past expiry) was changed: `occupancy.ExpireDue` deletes any row with a past `hold_expires_at`, and only booking holds ever carry one, so the state is unreachable; the test uses a blackout row with no expiry.
5. Two goroutines with `sync.WaitGroup` instead of `errgroup`: `golang.org/x/sync` is only an indirect dependency and using it directly would change `go.mod`.
6. A failed job run waits for the normal interval; the sweep is idempotent so this is safe.

## Decisions that can force rework
DR-04 (who the system actor is), REQ-021 audit scope, DR-54 (outbox ordering, shared worker), DR-55 (cross-tenant reads), ADR-015 (owner role, pooler mode: a transaction-mode pooler is fine here because claim and finish are single statements).
