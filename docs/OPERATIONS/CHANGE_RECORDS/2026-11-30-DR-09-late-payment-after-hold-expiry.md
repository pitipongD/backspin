# Change record: Late payment after hold expiry

- **Date:** 2026-11-30
- **Decision or change ID:** DR-09
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner answers in a facilitated chat session on 2026-11-30 (`docs/OPERATIONS/WORKSHOP_DR-07-08-09-10-25.md`). No venue, finance, support or engineering participant took part and no pre-work evidence was collected. The approver's name is not recorded in the repository and must be entered before this record is final.
- **Requested by:** Product owner
- **Status of this record:** Draft, written from the chat session.

## What changes
Decided: **option A.** When a verified payment arrives after the hold expired, the confirmation is re-validated: it confirms only if the court interval is still free; otherwise the payment is refunded automatically through the approved refund path. The **platform bears the provider fee** on that refund. The automatic refund is **pre-approved by policy**, to be confirmed against the approval thresholds in DR-16. Holds are never extended (BR-004).

## Why
Unblocks the booking, pricing and payment slice (Phase 1 items 6 to 9; Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
BR-004, REQ-005 (T1-AC-092, OD-2), REQ-007 (T1-AC-137); ADR-014 needs a re-claim step (DR-55).

## Risks and rollback
The provider-fee treatment may have legal or contractual consequences (DR-13); pre-approval depends on DR-16; ADR-014 currently rejects confirmation once the hold expired.

## Follow-up
Resolve DR-55 (re-claim step), confirm pre-approval with DR-16, confirm fee treatment with finance and the provider contract.
