# Phase 1 slice 20: player writes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A signed-in player can hold a slot, create a payment intent and submit a slip through three routes, with the database refusing everything else a player must not write, and sees the hold's expiry.

**Architecture:** Migration 0021 adds `bookings.hold_expires_at`, `app.current_actor()` and RESTRICTIVE policies for `backspin_app` that bite only when `app.actor = 'customer'`. Package `internal/player` is the only caller of the write services for players: it resolves the court or booking through the customer view, then runs the existing service in a tenant transaction of the venue's organization with the actor set. Routes live in `internal/platform/httpapi`.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18. No new dependency, service or database role.

**Spec:** `docs/superpowers/specs/2026-12-26-phase1-slice20-player-writes-design.md` (approved 2026-12-26: migration 0021, 409 on the expiry race, cap of 3 across all venues per player).

## Global Constraints
- Routes exactly as the contract names them: `POST /api/v1/booking-holds`, `POST /api/v1/payment-intents`, `POST /api/v1/payment-intents/:id/slip`; `Idempotency-Key` 8 to 128 characters required; bodies through `decodeBody` (strict, 8 KiB); no user, organization or slip-hash echo beyond the contract schemas.
- The user id of every write is the authenticated principal's, never a request field. A court that is not published and active, or a booking or intent that is not the caller's, is 404 identical to an unknown id; no `authz.denied` event for players.
- Cap: 3 active holds per player across all venues (status `held` or `awaiting_payment` with an unexpired hold), configuration `PLAYER_MAX_ACTIVE_HOLDS` (default 3, integer 1 to 20, otherwise startup fails), counted under `pg_advisory_xact_lock` keyed by the user so parallel holds cannot both pass; over the cap is 409.
- Lock order stays booking, court, occupancy (ADR-014). Migration forward-only, no edit of applied ones.
- Staff behaviour of all existing routes is unchanged; actor-mode restrictions apply only when `app.actor = 'customer'`.
- No `.env` printing; no commit or PR until the user asks.

## Review Focus
1. Two parallel holds by one player at the cap boundary (2 held, then 2 requests at once): exactly one succeeds, the other 409.
2. A player creating an intent or slip on another player's booking in the same organization: 404, nothing written; same for an unknown id.
3. The same slip hash submitted by a second player in the same organization: refused as a duplicate (the duplicate check must still see other customers' intents).
4. A hold that expires between the clearing step and the hold: 409, no partial rows (booking, event, occupancy, key all absent).
5. Actor mode and the database: with `app.actor = 'customer'` set by hand, writes to ledger, audit, memberships, other players' bookings and intents fail; without it, staff writes work as before.

## File structure
- Create `backend/migrations/0021_player_writes.sql`, `backend/tests/sql/rls_customer_actor_test.sql`.
- Modify `backend/internal/booking/booking.go` (hold_expires_at set and cleared), `backend/internal/platform/config/config.go` and `cmd/api/main.go` (cap setting), `backend/internal/platform/httpapi/server.go`, `player_routes.go` (hold expiry in the view), `contracts/openapi/openapi-v1.json`, docs.
- Create `backend/internal/player/player.go`, `player_integration_test.go`, `backend/internal/platform/httpapi/player_write_routes.go`, `player_write_routes_integration_test.go`.

---

### Task 1: Migration 0021 and the actor policies

**Interfaces:**
- Produces: column `bookings.hold_expires_at timestamptz NULL` (readable by `backspin_customer` through its table grant); function `app.current_actor() text` (STABLE, `NULLIF(current_setting('app.actor', true), '')`, EXECUTE to `backspin_app`); RESTRICTIVE policies `TO backspin_app`, each `USING/WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer' OR <rule>)`: **fully denied in actor mode** (`FOR ALL`, rule false): `ledger_accounts`, `ledger_transactions`, `ledger_entries`, `audit_events`, `memberships`, `payment_exceptions`, `booking_reschedules`, `refunds`, `court_blackouts`, `price_rules`, `cancellation_policies`, `venues`, `venue_policies`, `courts`, `court_operating_hours`, `idempotency_keys` writes except the caller's own (`actor_id = app.current_user_id()`), `scheduled_jobs`, `outbox_events` unchanged (not a tenant table: classified by the completeness test as "not tenant, no policy"); **writes limited to the caller's own booking** (`FOR INSERT, UPDATE, DELETE`, rule `EXISTS (SELECT 1 FROM bookings b WHERE b.id = <booking ref> AND b.user_id = app.current_user_id())`): `payment_intents`, `booking_events`, `court_occupancy` (source id); `bookings` writes rule `user_id = app.current_user_id()`. Reads stay organization-wide in actor mode for `bookings`, `payment_intents`, `booking_events`, `court_occupancy`, because the services need them (overlap checks, duplicate-slip detection).

- [ ] **Step 1: Write the failing SQL test** `rls_customer_actor_test.sql` (owner psql, `SET LOCAL ROLE backspin_app`, `set_config('app.org_ids', ...)`, `app.user_id`, `app.actor`): seed one organization with two players' bookings, intents, events, occupancy; with actor `customer` and user 1: updating user 2's booking, intent, event or occupancy affects 0 rows or raises; inserting a booking for user 2 fails; every denied table fails on INSERT and UPDATE (UPDATE affecting rows is checked by count); writes to user 1's own rows succeed; reads of user 2's booking rows still succeed (documented); without the actor setting the same writes on user 2's rows succeed (staff unchanged); an empty actor value behaves as no actor. **Completeness:** every public table that has row-level security is either in the denied list, the own-booking list, or the "reads only" list of the test, else the test fails with its name.
- [ ] **Step 2: Run** `bash scripts/db.sh test`. Expected: FAIL (function or column missing).
- [ ] **Step 3: Write the migration**, run `bash scripts/db.sh migrate`, rerun the test. Expected: PASS.
- [ ] **Step 4: Negative controls** (apply, run only the new test, restore): drop one restrictive policy per list (denied, own-booking, bookings); make `current_actor()` always NULL; widen a rule to true. Expected: each fails the test.

### Task 2: Hold expiry column kept in step

**Interfaces:** `booking.Create` sets `bookings.hold_expires_at = h.ExpiresAt` in its insert; every path that makes a booking stop blocking or become confirmed (`apply` when the new status is not `held` or `awaiting_payment`, `ConfirmPaid`, `Reclaim`, `markExpired`) sets it NULL. `Booking.HoldExpiresAt` keeps coming from occupancy for staff views. Player views read the column.

- [ ] **Step 1: Write failing tests** in `internal/booking` (integration): after `Create` the column equals the occupancy expiry; after confirmation, cancellation, expiry sweep and re-claim it is NULL; a retried `Create` (same key) leaves it unchanged.
- [ ] **Step 2: Run** `go test -p 1 ./internal/booking -run HoldExpiry -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** in `booking.go`.
- [ ] **Step 4: Run** the package and `./internal/payment`. Expected: PASS.

### Task 3: Package `internal/player`

**Files:** Create `player.go`, `player_integration_test.go`.

**Interfaces:**
- Produces: `type Service struct { Pool *database.Pool; MaxActiveHolds int; Now func() time.Time }`; `func (s *Service) Hold(ctx, userID, idempotencyKey, courtID string, start, end time.Time) (booking.Booking, error)`; `func (s *Service) CreateIntent(ctx, userID, bookingID string) (payment.Intent, error)`; `func (s *Service) SubmitSlip(ctx, userID, intentID, slipRef, slipSHA string) (payment.Intent, error)`; errors `ErrNotFound` (court, booking or intent not visible to the caller), `ErrTooManyHolds`, `ErrRaceWithExpiry` (409), service errors passed through.
- Behaviour: each call (1) resolves organization and venue through `WithCustomerTx` (court published and active, booking own, intent through its own booking) or returns `ErrNotFound`; (2) for `Hold` runs the expiry step (`booking.ExpireDue` for that organization) in its own tenant transaction without the actor; (3) runs the service in `WithTenantTx` of the organization with `set_config('app.actor','customer',true)` and `app.user_id` set to the caller; (4) `Hold` takes `pg_advisory_xact_lock(hashtextextended(userID, 0))` first and counts the caller's active holds (`bookings` own rows, status in `held`, `awaiting_payment`, `hold_expires_at > now`); at or above `MaxActiveHolds` returns `ErrTooManyHolds`; a hold that runs into another player's just-expired hold (slot conflict raised by the restricted clearing) returns `ErrRaceWithExpiry`. The user id comes only from the parameter; the service never reads it from anywhere else.
- Needs: a database helper `Pool.WithActorTx(ctx, TenantContext, actor string, fn)` (actor `customer` only; anything else rejected) added to `database.go`, tested in `database` tests.

- [ ] **Step 1: Write failing tests** (real database, fixtures from `testfixture`): hold succeeds and returns expiry; idempotent retry returns the same booking; cap boundary and parallel race (Review Focus 1) with 8 goroutines; intent and slip on another player's booking and on an unknown id: `ErrNotFound` and no rows written (Review Focus 2); duplicate slip hash across two players refused (Review Focus 3); expiry race: a second player's hold expires between steps via an injected clock and fails with `ErrRaceWithExpiry`, nothing partial (Review Focus 4); the actor setting is set during the service call and is gone after (no leak to the next transaction); an intent request for an unpublished court's booking and a draft venue: `ErrNotFound`.
- [ ] **Step 2: Run** `go test -p 1 ./internal/player -count=1`. Expected: FAIL (package missing).
- [ ] **Step 3: Implement** `WithActorTx` and the service.
- [ ] **Step 4: Run** `go test -race -p 1 ./internal/player ./internal/platform/database -count=3`. Expected: PASS.
- [ ] **Step 5: Negative controls:** actor never set (policy test must fail the backstop test in Task 1 through a service-level test that writes another player's row by direct SQL in actor mode), cap lock removed (race test fails), customer-view check skipped for intents (ownership test fails), duplicate check restricted to own rows (Review Focus 3 fails). Restore each.

### Task 4: Routes, config and contract

**Files:** Create `player_write_routes.go`, `player_write_routes_integration_test.go`; modify `server.go` (register), `player_routes.go` (player booking JSON adds `hold_expires_at` read from the column when not null), `config.go`, `cmd/api/main.go`, `openapi-v1.json`.

**Interfaces:** `Options.Auth.Player *player.Service` (nil: routes not registered); `booking-holds` returns 201 `BookingResult`; `payment-intents` returns 201 `PaymentIntent` (200 when an active intent already exists); `payment-intents/:id/slip` returns 200 `PaymentIntent`. Errors: 404 not found, 409 conflict (`ErrTooManyHolds`, `ErrRaceWithExpiry`, slot taken, hold expired, not payable, duplicate slip), 422 invalid input (outside horizon, bad times, bad hash, missing key header 422 on `Idempotency-Key`).

- [ ] **Step 1: Write failing tests:** each route needs a token (401); happy path through the three routes ends with an `awaiting_payment` booking and a `pending` intent visible in `GET /me/bookings` with `hold_expires_at`; wrong player and unknown ids are 404 with byte-identical bodies; missing or short `Idempotency-Key` is 422; unknown fields and trailing data are 400; cap is 409 on the fourth hold; responses contain no user or organization ids; a staff owner using the player routes acts as a player (cannot touch other players' bookings); contract tests: the three operations `x-implemented: true`, served-route check passes.
- [ ] **Step 2: Run** `go test -p 1 ./internal/platform/httpapi ./internal/contract -run 'PlayerWrite|Contract' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** routes, config (`PLAYER_MAX_ACTIVE_HOLDS`), main wiring, contract.
- [ ] **Step 4: Run** the packages. Expected: PASS.
- [ ] **Step 5: Negative controls:** user id taken from the body, no ownership check on slip, cap ignored, idempotency header not required. Restore each.

### Task 5: Docs and gate

**Files:** change record `CHANGE_RECORDS/2026-12-26-phase-1-slice-20-waiver-extension.md` ("Extension 21"), waiver pointer, `PHASE_1_SLICE_20_HANDOFF.md`, backlog row, gate row, CHANGELOG, ADR-013 note, ADR-014 note (hold column), `AUTHORIZATION_MATRIX.md` status.

- [ ] **Step 1:** write the docs with the real counts and the rulings below.
- [ ] **Step 2:** `bash scripts/check.sh` Expected: exit 0; `go test -race -p 1 -count=1 -v ./...` Expected: exit 0, record counts (baseline 406 passed) and SQL files (baseline 17 plus 1); `go test -race -p 1 ./internal/platform/httpapi ./internal/player -count=5` Expected: ok.

## Rulings made while planning (record in the handoff)
1. **Reads stay organization-wide in actor mode** for bookings, intents, events and occupancy: the duplicate-slip check and overlap checks need other customers' rows, and confining reads would silently disable the duplicate check (a player could reuse another's slip). Only writes are confined. This leaves a handler bug able to read org rows in actor mode; slice 19's customer role still protects the read routes.
2. **Others' expired holds are cleared in a system step before the hold**, and the restricted customer-mode transaction cannot clear them; a collision is the 409 `ErrRaceWithExpiry`.
3. **`bookings.hold_expires_at` is a display copy**; occupancy stays the blocking source of truth.
4. **Cap configuration** is an environment setting read at startup, not a venue policy field (no schema change for it).
5. **The actor setting is a backstop against bugs, not against injection**: code that can set it can also leave it unset.
