# Phase 1 slice 23 (Troops): handoff note for review

**Status:** Draft, 2026-12-29, branch `phase1-slice23-staff-cancel-reschedule`, cut from the tip of `phase1-slice22-refund-routes` (stacked; pull requests 10 to 23 are open). Change record: `CHANGE_RECORDS/2026-12-29-phase-1-slice-23-waiver-extension.md` (Extension 24). Design: `docs/superpowers/specs/2026-12-29-phase1-slice23-staff-cancel-reschedule-design.md`; plan: `docs/superpowers/plans/2026-12-29-phase1-slice23-staff-cancel-reschedule.md`.

**What this is not:** reschedule by players, an override of the reschedule limit or notice, a DR-16 threshold, staff-created bookings, notifications. No migration. No independent review.

## What was built
| Area | Files |
|---|---|
| Shared start rule `booking.CancellableAt`, `booking.ErrNotCancellable` (`player.ErrNotCancellable` is the same value) | `internal/booking/booking.go`, `internal/player/player.go` |
| Cancel route dispatches by audience: own booking on player terms, else function holder as venue, else 403 or 404 | `internal/platform/httpapi/player_write_routes.go` |
| Reschedule route, error mapping, `hold_expires_at` omitted when empty | `internal/platform/httpapi/staff_routes.go` |
| Tests | `staff_cancel_integration_test.go`, `staff_reschedule_integration_test.go`, slice 21 own-booking test adjusted |
| Contract | `rescheduleBooking` implemented, `cancelBooking` described, `booking.ErrNotCancellable` mapped (409) |

## Verified by actual runs (2026-12-29)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **481 passed (top-level tests), 0 failed, 0 skipped** (469 before; 12 new: 8 cancel, 4 reschedule). 18 SQL test files (unchanged). httpapi, player and booking packages passed `-race -count=5`.
- Controls that failed the intended tests and were restored: cancel: staff branch with customer initiator, own-booking path skipped, function not required, start rule removed from the staff branch, requester not the caller; reschedule: wrong function, actor taken from the session id, key check removed, reason cap removed, wrong-venue error unmapped, limit error unmapped, clock ignored for notice.

## Process disclosure
Tests were written and seen failing before the code (cancel: six failures; reschedule: the route returned 404). Two reschedule controls did not work first time: the actor control did not build and a replacement did not match its text, and "reason not required" passed because the service refuses a blank reason on its own (the route-level check only adds the 500 character cap, which a control did catch). The reschedule tests first expected no denial events for 404 answers, which is wrong for guarded staff routes (the guard records one for every refusal, as in slice 18); the test was corrected to that existing behaviour. A hex digit error in my test fixture (slip hash) was found by the first run. Self-review only; no subagent.

## Rulings made while building
1. **Own booking wins:** a staff member cancelling their own booking gets customer terms (tested at 1 hour before the start: customer 0%, venue 100%).
2. **Same start rule for staff:** a booking that has started is 409 for staff too.
3. **Second approver:** the staff member is the requester of the venue refund, so they cannot approve it (409); a venue with one decider cannot approve its own venue cancel.
4. **No override:** reschedule follows the booking's own limit, notice, price and venue. A venue that must move someone at short notice cancels with the venue refund.
5. **Courts:** a court that is missing, hidden or of another venue is 422 on `new_court_id` (the court is the caller's input), not 404.
6. **Status codes:** price-differs, too little notice, limit used up, not allowed and slot taken are 409. The contract's domain error table lists 422 for price-differs and notice (and for the check-in window, which slice 18 also answers with 409): the table and the routes disagree and the table was not changed. Needs a decision.
7. **Slice 21 behaviour replaced:** venue staff with the function used to get 404 on the cancel route; they are now served (403 without the function and with the booking in their organization, 404 otherwise). The slice 21 own-booking test lost its owner, manager and staff cases; the new tests cover them.
8. **Denial events on 404:** the function guard records one denial event for every refusal including 404 (existing behaviour); the cancel route's own 404 for players records none.
9. **`hold_expires_at`** is omitted in staff answers when a booking has none (before: the epoch).
10. **No migration:** staff paths use tenant policies that already exist.

## Not built, not verified
Reschedule by players; a threshold on venue refund amounts; behaviour when a venue cancel and a player cancel race beyond the parallel staff cancel test; time zones other than Asia/Bangkok; no independent review of slices 14 to 23.

## Decisions that can force rework
DR-16; whether the contract's 422 or the routes' 409 stands for price and notice; whether staff may override the reschedule rules for emergencies; whether a venue cancel should be approved by someone other than the cancelling person.
