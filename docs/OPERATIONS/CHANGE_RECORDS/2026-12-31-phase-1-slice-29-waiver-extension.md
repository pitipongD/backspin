# Change record: Extend the Phase 1 entry-gate waiver to slice 29 (staff close and lift a court blackout over HTTP)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirement T1-REQ-003 (AC-010 blackout never changes a booking, DR-17 still open); design `docs/superpowers/specs/2026-12-31-phase1-slice29-blackout-routes-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice29-blackout-routes.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_29_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B and allowed one new migration ("เลือก B อนุญาต migration"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ") and told me to execute the plan inline ("ดำเนินการ"). The migration permission covers migration 0023 only: no new dependency, toolchain change, external service or database role.
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration `0023_court_blackout_lift.sql`** (applied to the local development database only): `court_blackouts` gets `lifted_at`, `lifted_by`, `lift_reason`; a before-update trigger allows exactly one change (set all three, once, with a non-blank reason; every other column unchanged); an update policy by organization; `GRANT UPDATE` on those three columns to `backspin_app`. No delete on blackouts for anyone; nothing for `backspin_worker` or `backspin_customer`. Forward-only; not applied to any shared or production database.
- **Service:** `occupancy.ApplyBlackout` takes an optional `ActorID` and writes audit event `court.blackout`; new `occupancy.LiftBlackout` records the lift, deletes the blackout's occupancy rows that end after now and writes `court.blackout_lift`. Both audit actions are in `audit.Covered`.
- **Routes** (function `blackouts.manage`, Idempotency-Key, strict JSON): `POST /api/v1/courts/{id}/blackouts` (201; bookings inside are reported as `conflicts`, never changed), `GET /api/v1/courts/{id}/blackouts`, `POST /api/v1/blackouts/{id}/lift`. New resolver `BlackoutResolver`; six error rows (`BLACKOUT_STATE_CONFLICT` 409, 404s answer the generic body, `VALIDATION_FAILED` 422); contract operations, schemas and `x-domain-errors` entries.

## Why
Slice 1 built blackouts at service level only; staff had no way to close a court or to undo a mistake, and the audit trail did not name who did it.

## Impact and risk
A staff member with `blackouts.manage` can take a court out of sale for up to 90 days and lift any blackout of their venue. Bookings already inside the interval keep their status and slot; what to do with them is DR-17 and is not decided here. Customers are not notified. The migration is the first change to a table made insert-only in 0007; the trigger and the column grant are the two controls, each pinned by an SQL test and by a control run by hand.

## Follow-up
Enter approver name and end date; decide DR-17 (booking handling inside a blackout); notifications; deleting future operating hours (needs its own grant, a later slice); an independent review of the migration.
