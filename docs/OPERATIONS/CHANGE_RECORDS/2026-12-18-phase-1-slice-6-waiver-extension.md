# Change record: Extend the Phase 1 entry-gate waiver to slice 6 (audit events)

- **Date:** 2026-12-18
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates and exit criterion "Audit entries exist for privileged and financial actions"; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 5 extension records; plan `docs/superpowers/plans/2026-12-18-phase1-slice6-audit-events.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-18: asked for the next slice, chose "audit log", then approved the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Builds an append-only audit store (T1-REQ-021) and records one audit event, in the same transaction, for each privileged and financial action built in slices 1 to 5: slip verification and rejection, booking cancellation, refund request, approval, rejection and completion, reschedule, check-in, completion, no-show, and publication of cancellation policies and price rules. A failed audit write fails the action.

REQ-021 is still a draft and its covered-action list is `[PROPOSED]`; the list built here is a proposal for that review, not its outcome.

Waives the unmet entry gates (approved P0 requirements, DR-04, DR-24 and others) **only** for that scope.

Not waived and not started: identity (DR-04), so the recorded actor is an unchecked identifier; tenant-visible audit scope (DR-24, OD-5); hash chaining or external storage (OD-4); platform-wide read; audit export; failed-attempt and cross-tenant-probe events; role and grant changes; support elevation; data-subject requests, consents, retention, legal holds; HTTP.

## Why
The Phase 1 exit criterion and BR-017 require audit entries for privileged and financial actions; slices 3 to 5 left only a status-change log without a tamper-resistant record.

## Impact
New migration 0015 (`audit_events`, append-only by trigger and by privileges, tenant isolated), package `internal/audit`, calls added to the existing services, tests and documentation. Services that did not take a reason keep their signatures and record a fixed description instead. Local synthetic data only; no new dependencies.

## Risks and rollback
The event shape and action list may change when REQ-021 is approved; OD-4 may require a different storage design; DR-04 will change what the actor means. Rollback: revert the slice branch and rebuild the local database (`scripts/db.sh down`, remove the volume, `up`, `migrate`).

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide OD-4, OD-5/DR-24 and the audited action list; decide whether approve, complete and verify need a human reason field.
