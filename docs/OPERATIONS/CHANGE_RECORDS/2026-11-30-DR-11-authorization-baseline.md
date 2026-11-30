# Change record: Authorization matrix baseline, MFA scope and two-person platform-role grants

- **Date:** 2026-11-30
- **Decision or change ID:** DR-11, `docs/SECURITY/AUTHORIZATION_MATRIX.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: the P0 authorization matrix is the working baseline. MFA is mandatory for all platform roles, organization owners and venue managers; other roles follow a later risk review. Granting a platform role needs approval by a second person. One login may hold several role contexts.

Not decided: the UI for switching role contexts; rows for Guardian, Referee/Scorer, Coach and Moderator. The reading that MFA is enforced at sign-in with ✔M marking extra per-action checks is a proposal (matrix §10 item 4) and needs confirmation.

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
REQ-001, REQ-022, BR-001, `SECURITY_AND_PRIVACY.md`, `AUTHORIZATION_MATRIX.md`, test generation from the matrix.

## Risks and rollback
Small teams may have the same person in several platform roles; separation-of-duties rules still apply. Stale grants are bounded by the propagation limit (DR-04).

## Follow-up
Confirm the MFA reading; add missing role rows when their requirements are written; decide who executes refunds below the approval threshold (DR-16).
