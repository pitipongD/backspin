# Phase 1 slice 38 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice38-retention`, **stacked on `phase1-slice37-notification-unread`** (pull request 42, on 40, 39, 38, 37, 36, 34; none merged); its pull request targets the slice 37 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-38-waiver-extension.md` (Extension 38). Design and plan: `docs/superpowers/specs/2026-12-31-phase1-slice38-replay-cache-expiry-design.md`, `docs/superpowers/plans/2026-12-31-phase1-slice38-replay-cache-expiry.md`. Nothing committed or pushed when this was written.

## What was built
- **Migration 0027** (applied to the local database only; a deployment must run it after 0026): index on `idempotent_responses (created_at)`; worker-only policies for select and delete; `GRANT SELECT (id, created_at), DELETE` to `backspin_worker`; the `scheduled_jobs` row `idempotency.expire` (3,600 s).
- **`internal/platform/replay`**: `Expire(ctx, db, window, batch, maxRounds)` deletes in transactions of `batch` rows, at most `maxRounds` per call, judged by the database clock; `ExpireJob` runs it with `Window` 24 h, `Batch` 1,000, `MaxRounds` 20 and logs a count only when above zero. Registered in `cmd/worker/main.go` after the expiry sweep.
- **Tests:** 5 in `replay` (window boundary, batching across rounds with a cap, nothing to do, cancelled context, through the real runner), 1 in `httpapi` (a key is new again after expiry; inside the window it still replays), the worker section of `rls_idempotent_responses_test.sql` rewritten (select of two columns and delete allowed; a body, a request hash, insert and update denied).

## Verified by actual runs
- `go test -race -p 1 -count=1 -v ./...` exit 0: **593 top-level passed (587 on the slice 37 base plus 6 new), 0 failed, 0 skipped**, 23 packages ok. `-count=5 -race` on `replay` and `httpapi` exit 0. `bash scripts/check.sh` exit 0 (secret scan, traceability, Go, frontend, 21 SQL files).
- Controls that failed the intended tests, each restored and diff-checked: no age filter; the comparison reversed; no batch limit; no round cap; a widened worker grant (`UPDATE (created_at)`, granted temporarily and revoked, which failed the SQL test). The sixth control replaced the job body with a no-op instead of leaving the job unregistered, and the runner test failed; "not registered" itself is not pinned by a test (it is wired by one line in `cmd/worker/main.go`).

## Rulings made while building
1. The job body lives in a new small package `internal/platform/replay` so the worker does not import HTTP code (the design left this to the builder).
2. The httpapi expiry test uses the notification read-all route because its answer changes on re-execution (2, then 0), which shows replay and re-execution without reading headers.
3. The SQL test compares counts before and after the worker's delete instead of fixing a count, because earlier sections of the file leave rows in its transaction.

## Not built, not verified
- **Not built:** retention of notifications or any other data class (open for DR-21); a configurable window; metrics; a delete of answers for a deleted user (already cascades).
- **Not verified:** run time of the delete on a very large table (the index is there, nothing was measured); the real worker process running the job on its schedule (only the runner in a test); no independent review (self-review by the author); the pull request is stacked and cannot merge before pull requests 34, 36 to 40 and 42.
- **Registration:** nothing tests that `cmd/worker` registers the job (see controls).

## Decisions that can force rework
The window length (24 hours is provisional); the approved retention schedule (DR-21) may also cover this table; whether the worker may hold a delete on a table of user data.
