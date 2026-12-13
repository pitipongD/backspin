# Change record: Extend the Phase 1 entry-gate waiver to slice 8 (OpenAPI contract draft)

- **Date:** 2026-12-20
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` item 12; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 7 extension records; plan `docs/superpowers/plans/2026-12-20-phase1-slice8-openapi-contract.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-20: asked for the next slice, chose "OpenAPI contract", then approved the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Adds a draft OpenAPI 3.1 contract (`contracts/openapi/openapi-v1.json`) for the booking lifecycle built in slices 2 to 5 (hold, slip payment, verification, cancellation, reschedule, check-in, completion, no-show, refunds) and the two probes, with tests that keep it consistent with the code: the error envelope, the booking status set, the served probe routes, and an HTTP mapping for every domain error the services return.

The endpoint map in `docs/API/API_CONTRACT_STANDARDS.md` is itself an "initial proposal"; the contract is a proposal for the API review, not its outcome.

Waives the unmet entry gates (approved requirements, DR-04, API review) **only** for that scope.

Not waived and not started: any HTTP handler, authentication and authorization, generated client, pagination, search and availability endpoints, the webhook and admin contract files, rate limits.

## Why
Phase 1 item 12 asks for an initial OpenAPI contract; slices 2 to 7 left services with no agreed HTTP shape, and a test-guarded contract has to exist before handlers are written.

## Impact
One JSON file, one test-only Go package, one small exported function (`booking.Statuses`), documentation. No migration, no new dependency, no change in behaviour. The contract is JSON instead of the YAML named in `contracts/openapi/README.md` because parsing YAML would need a new dependency.

## Risks and rollback
Statuses, codes and paths may change at API review and when identity (DR-04) is decided. Rollback: revert the slice branch.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide YAML and a generator (which needs dependency approval), the HTTP status and code table, and whether staff and customer actions share paths.
