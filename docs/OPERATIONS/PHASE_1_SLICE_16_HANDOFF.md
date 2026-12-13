# Phase 1 slice 16 (Troops): handoff note for review

**Status:** Draft, 2026-12-24, branch `phase1-slice16-reclaim-court-lock`, cut from the tip of `phase1-slice15-org-memberships` (stacked; merge pull requests 10 to 16 first). Change record: `CHANGE_RECORDS/2026-12-24-phase-1-slice-16-waiver-extension.md` (extension 17).

## What changed
- `backend/internal/booking/booking.go`: `Reclaim` takes the court row `FOR UPDATE` inside its savepoint, after the booking lock and before occupancy rows.
- `docs/ADR/ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`: note on the lock order for this path.
- `backend/internal/payment/lock_order_race_integration_test.go`: new `TestPayment_ReclaimWaitsForAnInFlightCreateOnTheCourt`.

## Verified by actual runs (2026-12-24)
- New test written first and seen failing ("the re-claim did not wait for the court row"), then passing after the change.
- `TestPayment_CreateRacingLateVerifyNeverDeadlocks` with `-race -count=20` (25 rounds each) passed; before the change it failed in 2 of 6 runs.
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: 348 passed, 0 failed, 0 skipped (347 before).

## Not verified
- The deadlock itself is not reproduced deterministically; the new test proves the serialization the fix relies on, and the old race test passing 500 rounds is statistical, not proof. Behaviour with several processes under production load is untested.
- Whether other paths touching occupancy rows without the court lock can still deadlock (for example `booking.Cancel` deleting rows) was not audited.
- No independent review. PR 14's description still says slice 13 removed the deadlock; it was not edited.

## Ruling
The lock sits in `booking.Reclaim`, not `occupancy.Reclaim`, because the UPDATE that races is in the booking function and the court lock must precede it. Cost if wrong: another path with the same UPDATE would need the same lock.
