# Change record: Extend the Phase 1 entry-gate waiver to slice 22 (staff decide and complete refunds)

- **Date:** 2026-12-28
- **Decision or change ID:** BR-016 (refunds need approval), DR-16 (approval threshold, **open**), DR-11 (authorization matrix); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 21 extension; design `docs/superpowers/specs/2026-12-28-phase1-slice22-refund-routes-design.md`; plan `docs/superpowers/plans/2026-12-28-phase1-slice22-refund-routes.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-28: asked for the next slice, chose scope A (decision routes plus a read route), approved the use of `bookings.manage` with no amount threshold, completion by the approver and the new read route ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- Routes `POST /api/v1/refunds/:id/approve`, `/reject` (`{reason}`) and `/complete` (`{transfer_reference}`), and `GET /api/v1/venues/:id/refunds?status=`, all behind the function `bookings.manage` on the refund's venue; they call the existing services of slice 3 (requester differs from approver, ledger posting on completion). `RefundResolver` finds a refund's venue through its booking.
- OpenAPI: the three operations implemented, `listVenueRefunds` and schema `Refund` added.
- No migration, no new function, no new role.

Not waived and not started: any amount threshold or platform approval role (DR-16), partial refunds, automatic refunds, player view of refund status, payouts and reconciliation, staff cancellation, reschedule by players.

## Why
The refund requests players create (slice 21) had no way to be seen or decided over HTTP.

## Impact and risk
First routes that move money records: completion posts a ledger transaction. **No amount threshold is enforced:** any holder of `bookings.manage` on the venue other than the requester can approve any amount (DR-16 is open); the approver may also record the transfer. The transfer reference is stored on the refund and kept out of responses, audit events and logs. No independent review.

## Follow-up
Enter approver name and end date; decide DR-16 (threshold, who decides below and above it) and then enforce it; independent review of slices 14 to 22; staff cancellation and reschedule by players.
