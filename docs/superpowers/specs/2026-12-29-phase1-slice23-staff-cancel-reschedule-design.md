# Phase 1 slice 23: staff cancel and reschedule a booking (design)

Status: awaiting approval, 2026-12-29. Touches the money path (venue-initiated refund request) and the authorization matrix. Builds on slices 18 (staff routes), 19 (audience dispatch) and 21 (player cancel). The owner chose scope B on 2026-12-29. No migration.

## Intent and why
A venue must be able to cancel a booking it cannot honour (rain, maintenance, a double-booking by phone) and to move a confirmed booking to another time or court, over HTTP, as the matrix already allows holders of `bookings.manage`. Cancelling gives the customer the venue-initiated refund of the booking's own policy. After this slice every operation of the OpenAPI contract is implemented except reschedule by the player.

## What I found (shapes the design)
- `POST /api/v1/bookings/:id/cancel` exists for players (slice 21): own booking only, everyone else gets the same 404, venue staff included. `payment.CancelBooking` already accepts initiator `venue`, whose refund percent comes from the booking's policy snapshot (`VenueCancelRefundPercent`).
- `booking.Reschedule` (slice 4) is complete and tested: same venue and price, the limit and notice of the booking's own policy snapshot apply to every caller, a repeat of a successful request changes nothing. There is no route; `rescheduleBooking` is the last operation marked `x-implemented: false`.
- The shared-route pattern exists (`StaffOrPlayer`, `notFoundOrDenied`, slice 19): a caller who holds the function is served as staff, others as player; a visible resource without the function is 403 with one denial event.
- The staff lifecycle routes and the reschedule answer would use `bookingJSON`, which prints `hold_expires_at` even when the booking has none: a confirmed booking shows `0001-01-01T00:00:00Z`. The player views already omit it. This is an existing inconsistency, fixed here because reschedule makes it visible to clients.

## Goals
1. **Cancel by staff:** the same route, `POST /api/v1/bookings/:id/cancel`. Order of dispatch: the booking is the caller's own, then the player rules of slice 21 apply (initiator customer), also when the caller is staff; otherwise a caller who holds `bookings.manage` for the booking's venue cancels as the venue (initiator venue, actor the staff member); otherwise 403 with one denial event if the booking belongs to one of the caller's organizations, else the same 404 as an unknown id.
2. **Venue cancel rules:** held, awaiting payment and confirmed bookings that have not started (409 once started or in another state, as for players); a repeat returns the first result; the refund is the policy's venue percent, a `requested` refund with the staff member as requester (so another person must approve it, T1-AC-134); a zero percent creates no row. The answer is the slice 21 `CancelResult`.
3. **Reschedule by staff:** `POST /api/v1/bookings/:id/reschedule`, body `{new_court_id, new_starts_at, new_ends_at, reason}`, function `bookings.manage` on the booking's venue through the existing guard (404 invisible, 403 without the function, one denial event). Answer 200 `RescheduleResult {booking, reschedule_no, changed}`. A player calling it gets 404 (not built for players).
4. **Errors:** reschedule not allowed, limit used up, too little notice, price differs, slot unavailable, court not bookable: 409 except court of another venue and malformed values: 422 with the field; not found 404.
5. **`hold_expires_at` is omitted when the booking has none**, in every staff answer.

## Non-goals
Reschedule by players; staff override of the reschedule limit or notice (a venue that must move someone at short notice cancels with the venue refund instead); staff-created bookings; changing price in a reschedule; notifications; any threshold on refund amounts (DR-16).

## Anti-goals
A staff member cancelling or moving a booking of another venue or organization; a venue cancel that creates a refund for any initiator but venue or with a requester other than the caller; the venue percent applied to a player's own cancellation; a changed answer for a player probing for bookings.

## Constraints
Stdlib only; no new dependency, role, toolchain or service; no migration (staff paths run outside actor mode on the tenant policies that exist); `scripts/check.sh` green, tests first, negative controls, handoff and docs.

## Approaches considered
- **S1, chosen:** staff branch inside the existing cancel route (audience dispatch), new reschedule route behind the function guard; services unchanged.
- S2: a separate staff path such as `/venues/:id/bookings/:id/cancel`. Cleaner separation but a second URL for one contract operation and a contract change.
- S3: staff cancel only, reschedule later. Leaves the contract incomplete for no saving of risk.

## Decisions I made (correct me)
1. **Own booking wins:** a staff member cancelling their own booking gets customer terms (the venue percent is for cancelling someone else's booking).
2. **Same start rule for staff:** a booking that has started is no longer cancelled through this route (check-in, completion and no-show cover it); the venue percent is not used for started bookings.
3. **A venue cancel needs a second approver:** the refund's requester is the staff member, so in a venue with only one person who may decide, that person cannot approve their own venue-cancel refund. Recorded as a consequence of the approved rule, not worked around.
4. **Reschedule reason:** required, trimmed, 1 to 500 characters (422), as the service requires a reason; the audit event carries it.
5. **Times:** RFC 3339 with offset (422 otherwise); end after start.
6. **Contract:** `rescheduleBooking` and the staff branch of `cancelBooking` documented; no new operation. The slice 21 test that expects 404 for venue staff on the cancel route changes to the new rule.

## Left to the builder
Where the shared start rule lives (one helper for the player and staff paths); test names and fixtures; wording of change record and handoff.

## Questions for the owner
1. Staff with `bookings.manage` cancel as the venue on the existing cancel route (the slice 21 behaviour of 404 for venue staff changes), with the venue percent of the booking's policy.
2. Staff reschedule follows the booking's own limit and notice rules, with no override.
3. The refund of a venue cancel is requested by the staff member, so a second person approves it (the existing rule).
