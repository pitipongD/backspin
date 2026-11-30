# Change record: Launch scope of booking variants: staff-entered bookings in, others out

- **Date:** 2026-11-30
- **Decision or change ID:** DR-10
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner answers in a facilitated chat session on 2026-11-30 (`docs/OPERATIONS/WORKSHOP_DR-07-08-09-10-25.md`). No venue, finance, support or engineering participant took part and no pre-work evidence was collected. The approver's name is not recorded in the repository and must be entered before this record is final.
- **Requested by:** Product owner
- **Status of this record:** Draft, written from the chat session.

## What changes
Decided: **in launch scope:** bookings entered by venue staff on behalf of players (walk-in, cash, pay-later and comped). **Out of launch scope:** recurring bookings, split payment among participants and a court waitlist (the schema must not preclude them).

This differs from the register's drafting recommendation (everything out unless a venue shows a launch blocker); no venue evidence was collected.

## Why
Unblocks the booking, pricing and payment slice (Phase 1 items 6 to 9; Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
BR-004 (the pay-later/comped clause now applies), REQ-005 scope (OD-4, new OD-8), authorization matrix (create-on-behalf row), TRACEABILITY G-02 and G-04, Phase 1 item 8.

## Risks and rollback
The policy that lets such bookings confirm without a provider payment does not exist yet (who may enter or comp, pay-later deadline, how cash is recorded in the ledger, limits, approval, audit); until it is written they cannot confirm. Cash outside the provider touches the ledger and settlement design (DR-13, DR-14).

## Follow-up
Write the staff-entered booking policy and acceptance criteria (REQ-005 OD-8), update the matrix, and confirm with venues that walk-in and cash are the real need.
