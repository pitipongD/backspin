# Change record: Freeze the booking state list and single status owner

- **Date:** 2026-11-30
- **Decision or change ID:** DR-05, BR-004
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: booking states are `draft`, `held`, `awaiting_payment`, `confirmed`, `checked_in`, `completed`, plus `expired`, `cancelled`, `rejected`, `no_show`, `disputed`. Blocking states (reserve the court interval): `held`, `awaiting_payment`, `confirmed`, `checked_in`; all others release it. The booking owns its status; hold expiry is an attribute of the occupancy row, not a second status.

Changes to this list need a change record.

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
BR-004, REQ-005 (state machine and draft transition table), `DATABASE_DESIGN.md` §5, ADR-014, UX screen inventory (Booking Detail states). The allowed-transition table in REQ-005 is a proposal and still needs approval.

## Risks and rollback
Adding or renaming a state later touches schema, API, notifications and tests. `disputed` and `completed` do not have agreed occupancy behaviour (DR-53).

## Follow-up
Approve the transition table; resolve DR-53.
