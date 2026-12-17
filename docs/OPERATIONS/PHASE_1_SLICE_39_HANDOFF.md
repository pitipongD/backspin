# Phase 1 slice 39 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice39-worker-registry`, **stacked on `phase1-slice38-retention`** (pull request 43, on 42, 40, 39, 38, 37, 36, 34; none merged); its pull request targets the slice 38 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-39-waiver-extension.md` (Extension 39). Design and plan: `docs/superpowers/specs/2026-12-31-phase1-slice39-worker-registry-design.md`, `docs/superpowers/plans/2026-12-31-phase1-slice39-worker-registry.md`. Nothing committed or pushed when this was written.

## What was built
- `cmd/worker/jobs.go`: `buildJobRegistry(db *database.Pool, logger)` registers the two jobs (moved from `run`, which now calls it) and `diff(seeded, registered)`.
- `jobs.Registry.Names()`: sorted copy; the runner's claim uses it.
- Tests: `TestRegistry_NamesAreSortedAndACopy` (jobs), `TestDiff_NamesWhatIsMissingOnEachSide` (table), `TestWorkerRegistry_MatchesTheSeededJobs` (database). No migration; no runtime behaviour change.

## Verified by actual runs
- `go test -race -p 1 -count=1 -v ./...` exit 0: **596 top-level passed (593 on the slice 38 base plus 3 new), 0 failed, 0 skipped**, 24 packages ok. `-count=5 -race` on `jobs` and `cmd/worker` exit 0. `bash scripts/check.sh` exit 0.
- Controls that failed the intended tests, each restored and diff-checked: the replay expiry registration removed (named `idempotency.expire`); the sweep registration removed (named `booking.expire_due`); a registered name with no row (named `ghost.job`; the first attempt did not build for a missing import and was redone); the comparison ignoring one side (table test); `Names` without sorting.

## Limits, stated plainly
- **Not pinned:** that `run` calls `buildJobRegistry`. A `run` that built its own list would pass every test here; the guard is structural (one call, one place) and a reviewer reading `cmd/worker/main.go`. I did not add a source-reading test.
- The test covers the repository, not a deployed worker or a database whose `scheduled_jobs` was edited by hand.
- No independent review (self-review by the author); the pull request is stacked and cannot merge before pull requests 34, 36 to 40, 42 and 43.

## Rulings made while building
1. `buildJobRegistry` takes `*database.Pool` (not the narrow `TxBeginner`), because `booking.SweepJob` needs `WithTenantTx`; the first version did not compile with the interface.
2. `names()` was replaced by the exported `Names()` rather than kept beside it, to keep one way to read the names.

## Not built
A startup warning or refusal, the outbox-handler question, a check of intervals or job bodies.

## Decisions that can force rework
Whether the worker should warn or refuse at startup when a seeded job has no body; whether every outbox event type must have a handler.
