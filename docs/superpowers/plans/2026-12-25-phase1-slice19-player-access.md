# Phase 1 slice 19: player read access Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give signed-in players a database role that can only read public venue data and their own booking rows, and the read routes that use it (venues, courts, availability, my bookings, one booking).

**Architecture:** Migration 0020 creates NOLOGIN role `backspin_customer` with deny-by-default grants (table and column level) plus customer-only RLS policies. The API reaches it with `SET LOCAL ROLE backspin_customer` inside a transaction (`backspin_app` is made a member with INHERIT FALSE): no new login, password, pool or setting. A completeness test fails when any table lacks a customer classification. Routes that staff and players share (availability, one booking) try staff authority first and fall back to the customer role.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18. No new dependency or service.

**Spec:** `docs/superpowers/specs/2026-12-25-phase1-slice19-player-access-design.md` (approved 2026-12-25 with the owner's three answers: new role approved, hold cap 3 provisional (slice 20), every player route needs a signed-in user).

## Global Constraints
- The role has no INSERT, UPDATE or DELETE on any table, no BYPASSRLS, no superuser; it cannot read `source_id`, `source_type` or `organization_id` of `court_occupancy`, nor any ledger, audit, membership, exception, reschedule, idempotency or identity table.
- Players see published venues only (`venues.status = 'published'`) and their courts, hours, policy, price rules and cancellation policy; own rows only on bookings, payment intents, booking events and refunds (through the booking's `user_id`).
- Migration is forward-only; an applied migration is never edited. `app.current_user_id()` is the only identity input.
- Staff behaviour of every existing route is unchanged. A player request that is not a staff request writes **no** `authz.denied` event (browsing is normal); a staff member of the resource's organization lacking the function still writes one.
- Responses never include user ids, organization ids, slip hashes or references of other people; shapes follow the contract.
- No `.env` printing; no commit or PR until the user asks.

## Review Focus
1. Customer role reading `court_occupancy` with `source_id` or `*`: permission denied; reading `ledger_entries`, `audit_events`, `memberships`, `users`: permission denied.
2. Player A asking for player B's booking by id, A's `payment_intents` through B's booking id, and `GET /me/bookings` while B has bookings in the same venue: A sees only A's.
3. An unpublished, draft or suspended venue and its courts: invisible to players (404), visible to its staff.
4. A staff member with `bookings.view` on venue 1 asking for a venue 2 court that is published: gets the player view, not staff data, and no denial event.
5. A signed-in user with no memberships and no bookings: empty list, not an error.

## File structure
- Create `backend/migrations/0020_customer_role.sql`, `backend/tests/sql/rls_customer_test.sql`.
- Modify `backend/internal/platform/database/database.go` (`WithCustomerTx`), `backend/internal/platform/testdb/testdb.go` (cleanup unchanged; helper for the role).
- Create `backend/internal/platform/httpapi/player_routes.go`, `player_routes_integration_test.go`; modify `staff_routes.go` (dual-mode on availability) and `resolve.go` (dual-mode guard).
- Modify `contracts/openapi/openapi-v1.json`, docs.

---

### Task 1: Role, grants, policies, completeness test

**Files:** Create `0020_customer_role.sql`, `rls_customer_test.sql`.

**Interfaces:**
- Produces: role `backspin_customer` (NOLOGIN, NOBYPASSRLS), `GRANT backspin_customer TO backspin_app WITH INHERIT FALSE, SET TRUE`; `GRANT USAGE ON SCHEMA app`, `EXECUTE` on `app.current_user_id()`; SELECT grants: `venues`, `courts`, `venue_policies`, `court_operating_hours`, `price_rules`, `cancellation_policies` (all columns), `court_occupancy (court_id, during, hold_expires_at)`, `bookings`, `payment_intents`, `booking_events`, `refunds` (all columns). Customer SELECT policies: published-venue rule for the six public tables and occupancy; own-rows rule (`EXISTS` on bookings with `user_id = app.current_user_id()`) for the four own tables.

- [ ] **Step 1: Write the failing SQL test** `rls_customer_test.sql` (psql, runs as owner, uses `SET LOCAL ROLE backspin_customer` and `set_config('app.user_id', ...)`, same style as `rls_memberships_test.sql`): seeds two organizations' venues (one published, one draft), courts, occupancy, two users' bookings with intents and events; asserts: published venue and its court visible, draft invisible; busy intervals readable for the published court only; `SELECT source_id FROM court_occupancy` fails with permission denied; `ledger_entries`, `audit_events`, `memberships`, `users`, `sessions` fail with permission denied; user 1 sees exactly their bookings, intents and events, user 2 theirs; empty user context sees nothing; INSERT, UPDATE and DELETE on every granted table fail; **completeness check:** `SELECT` of every table in schema `public` (from `pg_tables`) compared with an explicit allow list in the test; a table outside both lists fails the test with its name.
- [ ] **Step 2: Run** `bash scripts/db.sh test` Expected: FAIL (role does not exist).
- [ ] **Step 3: Write the migration**, then `bash scripts/db.sh migrate`, then the test again. Expected: PASS.
- [ ] **Step 4: Negative controls** on the policies (scratch or temporary variants, restored): published rule removed (draft visible); own-rows rule removed (other user's rows visible); occupancy column grant widened to all columns (permission test fails); a table added without classification (completeness test fails).

### Task 2: `WithCustomerTx`

**Files:** Modify `database.go`; tests in `database_integration_test.go`.

**Interfaces:**
- Produces: `func (p *Pool) WithCustomerTx(ctx context.Context, userID string, fn func(tx pgx.Tx) error) error`: begins a transaction, `SET LOCAL ROLE backspin_customer`, `set_config('app.user_id', userID, true)` and an empty `app.org_ids`; rejects a non-UUID user id; commits or rolls back like `WithTenantTx`.
- Consumes: migration 0020.

- [ ] **Step 1: Write failing tests:** `TestWithCustomerTx_RunsAsTheCustomerRole` (`SELECT current_user` is `backspin_customer`; after the call, a fresh transaction on the pool is `backspin_app` again); `TestWithCustomerTx_CannotWrite` (insert into bookings, update venues, delete from court_occupancy all refused); `TestWithCustomerTx_SeesOnlyOwnBookings` (Review Focus 2 at the database level); `TestWithCustomerTx_RejectsBadUserID`; `TestWithCustomerTx_RoleDoesNotLeakToTheNextTransaction` (run 50 alternating customer and tenant transactions on the same pool and assert the role each time).
- [ ] **Step 2: Run** `go test -p 1 ./internal/platform/database -run CustomerTx -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same command. Expected: PASS.

### Task 3: Read routes

**Files:** Create `player_routes.go`, `player_routes_integration_test.go`; modify `staff_routes.go`, `resolve.go`, `server.go`.

**Interfaces:**
- Produces: `GET /api/v1/venues` (published venues: id, name, timezone), `GET /api/v1/venues/:id` (adds policy summary: slot minutes, horizon days, hold TTL), `GET /api/v1/venues/:id/courts`, `GET /api/v1/me/bookings` (own bookings, newest first, at most 100), `GET /api/v1/bookings/:id` (own booking, or any booking of the caller's venue with `bookings.view`), and the existing `GET /api/v1/courts/:id/availability` now answering players for published courts. Helper `func StaffOrPlayer(a *AuthOptions, function, param string, r Resolver) fiber.Handler` sets a local `audience` (`staff` or `player`) after trying `membership.Can` silently; a staff member of the resource's organization without the function still gets 403 plus an event; everyone else continues as `player`.
- Consumes: `availability.Day`, `booking.Load`, `WithCustomerTx`.

- [ ] **Step 1: Write failing tests** for every route and Review Focus 1 to 5: lists show published venues only; draft and suspended invisible (404 for detail); my bookings filters to the caller; another player's booking id is 404 and byte-identical to an unknown id; a staff member overreaching still gets 403 plus one event while a player gets none; staff of venue 1 asking for published venue 2's court get the player view; empty list for a user with no bookings; response bodies contain no `user_id`, `organization_id`, `slip`.
- [ ] **Step 2: Run** with `-run 'Player|Venues|MeBookings|Availability'`. Expected: FAIL (404).
- [ ] **Step 3: Implement** handlers (customer transactions for player audience, tenant transactions for staff audience).
- [ ] **Step 4: Run** the same command and then the whole package. Expected: PASS.
- [ ] **Step 5: Negative controls:** player handler using a tenant transaction (leak test must fail); dual-mode guard treating everyone as staff; denial event for players; published filter removed in the handler (policy still protects: test must still pass, documenting defence in depth).

### Task 4: Contract, docs, gate

**Files:** Modify `contracts/openapi/openapi-v1.json` (new operations implemented, shared operations describe both audiences), create `docs/OPERATIONS/PHASE_1_SLICE_19_HANDOFF.md` and `CHANGE_RECORDS/2026-12-25-phase-1-slice-19-waiver-extension.md` ("Extension 20", records the approved new role), modify the waiver pointer line, `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, ADR-013 (note on the customer role), `AUTHORIZATION_MATRIX.md` (player column implemented for reads).

- [ ] **Step 1:** update the contract; `go test ./internal/contract`. Expected: PASS.
- [ ] **Step 2:** handoff with real counts, controls, the rulings below and what was not verified.
- [ ] **Step 3:** `bash scripts/check.sh` Expected: exit 0; `go test -race -p 1 -count=1 -v ./...` Expected: exit 0, record counts (baseline 390 passed) and SQL file count (baseline 16 plus 1); `go test -race -p 1 ./internal/platform/httpapi -count=5` Expected: ok.

## Rulings made while planning (record in the handoff)
1. **No login, password or pool for the role.** The design text mentioned a login and a pool; membership with `SET LOCAL ROLE` does the same job with no new secret. Limit: a SQL injection in the API process could `RESET ROLE`; the role protects against handler mistakes (a missing `WHERE user_id`), not injection, which would already run as `backspin_app`.
2. **Public data is read through RLS policies and column grants, not a view or definer function**, because the tables use FORCE ROW LEVEL SECURITY and the owner role is bound by it (the same limit noted in slice 9).
3. **Availability and one-booking routes serve both audiences** on the contract's single path.
4. **Players generate no `authz.denied` events**; staff overreach still does.
