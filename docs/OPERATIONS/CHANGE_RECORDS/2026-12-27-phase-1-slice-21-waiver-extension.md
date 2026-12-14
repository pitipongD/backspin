# Change record: Extend the Phase 1 entry-gate waiver to slice 21 (player cancels a booking)

- **Date:** 2026-12-27
- **Decision or change ID:** ADR-013 (tenant isolation), BR-004 (cancellation and refund request), DR-11 (authorization matrix); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 20 extension; design `docs/superpowers/specs/2026-12-27-phase1-slice21-player-cancel-design.md`; plan `docs/superpowers/plans/2026-12-27-phase1-slice21-player-cancel.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-27: asked for the next slice, chose scope A (player cancels, nothing else) and approach X1 (narrow migration 0022), approved migration 0022, the 409 after the start time and the repeat answer carrying only the refund id ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- Migration 0022: replaces the blanket actor-mode policies of 0021 on `refunds` and `audit_events` with per-command ones. Actor mode (`app.actor = 'customer'`, role `backspin_app`): `refunds` readable only for the caller's own bookings, insertable only as a requested customer cancellation refund of an own booking with the caller as requester, never updated or deleted; `audit_events` insertable only for the caller's own `booking.cancel` and `refund.request` events, never read, updated or deleted. No new role; every other table keeps its 0021 classification.
- `player.Service.Cancel` (own booking resolved through the customer view; reason 1 to 500 characters; refuses a booking that has started; runs the existing `payment.CancelBooking` with initiator customer in actor mode).
- Route `POST /api/v1/bookings/:id/cancel` (any signed-in user, `Idempotency-Key` required, body `{reason}`); contract operation `cancelBooking` implemented for the player.

Not waived and not started: reschedule by players, approve, reject and complete refund routes, staff or venue cancellation, ledger entries (a refund posts only when staff complete it, later).

## Why
A player must be able to give up a booking. A paid booking creates the refund request its policy prescribes, for staff to decide.

## Impact and risk
First player request that writes a refund request and audit events. The policies guard against bugs in calling code; code that leaves the actor unset, or SQL injection in the API process, is not stopped. Until the staff refund routes exist a requested refund waits in the database. Staff of the venue get 404 on this route even for bookings of their own venue. No independent review.

## Follow-up
Enter approver name and end date; independent review of migrations 0020 to 0022 and `internal/player`; slice 22 (staff refund routes or player reschedule); review of slices 14, 15, 17, 18 and 19.
