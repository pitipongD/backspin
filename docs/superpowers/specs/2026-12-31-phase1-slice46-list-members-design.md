# Phase 1 slice 46 (Troops): list the members of an organization (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice46-list-members`, cut from `phase1-slice45-my-organizations` (the chain tip; its pull request would target that branch). Requirements: T1-REQ-002, AUTHORIZATION_MATRIX section 5 (row "Invite or revoke venue staff"), T1-AC-004, T1-AC-066.

## Why
After slices 44 and 45 a person can create an organization and see it, but nobody can see who belongs to it. The grant and revoke services exist (slice 15) and have no routes. A revoke route needs the member's membership id, and a grant route needs a way to know who is already there; both start from a read. This slice is that read, and nothing that writes.

## What a person gets (target)
`GET /api/v1/organizations/{organization_id}/members` returns the active, unexpired memberships the caller is allowed to see: for each `id` (membership), `user_id`, `email`, `role`, `venue_id` (empty for owners), `functions`, `expires_at` (null when none) and `granted_at`.
- **Owner** of the organization: every membership of it.
- **Manager** of a venue, and **staff holding `staff.manage`** on a venue: only memberships on those venues (the matrix row gives them staff management on their own venues only); never owners or other venues.
- Anyone else, including a member with other functions, a member of another organization and a signed-out caller: 404 for an organization they cannot see, 403 for a member without the right (as the other staff routes answer).

## Goals
- One read-only route, authorized by the existing rule (`membership.Can`-style lookup), with no new role, grant or migration.
- The answer never includes revoked or expired memberships, and never anything outside the caller's scope.
- An organization id in the path that the caller does not belong to is indistinguishable from a missing one (no confirming that an organization exists).

## Non-goals and anti-goals
- No grant, revoke, invitation, edit or search-by-email; no pagination beyond a provisional cap of 200 rows; no history of past members.
- Anti-goal: letting the list become a way to look up whether an email has an account. The caller only sees people already in their own scope.

## Constraints
- **No migration, role, grant, dependency or new service.** The `memberships` policy already limits rows to the caller's organizations; scoping to venues is done in the query.
- Tests first and watched red; `bash scripts/check.sh` exit 0. Contract change: operation `listMembers`.
- Email is personal data (privacy rules in `docs/SECURITY`): shown only to the people above, never logged.

## Approaches
- **A. A query in the tenant transaction, scope decided in SQL (recommended).** One query joins memberships to users, with the owner/other branch decided from the caller's own active memberships in that organization.
- **B. Owner-only list.** Simplest, but contradicts the matrix row and leaves managers blind to their own staff. Rejected.
- **C. Return ids only, no email.** Safest for privacy, but an owner cannot tell who is who, so a later revoke route is unusable by a person. Rejected for email; kept as the fallback if you prefer to withhold it.

I recommend **A**.

## Design (A)
- `membership.ListMembers(ctx, tx, actorID, organizationID, now) ([]Member, error)` with `Member{ID, UserID, Email, Role, VenueID string; Functions []string; GrantedAt time.Time; ExpiresAt *time.Time}`. It returns `ErrNotFound` when the caller has no active membership in the organization, `ErrForbidden` when they have one but none that manages members, and otherwise the rows in their scope, ordered by role (owner, manager, staff), venue, then email, limit 200.
- Route `GET /api/v1/organizations/{organization_id}/members`: `Authenticator`, tenant transaction for that organization, UUID check (400/404 as the other routes), answer `{"members": [...]}`, never null.
- Contract operation `listMembers`; 403 and 404 use the shared error response; no new domain code (the existing membership errors are mapped by the route to 403 and 404).
- Tests: owner sees all; manager sees only own-venue staff, not owners or other venues; staff with `staff.manage` sees own-venue; staff without it gets 403; member of another organization gets 404; revoked and expired absent; email present; empty-scope list is `[]`; bad id is 404; 401 without a token.

## Left to the builder
Exact SQL, contract wording, change record and handoff text.

## Three points to approve
1. **No migration, role or grant**; a route, one query function and a contract operation (Extension 46).
2. **Scope and fields:** owner sees all; manager and `staff.manage` staff see only their venues' memberships; fields as listed, **including email**, cap 200 provisional; 404 for a non-member, 403 for a member without the right.
3. **Read-only scope:** no grant, revoke or invitation here; stacked on slice 45; self-review only, stated honestly.
