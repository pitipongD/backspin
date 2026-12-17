# Phase 1 slice 44 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice44-create-organization`, **stacked on `phase1-slice42-blackout-overlap`** (pull request 47; none of the stack is merged); its pull request targets the slice 42 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-44-waiver-extension.md` (Extension 44). Design and plan under `docs/superpowers/`. **Privilege-sensitive code (a definer function that writes `organizations`); no independent review.**

## What was built
- Migration 0028: `app.create_organization(...)` (see the change record). Direct INSERT on `organizations` stays refused.
- `membership.CreateOrganization`, `membership.ErrTooManyOrganizations`, `audit.OrganizationCreate` (covered action, one event per creation).
- `POST /api/v1/organizations`, contract operation `createOrganization`, domain error `ORGANIZATION_LIMIT_REACHED` (409).
- Tests (634 Go tests in the full run): SQL `create_organization_test.sql` (direct insert refused, one org and exactly one owner, blank/unknown/disabled refused, limit, EXECUTE only for the runtime role); six in `internal/membership`; seven route tests (owner and next request sees it, replay, body naming a user/organization/role refused, bad names 422, limit 409, two simultaneous creations at the limit make exactly one more, no token or no key); the audit coverage test gained the exerciser `organizationFlow` and a tenant condition for this one action (its event belongs to the organization it made).

## Verified by actual runs
See the gate lines in `PHASE_1_GATE_STATUS.md`. Controls (each restored; the function by re-running its definition and comparing the definition hash before and after): advisory lock removed (the simultaneous-creation test failed 5 of 5 runs); limit check removed (the limit tests failed, in the SQL-backed service test and the route tests); context widening removed (eight tests failed, including both audit cases).

## Limits, stated plainly
1. **Spoofable parameter:** the function trusts the user id it is given.
2. **Owner role:** it works only while the function owner bypasses row-level security. Production owner role is undecided (ADR-015).
3. No approval, verification, invitation, edit, suspension or MFA step; a new owner has no venue yet (the venue route is slice 30, not merged).
4. Limit of five owned organizations is provisional; unknown or disabled user with a still-valid token would reach `ErrInvalid`, which has no domain mapping and answers 500 (not reachable in tests).
5. Not tested against a RLS-bound owner role, nor on a scratch database with the INSERT grant added.
6. Self-review only.

## Decisions that can force rework
Production owner role of definer functions; whether creation needs platform approval (DR-23); the limit.
