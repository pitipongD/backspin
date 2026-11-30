# Change record: Quote validity: honour unexpired quotes

- **Date:** 2026-11-30
- **Decision or change ID:** DR-08
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner answers in a facilitated chat session on 2026-11-30 (`docs/OPERATIONS/WORKSHOP_DR-07-08-09-10-25.md`). No venue, finance, support or engineering participant took part and no pre-work evidence was collected. The approver's name is not recorded in the repository and must be entered before this record is final.
- **Requested by:** Product owner
- **Status of this record:** Draft, written from the chat session.

## What changes
Decided: **option A.** An unexpired quote is honoured exactly as issued. After expiry, or when any input changes, a new quote is issued and the user must accept it before payment. A venue price change alone does not invalidate an unexpired quote. A quote's lifetime is bound to the hold duration and is never longer (so it is configured through DR-25, not separately).

## Why
Unblocks the booking, pricing and payment slice (Phase 1 items 6 to 9; Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
BR-005 (reworded), REQ-006 T1-AC-022 (reworded), OD-1.

## Risks and rollback
A venue price change can leave a player paying the older, lower or higher price until the quote expires; a longer-than-hold quote is not allowed.

## Follow-up
Confirm the lifetime value with DR-25; add a test for the unexpired and expired cases.
