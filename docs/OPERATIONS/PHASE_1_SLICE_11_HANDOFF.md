# Phase 1 slice 11 (Troops): handoff note for review

**Status:** Draft, written 2026-12-23 on branch `phase1-slice11-late-payment-reclaim`, cut from the tip of `phase1-slice10-availability-grid` (pull requests 10 and 11 are open; merge them first). Built under `CHANGE_RECORDS/2026-12-23-phase-1-slice-11-waiver-extension.md` (extension 12). Design: `docs/superpowers/specs/2026-12-23-phase1-slice11-late-payment-reclaim-design.md`; plan: `docs/superpowers/plans/2026-12-23-phase1-slice11-late-payment-reclaim.md`.

**What this is not:** a notification, an automatic refund or an API. A late verification now confirms the booking when it can; the customer is not told (T1-REQ-017, OD-1).

## What was built
| Area | Files |
|---|---|
| Guard: `expired -> confirmed` allowed only with a succeeded payment and an open `late_payment` exception (body of the 0013 function plus one condition; `booking_transition_allowed` untouched) | `backend/migrations/0017_reclaim_guard.sql`, `backend/tests/sql/reclaim_guard_test.sql` |
| `occupancy.Reclaim` (permanent padded row after re-validating court, venue and hours; shared helper `lockBookableCourt` also used by `CreateHold`) | `backend/internal/occupancy/occupancy.go`, `reclaim_integration_test.go` |
| `booking.Reclaim` (start cut-off, savepoint, confirms an awaiting or expired booking), `ErrReclaimTooLate`, `ErrReclaimNotAllowed`; sweeper lock order (`ExpireDue`: lock bookings first, id order, `SKIP LOCKED`) | `backend/internal/booking/booking.go`, `reclaim_integration_test.go`, `sweep_lock_integration_test.go` |
| `payment.VerifySlip`: outcome `confirmed_late`, exception resolved as `reclaimed`, `booking.confirmed` event with `late: true` | `backend/internal/payment/payment.go`, `late_reclaim_integration_test.go` |
| Draft contract: `VerifyResult.outcome` gains `confirmed_late`; the two soft errors are listed as internal | `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go` |

## Verified by actual runs (2026-12-23)
- `bash scripts/check.sh` exit 0 ("all local checks passed"); `go test -race -p 1 -count=1 -v ./...` exit 0: **282 passed, 0 failed, 0 skipped** (baseline 266; 16 new, and 3 existing tests changed as described in the rulings); 14 SQL test files (13 before, one new); `scripts/db.sh migrate` twice, the second run skips every file.
- Each new test was seen failing first (`Reclaim` undefined; the guard refusing a justified re-claim; outcome `late_receipt` instead of `confirmed_late`; the sweeper waiting on a locked booking; `deadlock detected (SQLSTATE 40P01)` between the sweeper and a verification, reproduced by `TestPayment_LateSlipRacingTheSweeperNeverDeadlocks` before the fix, which then passed three runs in a row).
- Negative controls, each failed the intended test and was restored: the guard's `status = 'open'` condition removed (resolved-exception case); the operating-hours check removed from `occupancy.Reclaim`; the start cut-off removed from `booking.Reclaim`; the savepoint removed (the surrounding transaction was poisoned); the exception left open after a re-claim; `late: true` left out of the event; `Reclaim` never called; `SKIP LOCKED` removed from the sweeper.
- The sweeper under the worker role (`NOBYPASSRLS`, no `BYPASSRLS`) is covered by the slice 9 worker-pool tests, which ran in the same suite. **No real `go run ./cmd/worker` smoke run was done for this slice.**

## Not built, not verified
- Customer notification of the outcome; automatic refunds; a per-venue cut-off or maximum lateness (the owner chose none); a provider-webhook path; HTTP; re-pricing (the paid price is kept because verification already requires the amount to equal the intent).
- The same lock-order hazard inside `booking.Create`'s own cleanup of expired holds (it deletes occupancy rows before locking bookings); the sweeper was fixed, `Create` was not. **Closed in slice 13** (`PHASE_1_SLICE_13_HANDOFF.md`).
- No fresh-context review of the slice; the author reviewed their own work.

## Rulings made while building
1. Migration 0017 first copied the 0009 body of `bookings_guard` and so removed the reschedule rule of 0013; the existing reschedule tests caught it. It was rebuilt on the 0013 body. The applied dev-database record was removed and the file applied again (the migration is not committed anywhere else).
2. Existing tests that encoded "a late slip for a free future slot never confirms" (`TestPayment_T1_AC_137_LateSlipAfterExpiryNeverConfirms` and two refund tests) now verify after the booking's start, which is the case that still parks the receipt. The first was renamed `..._LateSlipAfterStartNeverConfirms`.
3. The exception is opened before the re-claim only for an `expired` booking (the guard needs it); a booking still awaiting payment is confirmed without one.
4. `ErrReclaimTooLate` and `ErrReclaimNotAllowed` are listed as internal in the contract test, because verification answers them as `late_receipt`.

## Decisions that can force rework
Approval of a non-terminal `expired` in REQ-005 and BR-004 (else option 2 of DR-55 part B and this slice is reverted); Finance on the paid-price rule and DR-16; the notification design (REQ-017); whether the production owner role can run the earlier definer function (ADR-015, unchanged).
