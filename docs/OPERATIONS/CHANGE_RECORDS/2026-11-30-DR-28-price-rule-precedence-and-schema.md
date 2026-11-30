# Change record: Price-rule precedence and typed versioned schema

- **Date:** 2026-11-30
- **Decision or change ID:** DR-28, REQ-006, BR-005
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: the most specific price rule wins (a court rule over a venue rule; an explicit date range over a weekly pattern). Overlapping rules with equal specificity are rejected when the rule set is published. Price-rule and policy definitions use a typed, versioned schema.

Not decided: the schema itself (still to be written); rounding mode and remainder owner (DR-07); quote validity (DR-08).

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
REQ-006, BR-005, `DATABASE_DESIGN.md` §6, quote calculation and tests (property-based money tests).

## Risks and rollback
A schema not yet written means price rules cannot be built until it exists. Publish-time overlap rejection must be tested.

## Follow-up
Write the typed schema; decide DR-07 and DR-08 at the product workshop.
