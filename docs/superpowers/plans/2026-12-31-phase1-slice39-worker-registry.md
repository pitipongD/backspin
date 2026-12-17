# Phase 1 slice 39 (Troops): worker job registry test — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A test fails when the worker's registered job names differ from the names seeded in `scheduled_jobs`.

**Architecture:** The two `Register` calls move from `run` into `buildJobRegistry` (same package `main`); `jobs.Registry` gets an exported `Names()`; a database test compares the two sets in both directions. No runtime behaviour change, no migration.

**Tech Stack:** Go 1.27.4, pgx v5, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice39-worker-registry-design.md` (approved: extract the builder and add `Names()`, no migration, stacked on the slice 38 branch; seeded set must equal registered set by name in both directions; startup warning or refusal and outbox handlers stay out).

## Global Constraints
- No migration, role, grant, dependency; no change to what the worker runs (same two jobs, intervals, logging). Stop and ask if that changes.
- `run` must use the same builder the test uses (anti-goal: a test on a copy of the list).
- Tests first and watched red; controls restored and diff-checked; `bash scripts/check.sh` exit 0; nothing committed or pushed until the user says so.

## Review Focus
- A seeded job with no registered body fails the test and names the job: Task 1.
- A registered job with no seeded row fails the test and names the job: Task 1.
- `run` really calls `buildJobRegistry` (a control that makes `run` build its own list must fail something): Task 1.
- `Names()` returns a sorted copy, so a caller cannot change the registry through it: Task 1.

---

### Task 1: builder, accessor, test, records, gate

**Files:**
- Create: `backend/cmd/worker/jobs.go`, `backend/cmd/worker/jobs_integration_test.go`
- Modify: `backend/cmd/worker/main.go` (call the builder), `backend/internal/platform/jobs/jobs.go` (`Names`), `backend/internal/platform/jobs/jobs_integration_test.go` (one test for `Names`)
- Modify: `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`, `docs/ADR/ADR-0007-JOB-QUEUE-OUTBOX.md` (one line)
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-39-waiver-extension.md` (Extension 39, no migration), `docs/OPERATIONS/PHASE_1_SLICE_39_HANDOFF.md`

**Interfaces:**
- Produces: `func (r *Registry) Names() []string` (sorted copy; `names()` kept as an alias or replaced); `func buildJobRegistry(db jobs.TxBeginner, logger *slog.Logger) (*jobs.Registry, error)` registering `booking.SweepJobName` and `replay.ExpireJobName`.
- Consumes: `testdb.Setup`, `testdb.OpenWorker`, `env.Owner`.

- [ ] **Step 1: Write failing tests.** `TestRegistry_NamesAreSortedAndACopy` in the jobs package (register b then a; `Names()` is `[a b]`; changing the returned slice does not change a second call). `TestWorkerRegistry_MatchesTheSeededJobs` in `cmd/worker`: reads `SELECT name FROM scheduled_jobs` through the owner connection, builds the registry with `buildJobRegistry(worker, quiet)`, and fails once per name that is seeded but not registered ("seeded job %q has no registered body") and once per name registered but not seeded; also asserts both sets are non-empty. Helper `diff(seeded, registered []string) (missingBody, missingRow []string)` is tested directly with a table (equal sets, one of each kind of difference, empty inputs) so the comparison itself is pinned.
- [ ] **Step 2: Run** `cd backend && go test -p 1 -count=1 ./internal/platform/jobs ./cmd/worker`. Expected: FAIL (undefined `Names`, `buildJobRegistry`, `diff`).
- [ ] **Step 3: Implement** `Names()`, `buildJobRegistry` (moved verbatim from `run`, errors returned), `diff`, and change `run` to call the builder.
- [ ] **Step 4: Run** the same command plus `go build ./...`. Expected: PASS.
- [ ] **Step 5: Controls**, each restored and diff-checked: remove the `idempotency.expire` registration (the test fails naming it); remove the sweep registration (fails naming `booking.expire_due`); register a third name with no seeded row (fails naming it); make `run` build its own list without calling the builder (the test still passes, so this one cannot be pinned by the registry test: record it honestly and, if feasible, pin it with a test that `run` source calls the builder is **not** added; state the limit in the handoff).
- [ ] **Step 6: Records and gate:** records and handoff as listed (no migration; the limit of control 4; no runtime check); `gofmt -l backend` empty; full `go test -race -p 1 -count=1 -v ./...` (base 593, none skipped); `-count=5 -race` on `jobs` and `cmd/worker`; `bash scripts/check.sh` exit 0; self-review; `wrap_up` asking to commit slice 39.
