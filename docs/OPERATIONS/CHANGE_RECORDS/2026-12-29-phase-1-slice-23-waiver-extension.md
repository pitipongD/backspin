# Change record: Extend the Phase 1 entry-gate waiver to slice 23 (staff cancel and reschedule a booking)

- **Date:** 2026-12-29
- **Decision or change ID:** BR-007 (cancellation and reschedule rules), BR-016 (refunds need approval), DR-16 (approval threshold, **open**), DR-11 (authorization matrix); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 22 extension; design `docs/superpowers/specs/2026-12-29-phase1-slice23-staff-cancel-reschedule-design.md`; plan `docs/superpowers/plans/2026-12-29-phase1-slice23-staff-cancel-reschedule.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-29: asked for the next slice, chose scope B (staff cancel and reschedule, no migration), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- `POST /api/v1/bookings/:id/cancel` also serves staff: the caller's own booking keeps the player's terms; otherwise a holder of `bookings.manage` for the booking's venue cancels as the venue (venue refund percent of the booking's policy, a refund request with the staff member as requester). Slice 21's "404 for venue staff" is replaced: staff with the function are served, staff without it on a booking of their organization get 403 with one denial event, everyone else the plain 404.
- `POST /api/v1/bookings/:id/reschedule` (function `bookings.manage`) over the existing `booking.Reschedule`: the booking's own limit, notice, price and venue rules apply with no override.
- One shared start rule `booking.CancellableAt`; staff answers omit `hold_expires_at` when a booking has none; contract: `rescheduleBooking` implemented, `cancelBooking` described, `booking.ErrNotCancellable` mapped.
- No migration, no new function, no new role.

Not waived and not started: reschedule by players, staff override of the limit or notice, amount thresholds (DR-16), staff-created bookings, notifications.

## Why
A venue must be able to cancel or move a booking it cannot honour, over HTTP, as the authorization matrix already allows.

## Impact and risk
A venue cancel creates a refund request for the full venue percent; a second person must approve it, so a venue whose only decider is the cancelling person cannot approve it. No amount threshold (DR-16 open). Status codes for price-differs and too-little-notice are 409, while the contract's domain error table lists 422 for them (the same divergence as the check-in window). No independent review.

## Follow-up
Enter approver name and end date; decide DR-16; align domain error statuses with the contract table; independent review of slices 14 to 23; reschedule by players.
