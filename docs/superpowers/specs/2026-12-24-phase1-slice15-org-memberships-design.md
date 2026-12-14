# Design: Phase 1 slice 15 (Troops) — organization memberships and roles, and the tenant context they feed

Status: **Draft for approval** (2026-12-24). Branch from the tip of `phase1-slice14-identity-core` (PRs 10 to 15 are unmerged). Scope chosen by the owner: **organization roles only** (owner, manager, staff). Platform roles, two-person approval, elevation and MFA enforcement are out.

## Intent and why
Slice 14 knows who is calling; nothing says what they may touch. `app.org_ids`, the value every row-level-security policy depends on, is still set by nobody. This slice adds memberships (who holds which role in which organization and venue), the rules for granting and revoking them, an authorization check for venue functions, and the bridge from an authenticated user to a tenant context. It follows `AUTHORIZATION_MATRIX.md` (approved baseline, DR-11) and REQ-001 T1-AC-002, 003, 004, 077.

## Goals (service level; new package `internal/membership`, migration `0019_memberships.sql`)
- **Table `memberships`** (tenant table with RLS, ADR-013): user, organization, role (`owner`, `manager`, `staff`), venue (null for owner, required for manager and staff, same organization), functions (staff only, from the ten in the matrix: `bookings.view`, `bookings.manage`, `checkin`, `courts.manage`, `hours.manage`, `blackouts.manage`, `pricing.manage`, `staff.manage`, `finance.view`, `reports.view`), status, granted by and at, optional expiry, revoked by and at. One active row per user, organization, role and venue.
- **Grant and revoke** with the actor's authority checked in the service: an owner may grant any organization role in the organization; a manager may grant or revoke `staff` on their own venues only; staff may grant nothing. Nobody may grant a role above their own, outside their own venues, or functions that are not in the catalogue. The last active owner of an organization cannot be revoked. Every grant and revoke writes an audit event (actor, target membership, scope, reason, time; T1-AC-004) in the same transaction, through the existing `audit` package with new covered actions `membership.grant` and `membership.revoke`.
- **`Can(actor, organization, venue, function, now)`**: owner of the organization: all functions on all its venues; manager of the venue: all functions on that venue; staff of the venue: only the functions granted; anyone else, and anything revoked or expired: false. A grant for one venue never authorizes another.
- **`ActiveOrganizations(user, now)`** and **`TenantContextFor(pool, user, now)`**: the organization IDs of the user's active, unexpired memberships (user must be active), returned as a `database.TenantContext`, so a request can go `identity.Authenticate` then `membership.TenantContextFor` then `Pool.WithTenantTx`. The lookup runs before any organization is known, so the RLS policy on `memberships` also lets a user read their own rows (`user_id = app.current_user_id()`) in addition to the usual organization rule.
- **Immediate effect** (T1-AC-077): revocation and expiry apply on the next call because nothing is cached.
- Tests prove tenant isolation (a manager of organization A cannot read, grant or revoke anything in B), privilege escalation is refused, venue scoping holds, and RLS itself (not only the service) hides other tenants' memberships.

## Non-goals
HTTP; MFA and step-up (T1-AC-076); platform roles (OPS, SUP, FIN, ADM), two-person approval and elevation; tournament organizer and player-level roles; invitations and accepting them; creating organizations or the first owner (no runtime path exists: tests and operators insert the first owner with the database owner connection); audit of **denied** attempts (T1-AC-003 asks for a security audit of cross-tenant attempts; this slice only denies); the expiry audit event and a worker job to stamp expired rows (expiry already denies on the next call); moving existing tables to use `Can`; listing and search endpoints.

## Anti-goals
- A role escalation: a manager creating an owner, a manager granting staff on another venue, staff granting anything, a user granting themselves a role.
- A revoked, expired or other-venue grant still authorizing.
- An organization left with no active owner.
- A user seeing another organization's memberships, or the policy reading as "all rows" when the context is empty.
- A grant with no audit event, or an audit event without the grant (same transaction).

## Constraints
No new dependency, no new database role, no external service. The runtime role gets only the privileges it needs on `memberships` (SELECT, INSERT, UPDATE on `status`, `revoked_at`, `revoked_by`). The worker role gets SELECT under the same policy. Provisional: the function catalogue is marked `[PROPOSED]` in the matrix, so it lives in one Go list and one SQL check and is easy to change through a change record.

## Approaches
A. **New `membership` package over a tenant table, authorization check in Go, RLS as defence in depth (chosen).** Matches ADR-013 and how every other tenant slice works.
B. Put memberships into `internal/identity`. Rejected: identity is platform scope without RLS; memberships belong to tenants and need RLS.
C. Encode grants in the session or token. Rejected by the owner's DR-04 answer (grants come from the database on every request).

## Facts found
- `AUTHORIZATION_MATRIX.md`: OWN holds all functions for the organization, MGR all for their venue, STF only granted functions; one person may hold several roles; evaluation uses the grant matching the resource scope. Approved as baseline 2026-11-30; the function list is `[PROPOSED]`.
- `database.TenantContext{UserID, OrgIDs}` already sets `app.user_id` and `app.org_ids`; `app.current_user_id()` exists.
- `audit.Record` writes tenant-scoped, append-only events and `audit.Covered` drives a coverage test (T1-AC-274) that every covered action must satisfy.
- `venues` must be checked for a `(id, organization_id)` unique key so a membership cannot point at another organization's venue; if it is missing, this migration adds it.

## Tests (written first; named negative control for each safety property)
Grant and revoke by role (allowed and refused cases above, including escalation, other venue, self grant, unknown function, last owner); `Can` for owner, manager, staff with and without the function, revoked, expired, other venue, other organization, disabled user; `TenantContextFor` returns exactly the active organizations and none for a user with no membership; RLS: with the application role and a foreign context a select returns no rows, and the own-rows rule exposes only the user's own; audit coverage entries for both actions pass the existing coverage test; grant and audit roll back together. Negative controls: drop the venue check in `Can` (other-venue test fails), allow a manager to grant `manager` (escalation test fails), remove the last-owner guard, remove the expiry filter, remove the own-rows RLS rule (context lookup test fails), remove the organization condition from the select policy (isolation test fails).

## Left to the builder
Column names, the exact error set (generic `ErrForbidden`, `ErrNotFound`, `ErrInvalid`), whether staff function lists are stored as an array or a join table (array is simplest), the order of checks so errors reveal nothing across tenants.

## Open points for the handoff
No denial audit (T1-AC-003 partly met); no expiry stamping; the function catalogue is a proposal; the first owner has no runtime path; no independent review of this security-relevant slice.
