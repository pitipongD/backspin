# Change record: Money rounding: per line decided, mode and remainder owner deferred

- **Date:** 2026-11-30
- **Decision or change ID:** DR-07
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner answers in a facilitated chat session on 2026-11-30 (`docs/OPERATIONS/WORKSHOP_DR-07-08-09-10-25.md`). No venue, finance, support or engineering participant took part and no pre-work evidence was collected. The approver's name is not recorded in the repository and must be entered before this record is final.
- **Requested by:** Product owner
- **Status of this record:** Draft, written from the chat session.

## What changes
Partly decided: percentage amounts (fees, discounts) are rounded **per line item**, with one documented rule so every line is reproducible. **Not decided and deferred to finance:** the rounding mode (half-up or half-even) and who bears any remainder (platform, venue or allocation to a line). No finance participant took part.

## Why
Unblocks the booking, pricing and payment slice (Phase 1 items 6 to 9; Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
BR-005 (rounding bullet and known gaps), REQ-006 OD-2, REQ-007 OD-8; settlement statements and ledger tests.

## Risks and rollback
Price calculation cannot be finalised until finance decides; the three methods in the workshop example differ by up to 2 satang on one basket.

## Follow-up
Finance decides the mode and the remainder owner and gives real examples; record with a date.
