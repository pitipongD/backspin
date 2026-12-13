# Phase 1 Slice 9 (Troops): Scheduled Expiry Sweeper — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The worker frees expired holds and marks their bookings `expired` on a schedule, in every organization, without anyone having to book the same slot first.

**Architecture:** A global `scheduled_jobs` table (ADR-007 item 6) claimed with `FOR UPDATE SKIP LOCKED` and fenced by a lock token; a small runner in `internal/platform/jobs`; one job, `booking.expire_due`, in `internal/booking/sweep.go` that asks a narrow `SECURITY DEFINER` function for the organizations with due holds and calls the existing `booking.ExpireDue` once per organization in that organization's tenant transaction.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, PostgreSQL 18, standard library only. **No new dependencies.**

**Spec:** `docs/superpowers/specs/2026-12-21-phase1-slice9-expiry-sweeper-design.md` (approved 2026-12-21, including the definer function). Also `docs/ADR/ADR-0007-JOB-QUEUE-OUTBOX.md` items 5 and 6, `ADR-0013-TENANT-ISOLATION-RLS.md`, `ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md` item 8, T1-AC-016.

## Global Constraints

- Waiver: a ninth extension record (Task 1). Requirements stay unapproved; DR-04 (actor), DR-54 and DR-55 stay open.
- No new dependency, no toolchain change, no HTTP handler, no outbox event, no audit event for the sweep (spec: `booking_events` records it, reason `hold expired`, no actor). `.env` never printed or committed.
- The worker role gains exactly two things: `INSERT` on `booking_events` limited to its tenant context, and `EXECUTE` on `app.orgs_with_due_holds`. It gains no read of any tenant table beyond what it has. The API role gets nothing on `scheduled_jobs`.
- The function returns organization UUIDs only: `RETURNS SETOF uuid`, `SECURITY DEFINER`, `SET search_path = pg_catalog, public`, `REVOKE ALL ... FROM PUBLIC`, `GRANT EXECUTE ... TO backspin_worker` only.
- Provisional values (configurable, never constants in the job): sweep interval 30 s (row value `interval_seconds`), lease 60 s, runner poll 5 s.
- Logs and `last_error_class` carry error classes and counts only: no error text, no booking or customer data.
- Tests proving an AC carry `// @T1-AC-016` where they prove it. Results reported only from real runs of `scripts/check.sh`. Work on branch `phase1-slice9-expiry-sweeper`. Commit only when the user asks.

## Review Focus

- A confirmed booking (hold already cleared, `hold_expires_at` NULL) and a hold of another source type are never swept or changed.
- An organization whose sweep fails does not stop the sweep of the others, and the job run is recorded as failed with a class only.
- Two runners racing for one due job: exactly one runs it. A runner whose lease expired cannot overwrite the schedule written by the runner that took over.
- A job that panics is contained, recorded as a class, and rescheduled; the worker keeps running.
- Sweeping the same state twice, or an empty database, changes nothing and returns no error.

## File Structure

| File | Responsibility |
|---|---|
| `backend/migrations/0016_scheduled_jobs.sql` | table, seed row, definer function, `booking_events` insert for the worker |
| `backend/tests/sql/scheduled_jobs_test.sql` | privileges, function exposure, policy |
| `backend/internal/platform/jobs/jobs.go` | `Registry`, `Config`, `Runner` (claim, run, finish with fencing) |
| `backend/internal/platform/jobs/jobs_integration_test.go` | runner behaviour against the database |
| `backend/internal/platform/testdb/testdb.go` | add `OpenWorker` |
| `backend/internal/booking/sweep.go`, `sweep_integration_test.go` | the job body |
| `backend/cmd/worker/main.go` | start the runner next to the outbox worker |
| docs | change record, handoff, backlog, gate status, CHANGELOG, ADR-007 and ADR-013 notes |

## Task 1: Branch and change record (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-21-phase-1-slice-9-waiver-extension.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer "Extension 10")

- [ ] **Step 1:** `git switch -c phase1-slice9-expiry-sweeper` from `main`. The spec file already written stays untracked until the user asks for a commit.
- [ ] **Step 2:** Write the change record in the format of `2026-12-20-phase-1-slice-8-waiver-extension.md`: scope (scheduled jobs, expiry sweep, definer function, worker insert on `booking_events`), waived gates (REQ approvals, DR-04, DR-54), not built (notifications, outbox event, other jobs, batch limits, metrics, late-payment re-claim), approver and end date blank. Add the pointer. Run `bash scripts/check-traceability`; expected `traceability check passed`.

## Task 2: Migration 0016 and SQL tests

**Files:**
- Create: `backend/migrations/0016_scheduled_jobs.sql`, `backend/tests/sql/scheduled_jobs_test.sql`

**Interfaces:**
- Produces: table `scheduled_jobs(name text PRIMARY KEY, interval_seconds integer NOT NULL CHECK (interval_seconds > 0), next_run_at timestamptz NOT NULL, locked_until timestamptz, lock_token bigint NOT NULL DEFAULT 0, last_started_at timestamptz, last_finished_at timestamptz, last_error_class text)`; seed row `('booking.expire_due', 30, now())`; function `app.orgs_with_due_holds(p_now timestamptz) RETURNS SETOF uuid`; policy `booking_events_worker_insert` on `booking_events` for `backspin_worker` (`WITH CHECK organization_id = ANY (app.current_org_ids())`) and `GRANT INSERT ON booking_events TO backspin_worker`.

- [ ] **Step 1: Write `scheduled_jobs_test.sql`** in the style of `outbox_privileges_test.sql` (`BEGIN`, `SET LOCAL ROLE`, `DO $$` blocks, `ROLLBACK`). Assertions:
  - `backspin_app`: `SELECT`, `UPDATE`, `INSERT`, `DELETE` on `scheduled_jobs` each raise `insufficient_privilege`; `EXECUTE app.orgs_with_due_holds(now())` raises `insufficient_privilege`.
  - `backspin_worker`: can `SELECT` and `UPDATE` `scheduled_jobs`; `INSERT` and `DELETE` raise `insufficient_privilege`; the seed row `booking.expire_due` exists with `interval_seconds = 30`.
  - Function: seed (as owner, before switching role) one court occupancy hold with `hold_expires_at` in the past for org A, one in the future for org B, and one `source_type='booking'` row with NULL `hold_expires_at` for org B; as worker, `SELECT array_agg(f) FROM app.orgs_with_due_holds(now()) f` equals `{org A}` only; the function's result type is `uuid` (`pg_typeof`); `prosecdef` is true and `proconfig` contains the pinned `search_path`.
  - `booking_events`: as worker with `app.org_ids` set to org A, inserting a row for org A succeeds; for org B raises `insufficient_privilege` or a row-level-security violation (`42501`); with no context it fails; the worker still cannot `UPDATE` or `DELETE` `booking_events`.
  Reuse the seeding statements of `rls_bookings_test.sql` for the venue/court/occupancy rows.
- [ ] **Step 2:** Run `bash scripts/db.sh test`. Expected: the new file fails (relation `scheduled_jobs` does not exist).
- [ ] **Step 3: Write `0016_scheduled_jobs.sql`** as the Interfaces block describes. Header comment states: not tenant data, no RLS by design, worker-only grants (`SELECT, UPDATE`); the function is the single sanctioned cross-tenant read of the worker and exposes IDs only (ADR-013 note). Function body: `SELECT DISTINCT organization_id FROM court_occupancy WHERE hold_expires_at IS NOT NULL AND hold_expires_at < p_now`.
- [ ] **Step 4:** Run `bash scripts/db.sh migrate` twice (second run must skip), then `bash scripts/db.sh test`. Expected: all SQL tests pass.

## Task 3: Job runner (`internal/platform/jobs`)

**Files:**
- Create: `backend/internal/platform/jobs/jobs.go`, `jobs_integration_test.go`
- Modify: `backend/internal/platform/testdb/testdb.go`

**Interfaces:**
- Produces in `testdb`: `func OpenWorker(t *testing.T) *database.Pool` (reads `TEST_DATABASE_WORKER_URL`, `t.Skip` if empty, `requireLocal`, closes on cleanup).
- Produces in `jobs`:
  - `type Job func(ctx context.Context) error`
  - `type Registry` with `func NewRegistry() *Registry` and `func (r *Registry) Register(name string, j Job) error` (error on empty name or duplicate).
  - `type Config struct{ PollInterval, Lease time.Duration }`; `func DefaultConfig() Config` returns 5 s and 60 s; invalid (non-positive) values make `NewRunner` return an error.
  - `type TxBeginner interface{ Begin(ctx context.Context) (pgx.Tx, error) }` (same shape as `outbox.TxBeginner`).
  - `func NewRunner(db TxBeginner, reg *Registry, cfg Config, logger *slog.Logger) (*Runner, error)`
  - `func (r *Runner) RunOnce(ctx context.Context) (ran bool, err error)`: claims at most one due job whose name is in the registry and runs it; `ran=false` when nothing is due.
  - `func (r *Runner) Run(ctx context.Context) error`: loops `RunOnce`, waits `PollInterval` when nothing ran, returns `nil` on context cancellation.
- Behaviour fixed by the spec: claim is one statement, `UPDATE scheduled_jobs SET locked_until = now() + lease, lock_token = lock_token + 1, last_started_at = now() WHERE name = (SELECT name FROM scheduled_jobs WHERE name = ANY($registered) AND next_run_at <= now() AND (locked_until IS NULL OR locked_until < now()) ORDER BY next_run_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING name, lock_token, interval_seconds`. Finish: `UPDATE ... SET next_run_at = now() + interval_seconds * interval '1 second', locked_until = NULL, last_finished_at = now(), last_error_class = $3 WHERE name = $1 AND lock_token = $2`; zero rows affected means the lease was lost: log it, do not error. A job error or panic stores only a class (`error` or `panic`) and the run still reschedules at the normal interval. The job runs outside the claim transaction (claim commits first).

- [ ] **Step 1: Write failing tests** in `jobs_integration_test.go` using `testdb.Setup` (owner connection) and `testdb.OpenWorker`; each test inserts its own job row through the owner connection (names `test.job.<n>`) and deletes it in cleanup, so the seed row is never touched. Tests and assertions:
  - `TestRunOnce_RunsDueJobAndReschedules`: row due now, interval 1 hour; after `RunOnce`, `ran == true`, the job ran once, `next_run_at` is about one hour ahead (±1 min), `locked_until IS NULL`, `last_error_class IS NULL`, `lock_token == 1`.
  - `TestRunOnce_NothingDueReturnsFalse`: `next_run_at` one hour ahead; `ran == false`, job not called.
  - `TestRunOnce_IgnoresUnregisteredJob`: a due row whose name is not registered is not claimed (`lock_token` stays 0).
  - `TestRunOnce_OnlyOneRunnerRunsADueJob` (`-race`): 8 goroutines each with their own runner call `RunOnce` at once; the job counter is exactly 1 and exactly one call returned `ran == true`.
  - `TestRunOnce_LockedJobIsSkippedUntilLeaseExpires`: with `locked_until` set 1 minute ahead by the owner, `ran == false`; after setting `locked_until` to the past, `ran == true`.
  - `TestRunOnce_StaleRunnerCannotOverwriteSchedule`: the job body, while running, makes the owner expire its lease and a second runner run it to completion (second finish writes `next_run_at = T2`); when the first run finishes, `next_run_at` is still `T2` and `last_finished_at` is unchanged by the stale finish.
  - `TestRunOnce_JobErrorStoresClassOnly`: the job returns `errors.New("secret detail 12345")`; `last_error_class == "error"`, the column does not contain `secret` or `12345`, and the next run is scheduled at the normal interval.
  - `TestRunOnce_PanicIsContained`: the job panics with a string containing `secret`; `RunOnce` returns without panicking, `last_error_class == "panic"`, the column and the captured log output do not contain `secret`.
  - `TestRun_StopsOnContextCancel`: `Run` with a cancelled context returns `nil` promptly.
  - `TestNewRunner_RejectsInvalidConfig` and `TestRegistry_RejectsDuplicateAndEmptyName` (no database).
- [ ] **Step 2:** Run `cd backend && go test -count=1 -race ./internal/platform/jobs/ -v` with the env of `scripts/check.sh` (`set -a; . ./.env; set +a`, then export the three `TEST_DATABASE_*` variables as `check.sh` does). Expected: build failure (package missing).
- [ ] **Step 3:** Implement `testdb.OpenWorker` and `jobs.go` per Interfaces. Panic recovery in a helper `runJob(ctx, j) (class string)`.
- [ ] **Step 4:** Re-run the command of step 2. Expected: all tests pass, race detector clean.

## Task 4: The sweep job (`booking.Sweep`)

**Files:**
- Create: `backend/internal/booking/sweep.go`, `backend/internal/booking/sweep_integration_test.go`

**Interfaces:**
- Consumes: `database.Pool` (`Begin`, `WithTenantTx`), `database.TenantContext{OrgIDs []string}`, existing `booking.ExpireDue(ctx, tx pgx.Tx, now time.Time) (int, error)`, `testdb.OpenWorker`, `testfixture` helpers used by `TestBooking_ExpireDueMarksBookingsExpired`.
- Produces:
  - `type SweepPool interface { Begin(ctx context.Context) (pgx.Tx, error); WithTenantTx(ctx context.Context, tc database.TenantContext, fn func(tx pgx.Tx) error) error }`
  - `type SweepResult struct{ Organizations, Expired, Failed int }`
  - `func Sweep(ctx context.Context, db SweepPool, now time.Time, logger *slog.Logger) (SweepResult, error)`: reads `SELECT f FROM app.orgs_with_due_holds($1) f` in a plain transaction (no tenant context), then for each organization runs `ExpireDue` in `WithTenantTx` with that single organization; a failed organization increments `Failed` and the loop continues; returns a non-nil error with class text `sweep: n organization(s) failed` (counts only) when `Failed > 0`; logs one `info` line `expiry sweep` with `organizations`, `expired`, `failed`.
  - `const SweepJobName = "booking.expire_due"`.

- [ ] **Step 1: Write failing tests** (worker pool from `testdb.OpenWorker`; fixtures created with the API pool of `testdb.Setup`, as in the existing booking tests). `// @T1-AC-016` on the first:
  - `TestSweep_ExpiresDueBookingsOfTwoOrganizations`: one held booking per OrgA and OrgB, both past `HoldExpiresAt` for `now = t0 + 1h`; after `Sweep` with the worker pool: `SweepResult{Organizations: 2, Expired: 2, Failed: 0}`, both bookings `expired`, no `court_occupancy` row for either, and each has a `booking_events` row with reason `hold expired` and NULL actor.
  - `TestSweep_FreesTheSlotWithoutAnyBooking`: after `Sweep`, a new `Create` for the same court and interval succeeds with `ExpiredSourceIDs` empty (nothing was left for `Create` to expire).
  - `TestSweep_LeavesUndueAndOtherRowsAlone`: a hold not yet expired, a confirmed booking (NULL `hold_expires_at`) and an occupancy row with `source_type = 'blackout'` past its expiry are unchanged (`status`, row counts).
  - `TestSweep_OneOrganizationFailureDoesNotBlockOthers`: use a wrapper `SweepPool` that makes `WithTenantTx` return an error for OrgA only; result `Failed == 1`, `Expired == 1`, the OrgB booking is `expired`, OrgA's is still `held`, and the returned error text contains no organization ID.
  - `TestSweep_IsIdempotentAndHarmlessWhenEmpty`: second `Sweep` returns `SweepResult{}` and nil; on a database with no holds also nil.
  - `TestSweep_WorkerSeesNoTenantRowsWithoutContext`: with the worker pool and no tenant context, `SELECT count(*) FROM bookings` is 0 even though bookings exist (guards the anti-goal that the sweep does not widen reads).
- [ ] **Step 2:** Run `go test -count=1 -race ./internal/booking/ -run Sweep -v` with the check.sh environment. Expected: build failure (`Sweep` undefined).
- [ ] **Step 3:** Implement `sweep.go` per Interfaces. Use the sweep's `now` for both the function argument and `ExpireDue`.
- [ ] **Step 4:** Re-run step 2, then `go test -count=1 -race -p 1 ./internal/booking/ ./internal/occupancy/ ./internal/payment/`. Expected: all pass (existing booking tests unaffected).

## Task 5: Wire the worker and prove it end to end

**Files:**
- Modify: `backend/cmd/worker/main.go`
- Create: `backend/internal/booking/sweep_job_integration_test.go`

**Interfaces:**
- Consumes: `jobs.NewRegistry`, `jobs.NewRunner`, `jobs.DefaultConfig`, `booking.Sweep`, `booking.SweepJobName`.
- Produces: `func SweepJob(db SweepPool, logger *slog.Logger) func(ctx context.Context) error` in `sweep.go`, the closure the registry holds (calls `Sweep` with `time.Now()`, returns its error).

- [ ] **Step 1: Write failing test** `TestSweepJob_RunsThroughTheRunner` (`@T1-AC-016`): seed an expired held booking; use the migrated seed row `booking.expire_due` (owner sets its `next_run_at` to now and `locked_until` NULL; cleanup restores `next_run_at = now()` and `lock_token`); register `SweepJob` in a `jobs.Registry`; `RunOnce` with a worker-pool runner; assert `ran == true`, the booking is `expired`, `scheduled_jobs.next_run_at` is about 30 s ahead, `last_error_class IS NULL`. Put it in package `booking_test` or an `_test` file that imports `jobs` without creating an import cycle (`jobs` must not import `booking`).
- [ ] **Step 2:** Run it; expected failure (`SweepJob` undefined).
- [ ] **Step 3:** Add `SweepJob`. In `cmd/worker/main.go` build the registry with `SweepJobName`, create the runner with `jobs.DefaultConfig()`, and run it in a second goroutine beside `worker.Run(ctx)`; both stop on the shared context and the first non-nil error cancels the other and is returned. Update the stale comment about "no handlers".
- [ ] **Step 4:** Run the test (pass), then a real smoke: `bash scripts/db.sh up`, seed an expired hold through `psql` as owner, start `go run ./cmd/worker` with `WORKER_DATABASE_URL` from `.env` for about 40 s, confirm the booking is `expired` and the log has one `expiry sweep` line with no personal data, stop the worker by its process id. Record the output in the handoff.

## Task 6: Negative controls, full check, documentation

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_9_HANDOFF.md`
- Modify: `docs/OPERATIONS/PHASE_1_BACKLOG.md` (progress row), `PHASE_1_GATE_STATUS.md` (slice 9 row), `CHANGELOG.md` (Unreleased/Added), `docs/ADR/ADR-0007-JOB-QUEUE-OUTBOX.md` (implementation note: `scheduled_jobs` built, fencing, lease and poll values provisional), `docs/ADR/ADR-0013-TENANT-ISOLATION-RLS.md` (note: first definer function, the worker's only cross-tenant read, IDs only)

- [ ] **Step 1: Negative controls**, each applied, the named test seen failing, then restored from a backup copy and re-run green:
  1. remove `FOR UPDATE SKIP LOCKED` in the claim → `TestRunOnce_OnlyOneRunnerRunsADueJob`;
  2. remove `AND lock_token = $2` from the finish → `TestRunOnce_StaleRunnerCannotOverwriteSchedule`;
  3. change the function to `RETURNS TABLE(organization_id uuid, court_id uuid)` → `scheduled_jobs_test.sql` type assertion;
  4. drop the `booking_events_worker_insert` policy and grant → `TestSweep_ExpiresDueBookingsOfTwoOrganizations`;
  5. make `Sweep` return on the first failed organization → `TestSweep_OneOrganizationFailureDoesNotBlockOthers`;
  6. store `err.Error()` in `last_error_class` → `TestRunOnce_JobErrorStoresClassOnly`.
- [ ] **Step 2:** Run `bash scripts/check.sh`. Expected: exit 0. Record the Go test count (baseline 230) and the number of SQL test files (baseline 12, now 13).
- [ ] **Step 3:** Write the handoff in the format of `PHASE_1_SLICE_8_HANDOFF.md`: what was built, verified runs and the six controls, not built (notifications, outbox event, other jobs, per-organization batch limit, metrics and queue lag, retry before the next interval), rulings (definer function, no audit event, provisional 30/60/5 s), decisions that can force rework (DR-04 system actor, DR-54, DR-55, REQ-021 scope of the audit). Update the other files listed above; keep each note to a few lines.
- [ ] **Step 4:** Run `bash scripts/check-traceability`. Expected: `traceability check passed`. Stop and report; do not commit unless the user asks.

## Self-review

- **Spec coverage:** table and seed (Task 2), definer function and its exposure (Task 2), booking_events grant (Task 2, proved in Task 4), runner with lease and fencing (Task 3), per-organization transactions and failure isolation (Task 4), wiring (Task 5), no audit/outbox (Global Constraints, Task 6 note), tests and negative controls from the spec (Tasks 2–6), handoff open points (Task 6).
- **Types:** `SweepPool` matches `*database.Pool` (`Begin`, `WithTenantTx`); `jobs.TxBeginner` matches `outbox.TxBeginner`; `SweepJobName` equals the seeded row name `booking.expire_due`.
- **Proportion:** six tasks for one table, one runner and one job body, in line with earlier slices.
