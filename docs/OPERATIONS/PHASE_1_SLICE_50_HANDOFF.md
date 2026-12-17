# Phase 1 slice 50 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice50-patch-put-replay`, **stacked on `phase1-slice49-integration-idempotent`** (pull request 54); its pull request targets that branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-50-waiver-extension.md`.

## What was built
- The `add` helpers of `court_setup_routes.go` and `venue_routes.go` wrap POST, PATCH and PUT handlers; guards stay outside the wrapper.
- Walk test widened to every write method; its message now names the method.
- Tests `TestIdempotent_CourtEditAndHoursReplay` and `TestIdempotent_VenueEditReplay`: same key and request twice gives the same bytes and `Idempotent-Replay: true` with one audit event (venue version moved once); key reuse with another body or another route is 422; a refused request stores nothing; a 422 edit is not stored and the corrected retry runs.
- Contract text and header on the three operations; one stale sentence in `AUTHORIZATION_MATRIX.md` corrected.

## Verified by actual runs
`scripts/check.sh` exit 0; 738 Go tests passed, 0 failed, 0 skipped (slice 49 had 736). Red before the change: the widened walk test named exactly `PUT /courts/:id/operating-hours`, `PATCH /courts/:id`, `PATCH /venues/:id`. Controls: PATCH and PUT unwrapped in the venue file, then in the court file; the walk test and the family test failed each time; files restored and diff-checked.

## Existing tests changed
- `TestVenues_ParallelEditsOneWins` sent six different edits under one key; it now uses a fresh key per request (it expects one winner and five version conflicts).
- One of my own new assertions was wrong first (a key is scoped to the caller, so the reuse check uses one caller); fixed before the run that counts.

## Limits
Self-review only; stacked on an integration candidate with one merge order. No DELETE route exists; the widened test only guards future ones. The fee wording in the matrix sentence is unverified (I kept "fees" as the earlier text had it).

## Decisions that can force rework
The real merge order; the 24-hour window (decision 8).
