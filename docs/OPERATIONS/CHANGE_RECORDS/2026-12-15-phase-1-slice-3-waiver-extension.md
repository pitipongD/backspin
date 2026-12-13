# Change record: Extend the Phase 1 entry-gate waiver to slice 3 (cancellation policy and manual refund)

- **Date:** 2026-12-15
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 and slice 2 extension records; plan `docs/superpowers/plans/2026-12-15-phase1-slice3-cancellation-refund.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-15: asked for the next slice, chose "cancellation and refund", then approved the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Waives the unmet entry gates (approved P0 requirements, DR-07, DR-16, DR-17, DR-25 values, DR-04, DR-24, DR-55) **only** for:
- versioned venue cancellation policies and their snapshot on the booking (T1-REQ-006),
- cancellation of a booking before and after payment, a deterministic refund calculation, and the manual refund path for the bank-transfer slip method (request, approval by a different person, recorded transfer, compensating ledger posting),
- refunds of receipts parked as `late_payment` exceptions in slice 2.

Not waived and not started: reschedule and the per-customer cancellation count (TJ-R3), coach and package cancellation, rain closures, no-show and check-in, provider refunds and webhooks, refund approval thresholds (every refund needs a second person until DR-16), reconciliation, settlement, the audit log, identity, HTTP, notifications.

## Why
Slice 2 can take money and confirm a booking but cannot give any back; the Troops flow needs cancellation with an explainable refund.

## Impact
New migrations 0011 and 0012, packages `internal/cancellation` and `internal/refund`, additions to `internal/booking` and `internal/payment`, SQL and Go tests, documentation. A narrow privilege change on `payment_exceptions` (the runtime role may resolve an open exception). Local synthetic data only; no new dependencies.

## Risks and rollback
Policy tier shape, rounding (DR-07), approval rule (DR-16) and the late-payment treatment (DR-55 part B) may change. Rollback: revert the slice branch and rebuild the local database (`scripts/db.sh down`, remove the volume, `up`, `migrate`).

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Re-check the gates before reschedule, no-show and provider refund work.
