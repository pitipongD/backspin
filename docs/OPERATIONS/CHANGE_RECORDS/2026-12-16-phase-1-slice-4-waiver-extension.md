# Change record: Extend the Phase 1 entry-gate waiver to slice 4 (reschedule of a confirmed booking)

- **Date:** 2026-12-16
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1, 2 and 3 extension records; plan `docs/superpowers/plans/2026-12-16-phase1-slice4-reschedule.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-16: asked for the next slice, chose "reschedule", then approved the written plan, which stated the conflict below ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Builds reschedule of a **confirmed** booking for the Troops pilot (TJ-R3, gap G-03): a limit and a minimum notice taken from the booking's cancellation-policy snapshot, same price, same venue, one transaction, history recorded.

**This brings forward something a recorded decision deferred.** T1-REQ-005 OD-6 (DR-25, 2026-11-30) says reschedule is a later release and that at launch a player cancels and rebooks. The product owner asked for it now. The decision record is not changed; the feature is inactive for any policy version without reschedule values.

Waives the unmet entry gates (approved P0 requirements, DR-04, DR-17, DR-24, DR-25 values) **only** for that scope.

Not waived and not started: staff override of the limit or notice (needs permission, reason and audit), price differences (extra charge or refund), rescheduling before payment, coach, package and tournament reschedule, the per-customer cancellation count, notifications to affected participants, HTTP, identity, audit log.

## Why
Troops lets customers move a booking once with 24 hours' notice; without it the venue cannot adopt the system for that case.

## Impact
New migration 0013 (policy columns, `booking_reschedules`, `bookings.reschedule_count`, a stricter guard that allows a booking's court and interval to change only with a matching history row), `booking.Reschedule`, tests and documentation. The runtime role gains UPDATE on four booking columns that the guard controls. Local synthetic data only; no new dependencies.

## Risks and rollback
OD-6 may be decided differently; DR-17 and DR-25 values and the tier of price-difference handling are open; DR-53 may change how occupancy and interval changes are treated. Rollback: revert the slice branch and rebuild the local database (`scripts/db.sh down`, remove the volume, `up`, `migrate`).

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide OD-6 formally before any venue other than the pilot uses reschedule.
