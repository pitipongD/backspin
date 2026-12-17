# Phase 1 slice 39 (Troops): the worker's job registry is tested against the seeded jobs (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice39-worker-registry`, cut from `phase1-slice38-retention` (pull request 43; chain 34, 36 to 40, 42, 43, none merged). Requirements: ADR-007 item 6 (scheduled jobs), T1-AC-016 (hold expiry). No migration, no route, no contract change.

## Intent and why
A scheduled job exists in two places that nothing keeps in step: a row in `scheduled_jobs` (a migration seeds it) and a body registered in `cmd/worker/main.go`. The runner claims only registered names (`name = ANY ($1)`), so a row without a body is never run and nothing says so; a body without a row never runs either. Slice 38 added the second job and I noted that no test would fail if its registration line disappeared; the first job (slice 9) is in the same state. A silent "the expiry sweep stopped" is the kind of failure this project cannot afford: held courts would stop being freed, replay answers would pile up.

## Findings from the code
- `cmd/worker/main.go` builds the job registry inline inside `run`, after opening the database from the environment, so no test can reach it. `package main` has no tests today.
- `jobs.Registry` keeps its names in an unexported map; `names()` is unexported, so a test outside the package cannot list them.
- Seeded rows: `booking.expire_due` (migration 0016) and `idempotency.expire` (migration 0027). Registered bodies: the same two.
- The outbox side has a similar gap (an event type with no handler ends `dead` with class `no_handler`; the notification handlers cover four types and others such as `booking.held` have none by design). Whether each emitted type should have a handler is a product decision, not a wiring check, so it is **not** part of this slice.

## Goals
- The worker's job registry is built by a function that tests can call (`buildJobRegistry(db, logger)`), used by `run` unchanged in behaviour.
- A test fails when the set of registered job names differs from the set of names in `scheduled_jobs`, in either direction: a seeded job nobody registered, or a registered job nobody seeded. The failure names the missing job.
- Controls: drop one registration line (the test fails naming that job); add a registered name with no seeded row (fails naming it).

## Non-goals and anti-goals
- No change to what the worker does at runtime: same jobs, same intervals, same logging. No startup check, warning or refusal to start (see Approaches).
- Not a check of outbox handlers (above), nor of job bodies, nor of intervals.
- Anti-goal: a test that passes because it reads the registry from a copy of the list instead of the one `run` uses.
- No migration, role, grant, dependency or contract change.

## Approaches
- **A. Extract the registry builder and test it against the database (recommended).** Small, no behaviour change. Needs one exported accessor on `jobs.Registry` (`Names() []string`, sorted) so a test outside the package can read it. Trade-off: the test needs a database (as most tests here do) and covers the repository's wiring, not a deployed worker.
- **B. Test inside the `jobs` package only.** Cannot see what `cmd/worker` registers, so it would not catch the case that motivated this.
- **C. Also make the worker warn or refuse to start when a seeded job has no body.** Catches a bad deploy at runtime. Trade-off: it changes runtime behaviour, and refusing to start would crash an old worker during a rollout where the migration (new row) lands before the new worker binary; a warning is safe but nobody reads it. Better as its own decision later.

I recommend A.

## Design (approach A)
- `cmd/worker/jobs.go`: `buildJobRegistry(db jobs.TxBeginner, logger *slog.Logger) (*jobs.Registry, error)` holding the two `Register` calls now in `run`; `run` calls it.
- `internal/platform/jobs/jobs.go`: `func (r *Registry) Names() []string` (sorted copy); the unexported `names()` becomes a call to it.
- `cmd/worker/jobs_integration_test.go`: opens the owner connection through `testdb.Setup`, reads `SELECT name FROM scheduled_jobs`, builds the registry with a worker pool, compares the two sets in both directions, reports each difference by name.
- Records: change record (Extension 39, no migration), backlog and gate rows, changelog, a line in ADR-0007, handoff.

## Constraints
- Stdlib only; no migration. Tests first and watched red (the first red is the missing builder and accessor); controls restored and diff-checked; `scripts/check.sh` exit 0. Stop and ask if the work needs a schema change or a runtime behaviour change.

## Left to the builder
File and function names beyond those above, and whether the test also asserts the jobs' intervals are positive (already a table constraint; do not add).

## Questions for approval
1. May this slice extract the registry builder out of `run` and add `Names()` to `jobs.Registry`, with no migration and no runtime behaviour change, stacked on the slice 38 branch?
2. Is the rule right: the set of seeded job names must equal the set of registered job names, checked in both directions by name, in a database test?
3. Do you agree that a startup warning or refusal and the outbox-handler question stay out of this slice?
