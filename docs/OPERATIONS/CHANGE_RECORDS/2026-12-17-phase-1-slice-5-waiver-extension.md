# Change record: Extend the Phase 1 entry-gate waiver to slice 5 (check-in, completion and no-show)

- **Date:** 2026-12-17
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 4 extension records; plan `docs/superpowers/plans/2026-12-17-phase1-slice5-checkin-noshow.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-17: asked for the next slice, chose "check-in + no-show", then approved the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Builds check-in, completion and no-show of a **confirmed** court booking (BR-004, BR-007, T1-REQ-005): the check-in window comes from the booking's policy snapshot; check-in inside the window, completion after the end, no-show after the window has closed; court released at the right moment; outbox events queued.

Waives the unmet entry gates (approved P0 requirements, DR-04, DR-17, DR-24, DR-25 values) **only** for that scope.

Not waived and not started: authorization of who may act (DR-04, so "authorized actor" is **not** satisfied; the actor is an unchecked identifier), approved automation for no-show, the money consequence of a no-show (no refund and no ledger entry is created; the funds stay held), session deduction for coach packages (TJ-R8), QR codes, staff override, disputes, HTTP, identity, audit log, notifications.

## Why
Troops needs to record who arrived and which bookings were not used; without it a booking never leaves `confirmed`.

## Impact
New migration 0014 (check-in window columns in the cancellation policy), `booking.CheckIn`, `Complete`, `MarkNoShow`, tests and documentation. No change to the runtime role's privileges is expected. Local synthetic data only; no new dependencies.

## Risks and rollback
OD-3 (window values) is open; the money rule for a no-show is open; automation and authorization are open. Rollback: revert the slice branch and rebuild the local database (`scripts/db.sh down`, remove the volume, `up`, `migrate`).

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide OD-3 values, who may check in or mark no-show, and what a no-show does to the money.
