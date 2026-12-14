# Change record: Extend the Phase 1 entry-gate waiver to slice 9 (scheduled expiry sweeper)

- **Date:** 2026-12-21
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` items 8, 9 and 10 (scheduled jobs of ADR-007 item 6, hold expiry of ADR-014 item 8); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 8 extension records; design `docs/superpowers/specs/2026-12-21-phase1-slice9-expiry-sweeper-design.md`; plan `docs/superpowers/plans/2026-12-21-phase1-slice9-expiry-sweeper.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-21: asked for the next slice, chose "expiry sweeper", chose the `scheduled_jobs` approach, approved the written design including the narrow `SECURITY DEFINER` function, and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Adds migration `0016_scheduled_jobs` (a global `scheduled_jobs` table with one seed row, the function `app.orgs_with_due_holds(timestamptz)` that returns organization IDs only, and an insert grant on `booking_events` for the worker role limited to its tenant context), a job runner (`internal/platform/jobs`), the job `booking.expire_due` (`booking.Sweep`) and its wiring in `cmd/worker`. The job calls the existing `booking.ExpireDue` once per organization in that organization's tenant transaction.

Waives the unmet entry gates (approved requirements, DR-04, DR-54) **only** for that scope.

Not waived and not started: customer notification or any outbox event for an expired booking, other jobs (retention, reconciliation, outbox pruning), per-organization batch limits, job metrics and alerts, the late-payment re-claim (DR-55 part B), an audit event for the sweep (a system action recorded in `booking_events`; the REQ-021 scope is open).

## Why
`booking.ExpireDue` exists but nothing calls it, so an expired hold keeps a court looking taken until someone books the same slot. ADR-007 (accepted) places such jobs in a `scheduled_jobs` table.

## Impact
One migration, one new Go package, one new file in `booking`, a second goroutine in the worker. **Security-relevant:** the worker role gets `INSERT` on `booking_events` (own tenant context only) and `EXECUTE` on one definer function, which is the worker's only cross-tenant read and returns UUIDs only. No new dependency, no change to the API role.

## Risks and rollback
The definer-function pattern is new and needs an ADR-013 note. The system actor is unresolved until DR-04. Intervals and lease are provisional. Rollback: revert the slice branch and drop migration 0016 objects (`scheduled_jobs`, the function, the worker policy and grant).

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide who the system actor is (DR-04), the audit scope for system actions (REQ-021) and whether expiry should enqueue a notification event.
