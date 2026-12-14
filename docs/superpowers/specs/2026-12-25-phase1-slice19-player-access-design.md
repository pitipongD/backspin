# Phase 1 slice 19: player access to the database (design)

Status: awaiting approval, 2026-12-25. **This design adds a database role (`backspin_customer`); CLAUDE.md requires approval before any new role, so nothing in it is built until the product owner approves this document.** Touches ADR-013 (tenant isolation) and ADR-014 (occupancy). Builds on slices 14 to 18.

## Intent and why
A player must be able to see what is bookable, hold a slot, pay by slip and see their own bookings. Today every tenant table's row-level security admits only members of the owning organization, so a player cannot do any of it, and the staff-side shortcut (setting the player's tenant context to the venue's organization) would make the database treat a player as a member: one missing `WHERE user_id` in any handler would then expose other customers' bookings, payments, ledger and audit rows.

## What I found (changes the shape of the work)
- Booking creation, expiry clearing, intents and slips are Go services that read and write many tables. `clearExpiredHolds` even deletes **other customers'** expired occupancy rows, and `CreateHold` takes the court lock. These services cannot run as a role that may only touch its own rows.
- `bookings.user_id` has no policy at all; organization membership is the only test. There is nothing for a customer-only rule to build on yet.
- Occupancy rows carry `source_id` (a booking id) and `source_type`; showing them to players would reveal other bookings' ids.

## Goals
1. **A customer read path the database itself limits.** New NOLOGIN group role `backspin_customer` (no superuser, no BYPASSRLS, like the existing two; the bootstrap script gives it a login for development). It may only: read published venues, their active courts, operating hours, venue policy, price rules and the cancellation policy of published venues; read **busy intervals** through a view that exposes court id and time range only (no source id or type); read its **own** bookings, payment intents, booking events and refunds (policies on `user_id`, joined through the booking for the others). It has no INSERT, UPDATE or DELETE on any table.
2. **A customer write path with a database backstop.** Player writes (hold, intent, slip, cancel) keep running the existing Go services as `backspin_app` in the venue's organization context, from one narrow package (`internal/player`) that is the only caller. Each entry point verifies in SQL that the target booking belongs to the caller before any write. A session setting `app.actor = 'customer'`, set by that package, switches on **RESTRICTIVE policies** that deny the customer actor every table it does not need (ledger, audit, memberships, exceptions, reschedules, other customers' rows) and confine `bookings` to the caller's rows. A completeness test lists every table with row-level security and fails when a table has no customer classification (deny, own rows, shared read), so a table added later cannot be forgotten.
3. **A per-user cap on active holds** (provisional 3, configuration, needs the owner's value) so one registered account cannot block a venue's slots.
4. Staging: slice 19 builds goal 1 (migration, role, grants, policies, the busy view, pool, SQL tests) and the read routes; slice 20 builds goal 2 and the write routes. Neither starts before approval of this document.

## Non-goals
Anonymous browsing (every player route needs a signed-in user for now), payments by card or provider, refunds approved by players, coach and tournament access, mobile push, a customer-visible audit trail.

## Anti-goals
Any route, view or error message through which one player learns that another player holds a slot beyond "busy"; a customer connection able to write; staff data (ledger, audit, memberships, exceptions) readable in customer mode.

## Constraints
No new dependency or service. One new database role; migration forward-only; the role has no BYPASSRLS. Tests use real PostgreSQL; the SQL tests must include negative controls for each policy.

## Approaches considered
- **C-read plus restricted writes (chosen).** Reads cannot leak even with a handler bug; writes reuse the proven services and are fenced by the restrictive policies and the completeness test.
- C-pure: a customer role that also writes through SECURITY DEFINER SQL functions. Strongest isolation but would reimplement booking, pricing and occupancy logic in SQL and split the lock order of ADR-014; rejected for now.
- B (tenant context set to the venue's organization, handlers filter by user): no database enforcement; rejected.
- B+ (restrictive policies without a new role): the write half of the chosen approach; chosen only together with the read role.

## Decisions I made (correct me)
- The active-hold cap is 3 until the owner sets a value.
- Busy intervals come through a view, not the table, so the existing exclusion constraint and staff access stay untouched.
- Hold expiry clearing stays an `app` role action; a player request that triggers it still runs the staff-path services.
- Cancellation by a player and refund requests are in slice 20, using the existing policy-calculated refund path.

## Left to the builder
Exact policy text, view and function names, grant lists table by table (reviewed against the completeness test), pool configuration for the new login, test layout.

## Questions for the owner (answers change what gets built)
1. Approve the new role `backspin_customer`?
2. Provisional cap of active holds per player (3)?
3. Should players see a venue's price and policy before signing in? (The design assumes no; every route requires a signed-in user.)
