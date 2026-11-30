# Change record: Venue status set and re-review triggers

- **Date:** 2026-11-30
- **Decision or change ID:** DR-12, REQ-002
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: venue statuses are `draft`, `pending_review`, `approved`, `published`, `rejected`, `suspended`, `unpublished`, `archived`. Changes to legal name, address, timezone or ownership require re-review.

The allowed-transition table in REQ-002 is a proposal and still needs approval.

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
REQ-002, BR-002, `DATABASE_DESIGN.md` §4, UX screen inventory (Venues & Courts), admin venue review.

## Risks and rollback
Behaviour of a published venue while re-review is pending is undecided (DR-56). Effect of suspension on confirmed bookings is undecided (REQ-002 OD-4, DR-17).

## Follow-up
Approve the transition table; resolve DR-56 and DR-17.
