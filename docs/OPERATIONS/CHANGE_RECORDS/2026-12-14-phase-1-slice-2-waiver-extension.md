# Change record: Extend the Phase 1 entry-gate waiver to slice 2 (items 8 and 9, manual slip path)

- **Date:** 2026-12-14
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates; extends `2026-11-30-phase-1-entry-gates-waiver.md` and `2026-12-13-phase-1-slice-1-waiver-extension.md`; plan `docs/superpowers/plans/2026-12-14-phase1-slice2-booking-slip-ledger.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-14: asked for the next slice, chose scope B (booking, slip payment, ledger), then approved the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Waives the unmet entry gates (approved P0 requirements, DR-04, DR-10 policy, DR-13/14, DR-16, DR-53, DR-55) **only** for:
- **Item 8:** `bookings`, `booking_events`, idempotency keys, the BR-004 state machine, quote and policy snapshots.
- **Item 9, manual path only:** a bank-transfer slip payment intent, staff verification, a balanced immutable ledger, confirmation of the booking and an outbox event. No provider adapter, no webhook, no refund, no settlement.

Not waived and not started: identity (item 3), audit log (item 4), cancellation or refund of a paid booking, staff-entered cash, pay-later and comped bookings (OD-8), late-payment re-claim (DR-55 part B), file storage for slips, HTTP endpoints. A payment received after the hold expired never confirms a booking in this slice; it is ledgered and parked as an open exception.

## Why
Prove the booking-to-confirmation path, with idempotency, a balanced ledger and no overlapping bookings, for the first pilot venue's real payment method (TJ-R1).

## Impact
New migrations 0008 to 0010 (ledger, bookings, payments), packages `internal/ledger`, `internal/booking`, `internal/payment`, a narrow change to slice 1 privileges (the runtime role may update only `court_occupancy.hold_expires_at`), SQL and Go tests, and documentation updates. Local synthetic data only; no new dependencies.

## Risks and rollback
Ledger account structure and the booking channel column may change when finance decides DR-13/14 and OD-8 is written; DR-53 and DR-55 may change the transition table. Rollback: revert the slice branch and rebuild the local database (`scripts/db.sh down`, remove the volume, `up`, `migrate`).

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Re-check the gates before item 3 (identity) and before cancellation, refund and late-payment work.
