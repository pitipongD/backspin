# ADR-013: Tenant isolation and PostgreSQL row-level security

- **Status:** Accepted (2026-11-30), as drafted, by the product owner via chat instruction; a named individual should be entered below for the record
- **Register entry:** `docs/ADR/ADR-0002-OPEN-DECISIONS.md`, decision DR-01
- **Owners (roles):** Architecture + Security
- **Related:** BR-001, REQ-001, REQ-002, REQ-003, REQ-013, T1-AC-003, T1-AC-059; ADR-014

## Context
_Historical: this describes the position before acceptance. `DATABASE_DESIGN.md` Draft v2 now carries `organization_id` and composite foreign keys; remaining gaps are in its schema review checklist._

The platform is multi-vendor. A venue manager of Club A must never read or write Club B's data (BR-001). Tenant context must come from authenticated membership and resource ownership, never from a client-supplied tenant ID. `SYSTEM_ARCHITECTURE.md` §9 asks for `tenant_id` on tenant-owned entities and "consider" RLS, but `DATABASE_DESIGN.md` has no tenant column on most tables (courts, bookings, and others are reachable only through joins). Some data is also owned by a person rather than a tenant (a player's bookings), and some features cross tenants (an organizer running an event on another organization's courts).

## Decision
1. **Tenant = organization.** Tournament roles are scoped to an event, with the event owned by an organizer organization. Player-owned data is scoped by `user_id`.
2. **Denormalise `organization_id`** (NOT NULL, foreign key) onto every tenant-owned table. Keep it consistent with the parent using composite foreign keys, for example `courts(venue_id, organization_id)` referencing `venues(id, organization_id)`, so a row cannot name a venue from a different organization.
3. **Primary control: service-layer authorization.** A single policy component evaluates (actor grants, action, resource) where the resource's owning organization or event is loaded server-side. Handlers never read tenant from the request body.
4. **Defense in depth: PostgreSQL RLS** on tenant-owned tables.
   - The application connects as a role that is not the table owner and has no `BYPASSRLS`. Migrations run as a separate owner role.
   - Each request transaction sets `SET LOCAL app.user_id`, `app.org_ids` (array of the organizations the actor holds active grants in) and, for elevation, `app.elevation_id`. `SET LOCAL` only, never session-level `SET`, so it is safe with transaction-mode connection pooling.
   - Policies: tenant tables allow rows where `organization_id = ANY(app.org_ids)`; player-owned tables allow `user_id = app.user_id` or the owning organization; support elevation (REQ-022) adds a policy keyed to an unexpired, tenant-scoped elevation record.
   - Background workers use a dedicated role and set the organization explicitly per job; they never run with a blanket bypass.
5. **Cross-tenant use is an explicit grant, never an implicit read.** Organizer use of another organization's courts requires a record (for example `tournament_court_grants`: organizer organization, venue or court, period, approving venue organization). The scheduler and occupancy writes (ADR-014) check it.
6. **Public read models** (search index, published venue pages) contain only published, non-sensitive data and have their own read-only policies; they are rebuildable.

## Alternatives considered
- **Service-layer checks only:** simplest, but a single missed check leaks data. Rejected as the sole control given the cost of cross-tenant exposure.
- **Schema-per-tenant or database-per-tenant:** strong isolation but poor fit for many small venues, harder migrations and cross-tenant features. Rejected.
- **RLS only, no service-layer policy:** policies cannot express event-scoped roles, approvals or field-level rules cleanly. Rejected.

## Consequences
- Schema review must confirm `organization_id` and composite foreign keys on every tenant-owned table.
- Every query path runs inside a transaction that sets the session variables; repository helpers must make this unavoidable.
- Query planning must be checked on RLS-protected tables; indexes lead with `organization_id` where appropriate.
- Admin and support tools need explicit, audited policies; there is no "superuser" application role.
- Adds operational care: RLS misconfiguration can cause empty results rather than errors, so tests must catch it.

## Required verification
- Tenant-escape suite run twice: (a) with RLS enabled but service checks stubbed to allow, (b) with RLS disabled and service checks on. Each layer alone must block cross-tenant access across every ID parameter and nested resource (T1-AC-003).
- Test that the application role cannot bypass RLS and cannot alter policies.
- Elevation expiry test (T1-AC-117) at the database policy level.
- Composite foreign key tests that mismatched `organization_id` cannot be inserted.
- Performance test of the top queries with RLS on.

## Open points
- Final list of tables that are player-owned vs tenant-owned (ERD review).
- Whether guardians (ADR-011) need a third scope.
- Connection pooler choice and its transaction-mode behaviour (ADR-015); `LISTEN/NOTIFY` in ADR-007 needs session-level connections.
- **RLS policy for cross-tenant writes:** `tournament_block` rows written for an organizer carry the venue owner's `organization_id` (ADR-014 item 7), which the organizer's `app.org_ids` does not include. Define the policy or controlled write path (for example a function that checks `tournament_court_grants` and runs with narrowly scoped rights) before the scheduler is built.

## Implementation note: the worker's one cross-tenant read (slice 9, 2026-12-21)
The worker role cannot list organizations under RLS, yet a sweep must visit every organization with due work. Migration 0016 adds `app.orgs_with_due_holds(timestamptz)`: `SECURITY DEFINER`, pinned `search_path`, `EXECUTE` for the worker role only, returning organization UUIDs and nothing else. The sweep then enters each organization through the normal tenant transaction. This is the first definer function and the only sanctioned cross-tenant read of a runtime role; opening `organizations` to the worker was rejected. The function reads `court_occupancy` as its owner, so the owner must bypass RLS (a superuser locally); the production owner role is open (ADR-015) and a bound owner would make the function return nothing. This is a finding, not a decision of this ADR; DR-55 stays open.

## Implementation note: the customer role (slice 19, 2026-12-25)
A player belongs to no organization, so the tenant policies show them nothing, and widening a player's tenant context to the venue's organization would make the database treat them as a member. Migration 0020 adds `backspin_customer` (NOLOGIN, SELECT only): policies show published venue data and the caller's own `bookings` rows (`user_id = app.current_user_id()`), with intents, events and refunds following their booking; occupancy exposes `court_id`, `during` and `hold_expires_at` only. `backspin_app` is a member with `INHERIT FALSE, SET TRUE`; `Pool.WithCustomerTx` runs `SET LOCAL ROLE backspin_customer` per transaction. `tests/sql/rls_customer_test.sql` fails when a table in the public schema has no customer classification. Limit: the role guards against handler mistakes, not SQL injection in the API process, which could `RESET ROLE`. Player writes (slice 20) still need a decision on how they reach the organization's tables.

## Implementation note: actor mode for player writes (slice 20, 2026-12-26)
A player's hold, payment intent and slip run the existing services as `backspin_app` in the venue organization's tenant context. `Pool.WithActorTx` sets `app.actor = 'customer'` for the transaction; migration 0021 adds RESTRICTIVE policies for `backspin_app` that apply only then: nine tenant tables (ledger, audit, memberships, payment exceptions, reschedules, refunds, blackouts) are denied for every command, seven configuration tables stay readable but not writable, and `bookings`, `booking_events`, `payment_intents`, `court_occupancy` and `idempotency_keys` are writable only for the caller's own booking rows. Two rules learned while building it: (1) the UPDATE policy of a read-only table must keep `USING (true)` and refuse through `WITH CHECK`, because `SELECT ... FOR SHARE/UPDATE` applies the UPDATE policy's `USING` and a closed one turns the court lock of ADR-014 into a silent no-op; (2) reads stay organization-wide for the tables the services compare against other customers' rows (duplicate-slip and overlap checks). Limit: the policies guard against bugs in the calling code, not against code that leaves the setting unset or SQL injection in the API process. `tests/sql/rls_customer_actor_test.sql` fails when a table with row-level security has no actor-mode classification.

## Implementation note: cancelling in actor mode (slice 21, 2026-12-27)
Migration 0022 replaces the blanket actor-mode denial of `refunds` and `audit_events` with per-command restrictive policies: refunds are readable only for the caller's own bookings and insertable only as a `requested` customer `cancellation` refund of an own booking requested by the caller (never updated or deleted); audit events are insertable only as `booking.cancel` of an own booking or `refund.request` of a refund of an own booking, with the caller as actor, and never read, updated or deleted. The refund guard trigger locks the payment intent with `FOR UPDATE`; in actor mode that lock sees only the caller's own payment, so a forged refund for another player's payment fails in the trigger before the policy is reached. Update and delete of refunds and audit events are also refused by missing table privileges, so those two policies are defence in depth that no test can fail on its own.

## Approval
Approver: product owner (name to be recorded) Date: 2026-11-30 Decision: Accepted as drafted, no changes. Open points listed above remain to be resolved during schema review.
