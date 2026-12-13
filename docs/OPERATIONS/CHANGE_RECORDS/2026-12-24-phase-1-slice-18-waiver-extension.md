# Change record: Extend the Phase 1 entry-gate waiver to slice 18 (staff routes behind the function guard)

- **Date:** 2026-12-24
- **Decision or change ID:** DR-11 (authorization matrix), `API_CONTRACT_STANDARDS.md` (base path `/api/v1`); REQ-001 T1-AC-002, 003; extends `2026-11-30-phase-1-entry-gates-waiver.md`; design `docs/superpowers/specs/2026-12-24-phase1-slice18-staff-routes-design.md`; plan `docs/superpowers/plans/2026-12-24-phase1-slice18-staff-routes.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-24: asked for the next slice, chose staff routes first, approved the written design and chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Seven staff routes in `internal/platform/httpapi` (court availability, daily venue report, slip verify and reject, check-in, complete, no-show), each behind `Authenticator` and a resource-scoped guard (`RequireFunctionFor`) with resolvers for court, venue, booking and payment. Error codes 409 and 422 join the envelope. The slice 17 routes and these move to the standard base path `/api/v1` (slice 17 had used `/v1`, which contradicted `API_CONTRACT_STANDARDS.md`). The draft OpenAPI contract marks the seven staff operations and the auth operations as implemented and gains the auth paths; its tests now serve the app with auth enabled. No migration, dependency, database role or service.

Not waived and not started: player routes (the permission model cannot let a player write to an organization's tables; a decision is pending), refunds, venue and court CRUD, an idempotency-key store, pagination, MFA.

## Why
The guard of slice 17 had no route; staff need an API for slips, check-in and reports.

## Impact and risk
First business routes over HTTP. A wrong scope resolver or function mapping would let the wrong staff act; the tests cover the known cases. Slip verification and rejection use `bookings.manage` because the proposed catalogue has no payment-write function. `Idempotency-Key` is required but not stored. No independent review.

## Follow-up
Enter approver name and end date; decide a dedicated `payments.verify` function; store idempotency keys; player routes (RLS design decision); independent review of slices 14, 15, 17 and 18.
- **Extension 19 (2026-12-24):** this record.
