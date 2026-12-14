# Change record: Extend the Phase 1 entry-gate waiver to slice 12 (daily venue report)

- **Date:** 2026-12-24
- **Decision or change ID:** TJ-AC-23 (figures reproducible from ledger entries), the Troops daily sheet (`TROOPS-JOURNEY-ADAPTATION.md`); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 11 extension records; design `docs/superpowers/specs/2026-12-24-phase1-slice12-daily-report-design.md`; plan `docs/superpowers/plans/2026-12-24-phase1-slice12-daily-report.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-24: asked for the next slice, chose the daily report, chose two sections counted on their own days (money by posting day, bookings by play day), chose live SQL, approved the written design and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Adds the read-only package `internal/report`: `Day(ctx, tx, venueID, date)` returns, in the venue time zone, (1) money: per currency the receipts, refunds (split by refund kind) and net of the `bank_received` ledger account for transactions posted that day; (2) bookings: count per status for bookings that start that day, and the booked value of those that stand; (3) what is open now: open payment exceptions and refunds that are requested or approved. One draft contract operation `GET /venues/{id}/reports/daily` and its error mapping.

The figures are cash movements and booked value, **not revenue**: DR-13 and DR-14 have not defined it, and the ledger account types are provisional.

Waives the unmet entry gates (approved requirements, DR-04) **only** for that scope. Not waived and not started: any HTTP handler, authorization, per-court or per-coach splits, date ranges, export, period closing and corrections (TJ-AC-24), snapshots, the coach settlement report (TJ-R9).

## Why
Troops keeps a daily sheet of money in, money out and who played. The platform holds the data but could not answer what happened at a venue on a date.

## Impact
One new Go package, one contract operation and its tests, documentation. No migration, no new dependency, no new privilege, no change to existing behaviour. The read runs in the venue owner's tenant transaction.

## Risks and rollback
A figure labelled wrongly could be read as revenue; the package comment, the contract text and the handoff say it is not. Rollback: revert the slice branch.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide revenue and ledger accounts with Finance (DR-13, DR-14) before any figure is called income.
- Period closing and corrections; authorization of who may read the report (DR-04).
- **Extension 13 (2026-12-24):** this record.
