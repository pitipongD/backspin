# Phase 1 slice 42 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice42-blackout-overlap`, **stacked on `phase1-slice41-replay-expiry-money-routes`** (pull request 46, on 44, 43, 42, 40, 39, 38, 37, 36, 34; none merged); its pull request targets the slice 41 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-42-waiver-extension.md` (Extension 42). Design and plan under `docs/superpowers/`.

## What was built
- `occupancy.ErrBlackoutNoNewTime` and a check in `ApplyBlackout` (after the court lock and expired-hold clearing, before the insert): when the span has no sub-range outside blackout occupancy, refuse and write nothing. Only `source_type = 'blackout'` counts.
- Error table row and contract entry `BLACKOUT_ALREADY_CLOSED` (409); route description and 409 response of `createCourtBlackout`.
- Tests: six in `internal/occupancy` (same span, inside, longer span, adjacent, over a hold only, again after a lift); three routes tests (new key refused and writes nothing, two simultaneous identical requests, cancel-conflicting over an already closed span); the slice 41 finding test turned into `TestReplayExpiry_BlackoutCreateRepeatIsRefusedAfterExpiry`.
- No migration.

## Verified by actual runs
`go test -race -p 1 -count=1 -v ./...` exit 0: **621 top-level passed (612 on the slice 41 base plus 9 new; the slice 41 finding test was replaced, not added), 0 failed, 0 skipped**, 24 packages ok. `-count=5 -race` on `internal/occupancy` and on the blackout and replay-expiry tests of `httpapi` exit 0 (the full `httpapi` package was not repeated five times this slice). `bash scripts/check.sh` exit 0 (see below). `gofmt -l` empty. Controls, each restored and diff-checked: the check removed (7 tests failed, named, including the replay-expiry test); the check counting every source instead of blackouts only (9 tests failed, including the hold-over and booking cases).

## Rulings made while building
1. `TestBlackouts_TwoCreatesOverOneSlotNeverOverlapInOccupancy` expected two 201 for identical spans; that was the behaviour this slice removes (the second closure owned no occupancy). It now expects one 201 and one 409 and still checks that occupancy rows never overlap. The invariant it guards is unchanged.
2. A span over bookings is accepted even when a blackout already covers the rest: closing the time under a booking adds closed time once the booking is cancelled. Only a request that adds nothing is refused.

## A secret-scan hit that was a false positive
The first `check.sh` run stopped on one `generic-api-key` hit: a test idempotency key literal in the new concurrent test. I renamed the two keys to `black-key-race-one` and `black-key-race-two` and rescanned; no allowlist or scanner setting was changed.

## Limits
- Refused only when the whole span is already blackout-blocked; a span covered by several smaller blackouts is refused only when nothing is new.
- Existing duplicate "ghost" closures created before this change are not cleaned up.
- A late retry of an original create now gets 409 rather than 201 or a replay (the owner question about 409 for late retries applies).
- No independent review (self-review by the author); stacked, cannot merge before pull request 46 and the ones it rests on.

## Decisions that can force rework
Whether to clean up existing ghost closures (a migration or a job, needing approval); whether a late retry should return the existing closure instead of 409.
