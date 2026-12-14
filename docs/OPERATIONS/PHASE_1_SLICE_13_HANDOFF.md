# Phase 1 slice 13 (Troops): handoff note for review

**Status:** Draft, written 2026-12-24 on branch `phase1-slice13-hold-lock-order`, cut from the tip of `phase1-slice12-daily-report` (pull requests 10 to 13 are open; merge them first). Built under `CHANGE_RECORDS/2026-12-24-phase-1-slice-13-waiver-extension.md` (extension 14). Design: `docs/superpowers/specs/2026-12-24-phase1-slice13-hold-lock-order-design.md`; plan: `docs/superpowers/plans/2026-12-24-phase1-slice13-hold-lock-order.md`.

**What this is not:** a new capability. It closes a known deadlock window.

## What was built
| Area | Files |
|---|---|
| `clearExpiredHolds`: lock the owning bookings (id order, `SKIP LOCKED`), then delete the expired rows of the locked bookings, of other source types and orphan rows; used by `CreateHold` and `ApplyBlackout` | `backend/internal/occupancy/occupancy.go`, `backend/internal/occupancy/blackout.go` |
| Tests: a locked booking is skipped by `CreateHold` and by `ApplyBlackout` (no wait, row kept, then cleared after release); unlocked and tournament-block expired rows still cleared; a live hold is never deleted; `booking.Create` racing `VerifySlip` for 25 rounds | `backend/internal/occupancy/lock_order_integration_test.go`, `backend/internal/payment/lock_order_race_integration_test.go` |

## Verified by actual runs (2026-12-24)
- `bash scripts/check.sh` exit 0 ("all local checks passed"); `go test -race -p 1 -count=1 -v ./...` exit 0: **302 passed, 0 failed, 0 skipped** (baseline 297; 5 new); 14 SQL test files (no migration). The race test also passed five more runs with `-count=5` under the race detector.
- Before the change, `TestPayment_CreateRacingLateVerifyNeverDeadlocks` failed in all three runs with `deadlock detected (SQLSTATE 40P01)` in round 1 (once on the verification, twice on the booking); after it, it passed every run. The two skip tests also failed before the change.
- Negative controls, each failed the intended tests and was restored: `SKIP LOCKED` removed (both skip tests wait out their 5 s limit); the locked-booking filter replaced by `true` (both skip tests fail).

## Not built, not verified
- Multi-process behaviour (tests use goroutines in one process); behaviour under production load.
- No fresh-context review of the slice; the author reviewed their own work.

## Rulings made while building
1. The first version deleted only rows of locked bookings and so stopped clearing rows that have no booking at all (older slice 1 tests use such rows and failed). Orphan rows are now cleared too, since there is no booking to lock.
2. In the blackout test the locked booking is reported as a conflict (its row still blocks) and is not in `ExpiredSourceIDs`; this follows from the design and is asserted.
3. The tournament-block row in the test is inserted with the owner connection; the `source_type` check allows `tournament_block`.

## Decisions that can force rework
Whether the layering shortcut (occupancy reading `bookings` by name) is acceptable or the lock should move to the callers (approach B of the design); how long a slot may show "unavailable" to a customer while a verification is in progress (the lock is held only for the verification transaction).
