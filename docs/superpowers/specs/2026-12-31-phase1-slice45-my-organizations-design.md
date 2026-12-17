# Phase 1 slice 45 (Troops): list my organizations (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice45-my-organizations`, cut from `phase1-slice44-create-organization` (the chain tip; its pull request would target that branch). Requirements: T1-REQ-002, AUTHORIZATION_MATRIX section 5; T1-AC-066.

## Why
After slice 44 a user can create an organization, but `GET /api/v1/me` returns only organization ids. A client cannot show a name or tell which role the person holds, so it cannot offer "switch organization" or know whether to show owner, manager or staff screens. The membership services (grant, revoke) also have no routes yet; any route that names an organization needs this list first.

## What a person gets (target)
A signed-in user sends `GET /api/v1/me/organizations` and receives, for each organization where they hold an active, unexpired membership: `id`, `legal_name`, `display_name`, and `roles` (the distinct roles they hold there, sorted: owner, manager, staff). A user with no memberships gets an empty list with 200.

## Goals
- One read-only route; the answer is exactly the organizations the authenticated user is already allowed to see.
- Same membership rule as authorization (active, not revoked, not expired), so the list never disagrees with what the API allows.
- Nothing about other members or other organizations is exposed.

## Non-goals and anti-goals
- No member lists, invitations, grants or revokes (next slices); no editing of organizations; no venue list inside the answer.
- No pagination in this slice (a user's own organizations are capped at a handful by slice 44's limit of five owned; a user can still be staff elsewhere, so the size is small but not bounded by code). Provisional: a hard cap of 100 rows, noted in the contract.
- Anti-goal: widening any grant or policy, or reading `organizations` without the tenant context.

## Constraints
- **No migration, role, grant, dependency or new service.** Existing policy `organizations_select` (id in the actor's active organizations) already limits what a tenant transaction can read.
- Tests first and watched red; `bash scripts/check.sh` exit 0.
- Contract change: new operation `listMyOrganizations`; routes and contract must agree (contract test).
- GET, so no `Idempotency-Key`.

## Approaches
- **A. Query in the tenant transaction (recommended).** The authenticator already puts the user's active organization ids into the tenant context. The route reads `organizations` (row-level security limits it to those ids) joined to the user's own active memberships to get roles, in one query.
- **B. Extend `GET /me`** with names and roles. Fewer routes, but it changes an existing answer every client reads and makes the cheapest, most-called route heavier. Rejected.
- **C. Only ids, names looked up one by one.** More round trips and no roles. Rejected.

I recommend **A**.

## Design (A)
- `membership.MyOrganizations(ctx, tx, userID, now) ([]MyOrganization, error)` with `MyOrganization{ID, LegalName, DisplayName string; Roles []string}`: one query joining `memberships` (user = caller, status active, not expired by `now`, same rule as `ActiveOrganizations`) to `organizations`, grouped by organization, roles aggregated and sorted, ordered by display name then id, limit 100.
- Route `GET /api/v1/me/organizations`, `Authenticator`, tenant transaction as for other reads. Answer `{"organizations": [...]}`; never null.
- Contract operation `listMyOrganizations`; no new error code.
- Tests: user with two organizations and different roles; a user holding two roles in one organization gets both once; revoked and expired memberships are absent; another user's organization never appears; empty list is `[]`; 401 without a token; the answer after slice 44 creation contains the new organization with role owner; ordering is stable.

## Left to the builder
Exact SQL, the contract schema wording, and the handoff and change record text.

## Three points to approve
1. **No migration**; only a route, one query function and a contract operation (Extension 45).
2. **Answer shape:** `id`, `legal_name`, `display_name`, `roles` only; no member counts, no venues; ordered by display name; provisional cap of 100.
3. **Scope stops at reading**: no member list, grant, revoke or invitation in this slice, and no change to `GET /me`. Stacked on slice 44; self-review only, stated honestly.
