# Change record: Operating parameters: approach decided, values not set

- **Date:** 2026-11-30
- **Decision or change ID:** DR-25
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner answers in a facilitated chat session on 2026-11-30 (`docs/OPERATIONS/WORKSHOP_DR-07-08-09-10-25.md`). No venue, finance, support or engineering participant took part and no pre-work evidence was collected. The approver's name is not recorded in the repository and must be entered before this record is final.
- **Requested by:** Product owner
- **Status of this record:** Draft, written from the chat session.

## What changes
Decided (approach only; **no numeric value was set**):
- **Hold duration:** one platform-wide value that venues cannot override, set after DR-13. Rule: hold duration is at least the payment provider's payment window plus a margin. A provisional value may be used with the mock adapter only.
- **Active holds per user:** a cap exists; its number is to be set later.
- **Booking horizon, slot increments and durations, turnover buffer:** platform defaults, and venues may override within platform-set limits. Values are to come from venue data.
- **Check-in window and no-show:** as BR-007 (no-show only after the check-in window closes); values to be set later.
- **Reschedule:** deferred to a later release; at launch a player cancels and rebooks (REQ-005 OD-6).

## Why
Unblocks the booking, pricing and payment slice (Phase 1 items 6 to 9; Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
BR-003, BR-004, BR-007 and the CONFIGURABLE register in `BUSINESS_RULES.md`; REQ-003, REQ-005 (OD-3, OD-6); G-02, G-03.

## Risks and rollback
Without values nothing can be configured or tested end to end; venue evidence was not collected, so defaults may not fit real venues. Hold duration depends on DR-13.

## Follow-up
Collect venue evidence (pre-work in the workshop brief), set values and owners, and re-record them in the CONFIGURABLE register.
