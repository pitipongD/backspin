# Change record: Extend the Phase 1 entry-gate waiver to slice 16 (court lock for late re-claim)

- **Date:** 2026-12-24
- **Decision or change ID:** ADR-014 (court occupancy concurrency), DR-09 (late-slip re-claim), REQ-005 T1-AC-016; extends `2026-11-30-phase-1-entry-gates-waiver.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner chose option A in chat on 2026-12-24 ("อนุมัติ A") after the options were laid out. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
`booking.Reclaim` locks the court row `FOR UPDATE` (after the booking, before occupancy rows). ADR-014 gets a note. Two tests in the payment package. No migration, dependency or new service.

## Why
Slice 13 did not fully remove a deadlock between a booking creation and a late slip verification (`TestPayment_CreateRacingLateVerifyNeverDeadlocks` failed 2 of 6 runs under `-race`).

## Impact and risk
Re-claims queue behind in-flight creations on the same court; the path is rare. A wrong lock order could introduce a new deadlock; no independent review. Rollback: revert the commit.

## Follow-up
Enter approver name and end date; independent review of slices 13 to 16; the PR 14 description still overstates slice 13.
- **Extension 17 (2026-12-24):** this record.
