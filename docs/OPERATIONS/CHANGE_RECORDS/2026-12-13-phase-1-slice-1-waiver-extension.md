# Change record: Extend the Phase 1 entry-gate waiver to slice 1 (items 5, 6, 7 for the Troops pilot)

- **Date:** 2026-12-13
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates; extends `2026-11-30-phase-1-entry-gates-waiver.md`; plan `docs/superpowers/plans/2026-12-13-phase1-slice1-court-inventory-pricing-occupancy.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-13: "เริ่มสไลซ์แรก", then approval of the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Waives the unmet entry gates (approved P0 requirements, DR-04, DR-10 policy, DR-25 values, DR-53, DR-55) **only** for:
- **Item 5, data and service level:** venues, courts, operating hours and venue policy values (REQ-002, REQ-003 subset). No HTTP endpoints, no identity, no admin review flow.
- **Item 6:** versioned price rules and a pure price-calculation function (REQ-006, DR-28). No quote persistence and no cancellation-policy snapshot.
- **Item 7:** `court_occupancy` with the exclusion constraint, hold creation and expiry, blackout application (ADR-014). No booking state machine, no payment, no webhook.

Nothing in the slice may depend on DR-04, DR-10, DR-53 or DR-55. `court_occupancy.source_id` has no foreign key until item 8 adds `bookings`. Troops values are data (venue policy and price rule rows, a dev-only seed), never constants, and are marked **[CONFIRM WITH VENUE]**.

## Why
Prove the concurrency and tenant-isolation exit criteria of Phase 1 early for the first pilot venue (Troops Sukumwit) while identity and payment decisions are still open.

## Impact
New migrations 0004 to 0007, new Go packages `internal/court`, `internal/pricing`, `internal/occupancy`, SQL tests, a dev seed, and documentation updates (backlog, gate status, traceability matrix, CHANGELOG). Local synthetic data only; no migration is applied outside a local environment. No new dependencies.

## Risks and rollback
Tables and rules may be reworked if DR-53 (does `completed` keep its occupancy row), DR-55 (late-payment re-claim), OD-3 (overnight hours), DR-07 (rounding) or DR-25 values change. Rollback: the slice lives on one branch; revert the merge. Migrations are forward-only, so a local database is rebuilt from scratch (`scripts/db.sh down`, remove the volume, `up`, `migrate`).

## Follow-up
- Enter the approver name and end date here and in the 2026-11-30 record.
- Re-check the entry gates before item 3 (identity) and item 8 (booking).
