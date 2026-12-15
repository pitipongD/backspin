# Phase 1 slice 31 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice31-blackout-booking-conflicts`, **stacked on `phase1-slice29-blackout-routes`** (pull request 34, not merged); its pull request targets that branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-31-waiver-extension.md` (Extension 32). Design: `docs/superpowers/specs/2026-12-31-phase1-slice31-blackout-booking-conflicts-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice31-blackout-booking-conflicts.md`. Nothing committed or pushed when this was written.

## What was built
- `occupancy.CoverBlackout`: blocks every free part of a blackout's interval (court row lock, refuses a lifted or ended blackout). `ApplyBlackout` audit detail gains `cancel_requested`.
- `payment.CloseCourtCancellingBookings` (in `payment`, because `payment` already imports `occupancy`; the other direction is an import cycle): blackout, then `CancelBooking` as the venue for each conflicting booking that has not started (ascending id, reason `court closed: <reason>`), then `CoverBlackout`. More than 50 bookings: `ErrTooManyConflicts`. A booking that has started is skipped with reason `started`.
- `POST /api/v1/courts/{id}/blackouts`: optional `cancel_conflicting_bookings`; with it the caller also needs `bookings.manage` (checked in the same transaction; 403 plus a denial event, nothing written). The 201 body adds `cancelled_bookings` and `skipped_bookings` (always arrays). Error row `payment.ErrTooManyConflicts` 422 `TOO_MANY_CONFLICTS`; contract updated.
- Tests: 4 in `occupancy`, 8 in `payment`, 6 in `httpapi`, one case in the service failure branch test.

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` exit 0: **527 top-level passed (509 on the slice 29 base plus 18 new), 0 failed, 0 skipped**, 21 packages ok. 19 SQL test files (no migration).
- `-count=5` with `-race` on occupancy, payment, httpapi, contract: exit 0. `bash scripts/check.sh` exit 0 ("all local checks passed") on the finished branch.
- Controls, each restored and diff-checked, that failed the intended tests: cover step skipped; started check removed; limit removed; initiator `customer` instead of `venue` (needed a policy whose customer tier differs from the venue's, the first version of the test would not have noticed); second function check removed; flag ignored; null instead of empty arrays; error row removed. Occupancy: cover inserts nothing, lifted blackout allowed, audit flag removed.
- **Did not fail:** sorting the booking ids (`ORDER BY id`) is not pinned; correctness against a parallel player cancel held anyway (the booking lock serializes them, the parallel test passed five rounds). The 50 limit is tested by lowering a package variable to 2, not with 51 real bookings.
- First attempts that did not work: one control left the code in place (`false && err != nil` still ran the call) and one did not build (`time` not imported); both were redone. The rollback test first edited a protected column, then a protected payment status, and now disables the payment trigger inside the test to make one cancel fail after another succeeded.

## Rulings made while building
1. The blackout audit event records `cancel_requested`, not the number cancelled (the count is in the answer and in one `booking.cancel` event per booking). The design said it would record the count.
2. The over-long-reason cutting in the design was dropped: 14 characters plus a reason of at most 200 is far below the booking reason cap.
3. `conflicts` in the answer is still the full list of conflicting source ids of slice 29; `cancelled_bookings` plus `skipped_bookings` cover the bookings among them.
4. No HTTP test for "more than 50": the limit and its 422 mapping are covered by the payment test and the branch test of the error table.
5. Self-approval is **403 `SELF_APPROVAL_FORBIDDEN`** (the table says so; an earlier note called it 409).

## Not built, not verified
- **Not built:** notifying players (staff must tell them by hand); DR-17 compensation, notice and platform limits; cancelling the bookings of a blackout that already exists; moving bookings to another court; tournament blocks.
- **A venue with one decider** cannot approve the refunds of a closure it ordered (second-person rule).
- **Idempotency-Key** is only checked for shape on this route, as everywhere: a retry of a successful call with the same key makes a second blackout and, with the flag, finds nothing left to cancel, so the first answer's lists are lost. Existing property of slice 29, now more visible.
- **Not verified:** no independent review (self-review by the author); behaviour with tournament blocks inside the interval; the pull request is stacked, so it cannot merge before pull request 34.

## Decisions that can force rework
DR-17 (compensation, notice, limits); whether the second function should be `bookings.manage` or a new one; whether a closure should refuse instead of skipping started bookings.
