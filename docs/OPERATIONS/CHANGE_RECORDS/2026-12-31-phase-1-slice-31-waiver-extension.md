# Change record: Extend the Phase 1 entry-gate waiver to slice 31 (cancel the bookings inside a court closure)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirement T1-REQ-003 (T1-AC-010; DR-17 default for venue-initiated cancellation); design `docs/superpowers/specs/2026-12-31-phase1-slice31-blackout-booking-conflicts-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice31-blackout-booking-conflicts.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_31_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 31"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": stack on the slice 29 branch; opt-in flag, full refund, second person approves, no player notice; started bookings skipped and reported) and told me to execute the plan inline ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Service:** `occupancy.CoverBlackout` (blocks every free part of a blackout's interval, used after cancels free time); `payment.CloseCourtCancellingBookings` (blackout, then `CancelBooking` as the venue for each conflicting booking that has not started, in id order, then cover); `ApplyBlackout` audit detail records `cancel_requested`.
- **Route:** `POST /api/v1/courts/{id}/blackouts` accepts optional `cancel_conflicting_bookings` (default false: report only, as in slice 29). When true it also needs `bookings.manage` (403 and a denial event otherwise, nothing written). The 201 body adds `cancelled_bookings` and `skipped_bookings`. More than 50 bookings: 422 `TOO_MANY_CONFLICTS`, nothing written. Contract and error table updated.
- **No migration, role, grant, dependency or external service.**

## Why
A booking inside a closure was only reported, and cancelling it afterwards freed its time inside the closure for anyone to hold again.

## Impact and risk
This implements the **recorded default of DR-17 only** (venue cancels, full refund requested, no notice). It does not close DR-17: compensation, notice and any platform limits are still open. The refund is only requested; a second person must approve it, so a venue with one decider cannot approve the refunds of a closure it ordered. Players are **not notified** by the system. A started booking is skipped and reported, not cancelled.

## Follow-up
Enter approver name and end date; DR-17 compensation and notice; notifications; the pull request is stacked on slice 29 (pull request 34), which must merge first or this one retargets.
