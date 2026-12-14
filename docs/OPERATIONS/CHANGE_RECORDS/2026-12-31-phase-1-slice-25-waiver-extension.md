# Change record: Extend the Phase 1 entry-gate waiver to slice 25 (pricing errors and date checks)

- **Date:** 2026-12-31
- **Decision or change ID:** API standards (contract `x-domain-errors`); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 24 extension; design `docs/superpowers/specs/2026-12-31-phase1-slice25-pricing-errors-and-date-checks-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice25-pricing-errors-and-date-checks.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B (close the open items of slice 24), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes (client-visible)
- A hold or reschedule onto an interval that no price rule covers answered **500** (reproduced by a test before the fix: both returned `INTERNAL_ERROR`). It now answers 422 `NO_PRICE_FOR_INTERVAL`. `pricing.ErrCurrencyMismatch` answers 422 `PRICE_CURRENCY_MISMATCH` and `pricing.ErrInvalidInterval` 400 `INVALID_INTERVAL` (both reached only by a direct test; no route fixture makes them happen). A refused request leaves no hold, booking, history or occupancy behind.
- A price overlap (two rules of equal specificity over one minute) stays a 500 with the generic body; nothing of the rules is in it.
- **Contract change:** `availability.ErrInvalidDate` and `report.ErrInvalidDate` change from 400 `INVALID_REQUEST` to 422 `VALIDATION_FAILED`, which is what the routes always answered (one field error `date`). This is the one deliberate exception to "the contract table is the authority" of slice 24: an invalid query value is the same class as an invalid body field, which answers 422 everywhere.
- Table rows for the five errors; the test's list of errors not served by the table lost those five entries; a test compares the date routes with their rows.
- Test helper `testfixture.NewPartiallyPriced`. No migration, no new route, role or function.

## Why
A venue whose prices do not cover every open hour would have shown customers a server error for a slot the grid already marks as having no price.

## Impact and risk
A client that expected 400 for a bad date reads the contract change; none exists. No independent review.

## Follow-up
Enter approver name and end date; independent review of slices 14 to 25; reschedule by players.
