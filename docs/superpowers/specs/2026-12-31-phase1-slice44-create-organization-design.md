# Phase 1 slice 44 (Troops): create an organization and become its first owner (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice44-create-organization`, cut from `phase1-slice42-blackout-overlap` (the chain tip, which has migrations to 0027; its pull request would target that branch, PR 47). Requirements: T1-REQ-002 (onboarding: "create organization", any verified user becomes owner), authorization matrix section 5 ("Create organization": a signed-in player, becomes OWN), ADR-013.

## Why
Today **no code can create an organization**. `0002_organizations.sql` says so on purpose ("the runtime role gets no INSERT policy yet"; `backspin_app` has SELECT and UPDATE only), and `membership.GrantMembership` needs an existing owner as the actor. Slice 30 lets "an owner create a venue", but nobody can become an owner except through the test fixtures or a hand-run SQL statement. The Troops pilot cannot onboard a venue operator through the API.

## What a person gets (target)
A signed-in user sends `POST /api/v1/organizations` with a legal name and a display name and an `Idempotency-Key`. They get 201 with the new organization's id, names and their role (`owner`), and from then on their tokens can list and act on that organization (the tenant context is derived from memberships, so the next request already sees it). Everything happens in one transaction: the organization row, the owner membership, and two audit events (`organization.create`, `membership.grant`). Nothing partial is ever visible.

## Goals
- One route and one controlled write path; no other way to insert into `organizations`.
- The creator becomes the first and only owner; the organization is never taken from, or influenced by, any other id in the body (T1-AC-066).
- Replay of the first answer through the existing idempotency wrapper (a retry never makes a second organization).
- A bound on abuse: a user may own at most N organizations (provisional N, a configuration value), refused with 409/422 beyond it.

## Non-goals and anti-goals
- No verification documents, KYC, review flow or platform-admin approval (DR-23 open; the matrix says creation is open to any verified user, and venues are reviewed before they publish, not organizations).
- No editing, suspending or deleting an organization; no invitation of other people; no MFA, platform roles or recovery.
- Anti-goal: granting the table a broad INSERT right that any future bug could use to create organizations without an owner; and an organization that exists with no active owner (the "last owner" rule must hold from the first row).
- No change to venue routes (slice 30, not merged) or any other slice.

## Constraints
- **A new migration (0028) and a database-function or grant change are needed. CLAUDE.md requires approval first; this document asks for it.** No new role, dependency or external service.
- Go and SQL tests first and watched red; the new RLS surface is added to the completeness lists in `rls_customer_test.sql` and `rls_customer_actor_test.sql` if a new table were added (none is); an `organizations` SQL test covers the new path and a negative control. The contract (`x-domain-errors`, a new operation) and the audit coverage test (T1-AC-274) are updated in the same slice. A migration changed after being applied locally is refused by its checksum.
- `bash scripts/check.sh` exit 0 on a branch that has all migrations (this one does).

## Approaches
- **A. A `SECURITY DEFINER` function `app.create_organization(user_id, legal_name, display_name, max_owned)` (recommended).** One function, owned by the migration role, with `search_path` pinned (the pattern 0016 already uses): it inserts the organization and the owner membership atomically, refuses a user over the limit, and returns the ids; `EXECUTE` is granted to `backspin_app` only and **no INSERT is granted on `organizations`**. The Go service calls it and then writes the two audit events in the same transaction. Trade-off: logic in SQL (about 25 lines), and the function must itself be tested as a security surface (it takes the user id as a parameter, so the Go layer must pass the authenticated user, never a body value; the SQL test calls it as the app role with a spoofed id and shows what is and is not prevented).
- **B. Narrow INSERT policies.** Give `backspin_app` INSERT on `organizations` with a policy that allows a row only when the same transaction has set a "creating" setting, and a matching exception in the memberships insert policy for the first owner. Trade-off: the policy depends on a session setting the app sets itself, which is weaker than A (any bug that sets it can create organizations), and two tables' policies change.
- **C. Platform-admin-only creation, by a separate tool or script.** No API. Trade-off: contradicts the requirement and the matrix (any verified user), and does not unblock onboarding through the product.

I recommend **A**: the privilege is one function, the table keeps no INSERT right, and the shape (atomic org plus first owner, limit) cannot be bypassed by a caller who only has the app role.

## Design (A)
- Migration `0028_create_organization.sql`: `app.create_organization(...) RETURNS TABLE(organization_id uuid, membership_id uuid)` as `SECURITY DEFINER`, `SET search_path = pg_catalog, public`, checks: names non-blank (as the table's CHECK), the user exists and is not deactivated, the count of the user's active owner memberships is below `max_owned`; inserts the organization and an active `owner` membership (no venue, no expiry). `REVOKE ALL` from public; `GRANT EXECUTE` to `backspin_app`. A rollback comment is not possible (forward-only), noted in the file.
- `membership.CreateOrganization(ctx, tx, userID, legalName, displayName, now) (Created, error)`: trims and validates, calls the function, records the audit events `organization.create` and `membership.grant` (the second with the system reason "first owner of a new organization"), in the same transaction; errors: `ErrInvalid` (names), `ErrTooManyOrganizations` (new).
- Route `POST /api/v1/organizations`, any authenticated user, wrapped for replay; body `{legal_name, display_name}` (strict JSON, lengths 1 to 200); the actor is always the authenticated user; 201 `{id, legal_name, display_name, role: "owner"}`; the tenant context is not needed to call it (no organization exists yet), so it runs outside a tenant transaction.
- Errors: 422 validation; 409 `ORGANIZATION_LIMIT_REACHED` (new domain code, table and contract rows); 401 unauthenticated.
- Tests: SQL (as `backspin_app`: direct INSERT on `organizations` is refused; the function works; it refuses a blank name and the limit; the owner membership exists and is active; a second call by another user makes a second organization with its own owner; negative control: the same calls without the function fail); Go service (atomicity: a failure after the organization insert leaves nothing; audit events present, actor is the user); route tests (201, replay of the first answer, 401, strict JSON, other user's id in the body ignored or refused, limit 409, the new owner can immediately list the organization and create a venue only if slice 30 were present, so that last step is not tested here); the contract and audit-coverage tests.

## Open numbers and calls I make
- **N (organizations one user may own): 5**, a provisional configuration value, the owner's to change. I picked it only to have a bound.
- Names: legal name and display name each 1 to 200 characters after trimming.
- Left to the builder: error wording, test names, the exact function signature.

## Questions for approval
1. May this slice add migration 0028 with the `SECURITY DEFINER` function and **no INSERT grant on `organizations`** (approach A), stacked on slice 42 (its pull request would target the slice 42 branch), and with the usual waiver extension (Extension 44, a contract change, a new migration)?
2. Is "any signed-in user may create an organization and becomes its owner, at most five owned (provisional)" the right rule for the pilot, with no platform approval step and no verification documents (DR-23 stays open)?
3. Do you accept that this is privilege-sensitive code with no independent review, and that the slice stops at creation (no invitations, editing, suspension or MFA)?
