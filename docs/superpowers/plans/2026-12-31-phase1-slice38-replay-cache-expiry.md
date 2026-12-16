# Phase 1 slice 38 (Troops): expiry of stored replay answers — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A scheduled worker job deletes `idempotent_responses` rows older than 24 hours, in bounded batches.

**Architecture:** One forward-only migration (0027) gives the worker role `SELECT` and `DELETE` on that one table through worker-only policies, adds an index on `created_at` and seeds the `idempotency.expire` row of `scheduled_jobs`. A small package holds the delete loop and the job body; the worker registers it next to the expiry sweep. No route, contract or response changes.

**Tech Stack:** Go 1.27.4, pgx v5, PostgreSQL 18, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice38-replay-cache-expiry-design.md` (approved: migration 0027, stacked on the slice 37 branch; 24 hours provisional, hourly, batches of 1,000; notifications stay out, retention left to DR-21).

## Global Constraints
- One migration only; no other table, no new role, dependency or configuration surface. Stop and ask if more is needed.
- The job deletes from `idempotent_responses` only and never a row younger than the window; the database clock (`now()`) decides age.
- Window 24 hours, batch 1,000, interval 3,600 s, round cap per run 20 (constants; the next run continues).
- Tests first and watched red; negative controls restored and diff-checked; migration applied to the local database (a changed applied migration is refused, so get it right before applying); `bash scripts/check.sh` exit 0; nothing committed or pushed until the user says so.

## Review Focus
- A row just inside the window stays; a row just outside goes: Task 1.
- More rows than one batch are all removed across rounds, and a run with nothing to delete does nothing and succeeds: Task 1.
- After expiry the same key executes again; inside the window it still replays: Task 2.
- The worker's new grant reaches no other table, and the application and customer roles still cannot delete: Task 2 (SQL).
- A failing delete fails the run (class only in the scheduler), and a cancelled context stops the loop: Task 1.

---

### Task 1: migration 0027 and the expiry job

**Files:**
- Create: `backend/migrations/0027_idempotent_responses_expiry.sql`
- Create: `backend/internal/platform/replay/expire.go`
- Test: `backend/internal/platform/replay/expire_integration_test.go`
- Modify: `backend/cmd/worker/main.go` (register the job)
- Modify: `backend/tests/sql/rls_idempotent_responses_test.sql` (the worker section: it asserted no worker access; now select and delete, nothing else)

**Interfaces:**
- Produces: `replay.ExpireJobName = "idempotency.expire"`; constants `replay.Window = 24 * time.Hour`, `replay.Batch = 1000`, `replay.MaxRounds = 20`; `func Expire(ctx context.Context, db TxBeginner, window time.Duration, batch, maxRounds int) (deleted int, err error)`; `func ExpireJob(db TxBeginner, logger *slog.Logger) func(ctx context.Context) error` (calls `Expire` with the constants and logs the count when above zero). `TxBeginner` is `interface{ Begin(ctx context.Context) (pgx.Tx, error) }` (as in `internal/platform/jobs`).
- Consumes: `testdb.Setup`, `testdb.OpenWorker` (`*database.Pool`), `env.Owner` for fixtures with chosen ages, users from `testfixture`.

- [ ] **Step 1: Write failing tests** (package `replay`, helper inserting rows as owner with `created_at = now() - make_interval(secs => $age)` for a test user created with a cleanup that removes its rows): `TestExpire_DeletesOnlyRowsOlderThanTheWindow` (ages 25 h, 24 h + 1 min, 23 h 59 min, 1 min: the first two go, the last two stay; return value 2), `TestExpire_BatchesAcrossRounds` (2,500 rows older than the window with batch 1,000 and cap 20: all gone, deleted = 2,500; with cap 2 only 2,000 go and a second call removes the rest), `TestExpire_NothingToDoSucceeds` (zero deleted, nil error, a second call also zero), `TestExpire_StopsOnACancelledContext` (a cancelled context returns an error and deletes nothing more), `TestExpireJob_RunsThroughTheRunner` (make the seeded row due as `TestSweepJob_RunsThroughTheRunner` does, register `ExpireJobName` with `ExpireJob`, `RunOnce` returns ran=true and the old row is gone while a fresh one stays; restore `next_run_at` in cleanup), `TestExpire_FreshKeyAfterExpiryIsNotAReplay` is Task 2.
- [ ] **Step 2: Run** `cd backend && go test -p 1 -count=1 ./internal/platform/replay`. Expected: FAIL (package or migration missing).
- [ ] **Step 3: Migration.** Index `idempotent_responses_created_idx (created_at)`; `GRANT SELECT (id, created_at), DELETE ON idempotent_responses TO backspin_worker`; policies `idempotent_responses_worker_select FOR SELECT TO backspin_worker USING (true)` and `idempotent_responses_worker_delete FOR DELETE TO backspin_worker USING (true)`; `INSERT INTO scheduled_jobs (name, interval_seconds, next_run_at) VALUES ('idempotency.expire', 3600, now())`. Header comment: why, forward-only, what the worker may not do (no insert, update, or read of body). Apply with `bash scripts/db.sh migrate`.
- [ ] **Step 4: Implement `Expire`**: loop up to `maxRounds`; each round one transaction running `DELETE FROM idempotent_responses WHERE id IN (SELECT id FROM idempotent_responses WHERE created_at < now() - make_interval(secs => $1) ORDER BY created_at LIMIT $2)`, commit, add `RowsAffected`; stop when a round deletes fewer than `batch`; check `ctx.Err()` before each round. Implement `ExpireJob`. Register in `cmd/worker/main.go` after the sweep. Update the SQL test section for the worker (select and delete of rows allowed; update, insert and reading `body` denied).
- [ ] **Step 5: Run** the package tests and `bash scripts/db.sh test` for the SQL files. Expected: PASS.
- [ ] **Step 6: Controls**, each restored and diff-checked: delete without the age filter; window compared in the wrong direction; no batch limit (the cap test fails); loop without the round cap (cap test fails); job not registered (the runner test fails); `GRANT` widened to `UPDATE` (the SQL test fails).

### Task 2: replay behaviour, SQL completeness, records, gate

**Files:**
- Test: `backend/internal/platform/httpapi/idempotent_integration_test.go` (one test)
- Modify: `backend/tests/sql/rls_customer_actor_test.sql`, `backend/tests/sql/rls_customer_test.sql` only if their lists need the new policy names (the table is already classified; verify, change nothing otherwise)
- Modify: `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`, `docs/ADR/ADR-0007-JOB-QUEUE-OUTBOX.md` (one line: second scheduled job)
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-38-waiver-extension.md` (Extension 38: migration 0027, the worker grant, the open DR-21 decision for notifications), `docs/OPERATIONS/PHASE_1_SLICE_38_HANDOFF.md`

**Interfaces:** Consumes Task 1.

- [ ] **Step 1: Write failing test** `TestIdempotent_AKeyIsNewAgainOnceItsAnswerExpired`: a keyed write succeeds (201 or 200), a retry replays (`Idempotent-Replay: true`); then the stored row is aged beyond the window as owner, `replay.Expire` is run through the worker pool, the same key and body run again as a fresh execution (no replay header). Pick a write route whose second execution is harmless in the existing test world (the blackout or notification read-all route, as the slice 33 tests do). Expected before Task 1 code exists: compile or FAIL.
- [ ] **Step 2: Run** the test; Expected: PASS after Task 1 (it fails first only because `replay` does not exist; record that).
- [ ] **Step 3: Gate:** `gofmt -l backend` empty; full `go test -race -p 1 -count=1 -v ./...` (base 587, none skipped); `-count=5 -race` on `replay`, `httpapi`; SQL tests all exit 0 (22 files unchanged count; the worker section changed); `bash scripts/check.sh` exit 0; records and handoff written (state: 24 h provisional, notifications retention open for DR-21, the worker now deletes from one table, no independent review); `wrap_up` asking to commit slice 38.
