# Change record: Extend the Phase 1 entry-gate waiver to slice 15 (organization memberships and roles)

- **Date:** 2026-12-24
- **Decision or change ID:** DR-11 (authorization model, `AUTHORIZATION_MATRIX.md`, approved baseline); REQ-001 T1-AC-002, 003, 004, 077 at service level; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 14 extension records; design `docs/superpowers/specs/2026-12-24-phase1-slice15-org-memberships-design.md`; plan `docs/superpowers/plans/2026-12-24-phase1-slice15-org-memberships.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-24: asked for the next slice, chose organization roles only, approved the written design and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Adds migration `0019_memberships.sql` (tenant table with row-level security; users may also read their own rows so the organization lookup can run before any organization is known) and package `internal/membership`: grant and revoke with role rules (owner any role; manager staff on own venues only; staff nothing; no self-grant; last active owner protected), `Can` (venue-function check), `ActiveOrganizations` and `TenantContextFor` (the bridge from an authenticated user to `app.org_ids`). Two audit actions, `membership.grant` and `membership.revoke`, join `audit.Covered`. The function catalogue is the `[PROPOSED]` list of the matrix.

Waives the unmet entry gates only for this scope. Not waived and not started: HTTP, MFA and step-up, platform roles, two-person approval and elevation, invitations, creation of organizations and of the first owner, audit of denied attempts, expiry stamping.

## Why
Slice 14 knows who is calling; nothing said what they may touch, and `app.org_ids` was set by nothing.

## Impact
One migration (one table, policies, grants), one Go package, tests, documentation. No new dependency, database role or external service. Privilege-sensitive code with **no independent review**.

## Risks and rollback
A wrong rule would let someone escalate or cross a tenant; the tests cover the known cases and RLS backs the tenant boundary, but a reviewer should read `grant.go` and the policies. Rollback: revert the branch; the migration is forward-only, so after it is applied a new migration would drop the table.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Denied-attempt security audit (T1-AC-003), expiry stamping, MFA enforcement (T1-AC-076), platform roles and invitations, HTTP, a first-owner path with organization creation, moving existing tables to `Can`.
- **Extension 16 (2026-12-24):** this record.
