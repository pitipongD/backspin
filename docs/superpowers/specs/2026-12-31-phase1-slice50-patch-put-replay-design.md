# Phase 1 slice 50: replay for the three PATCH and PUT writes (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice50-patch-put-replay`, **stacked on `phase1-slice49-integration-idempotent`** (pull request 54), because the wrapper and the merged route files exist only there.

## Intent
Slice 49 made every POST write replay-safe. Three other writes still require an `Idempotency-Key` but do not store the answer, so a retry is not the first answer:
- `PATCH /courts/{id}` (edit a court),
- `PUT /courts/{id}/operating-hours` (replace the weekly hours from a date),
- `PATCH /venues/{id}` (edit a venue; carries a `version` for optimistic locking).

What a retry does today: the venue PATCH with the same `version` answers 409 `VERSION_CONFLICT` (the first call moved the version); the hours PUT for the same date is a database conflict (a test already records it); the court PATCH repeats harmlessly but audits twice. The goal is the same rule as everywhere else: the same key and request returns the first 2xx answer and the work runs once.

## Goals
- The three routes go through `idempotent(a, method, path, h)` (the wrapper is method-agnostic: it hashes method, path and body).
- The walk test covers every write method (POST, PATCH, PUT, DELETE), not only POST, so a later write route that is not wrapped fails by name.
- The contract text and `Idempotent-Replay` header on the three operations, as on the nine.
- The stale sentence in `docs/SECURITY/AUTHORIZATION_MATRIX.md` ("blackouts and fees still have no route", from slice 28) is corrected: blackout routes exist (slice 29) and price rules have routes (slice 28).

## Non-goals
No migration, role, grant, dependency or new error code. No change to the 24-hour window. No GET is wrapped. No other owner decision is resolved. No merge, retarget or comment on any pull request.

## Approaches
- **A (chosen): wrap the three routes and widen the walk test.** Smallest change that makes the rule uniform and keeps it enforced.
- **B: wrap the three routes only.** Same code, but a future PATCH or PUT route can again be forgotten without a failing test.
- **C: leave PATCH and PUT alone and document that they are state-idempotent.** False for two of the three (see Intent); rejected.

## Test plan (TDD)
- Red first: the widened walk test must name exactly the three routes before any wrapping.
- New tests in the existing `idempotent_setup_integration_test.go` style: for each route the same key and request twice gives the same status and bytes, `Idempotent-Replay: true` on the second, and one audit event (the venue PATCH also shows the version moved once, the hours PUT shows one window set); same key on another route is 422 `IDEMPOTENCY_KEY_REUSED`; a refused request (wrong function, 403) stores nothing; a failed edit (validation 422) is not stored and the corrected retry with the same key runs.
- Existing tests that send different requests under one key may fail once wrapped; each is fixed with `freshKey(...)` or an inverted assertion, and listed in the handoff (as in slice 49). `TestCourtHours_TheSameDateTwiceIsAConflictNotAnError`-style tests use two keys or a direct service call and must keep their meaning.
- Controls: remove the wrapper from one route and from the venue PATCH and expect the intended tests to fail, restore and `diff`.
- Full Go suite, `scripts/check.sh`, contract test; results reported as run.

## Honest limits
Self-review only; builds on the integration candidate of slice 49 and inherits its single merge order. DELETE routes: none exist today; the widened test only guards the future.

## Approval points
1. Approach A: wrap the three PATCH and PUT routes and widen the walk test to every write method.
2. Branch and pull request: stacked on the slice 49 branch, pull request base is that branch; `main` untouched; no auto-merge; one commit when asked.
3. Scope of the doc fix: only the stale matrix sentence; and tests changed only where the new behaviour makes them fail, each listed in the handoff.
