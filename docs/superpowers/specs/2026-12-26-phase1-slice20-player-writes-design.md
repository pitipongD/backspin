# Phase 1 slice 20: player writes (hold, payment intent, slip) (design)

Status: awaiting approval, 2026-12-26. Touches ADR-013 (tenant isolation) and ADR-014 (occupancy). Builds on slice 19 (customer read role). The owner chose approach W1 on 2026-12-26 (existing services in a narrow package, fenced by restrictive policies). Cancel, refund and reschedule by players are slice 21.

## Intent and why
A signed-in player must be able to hold a slot, get a payment intent and submit a transfer slip, and see the hold's expiry. Slice 19 let players read; the write services (`booking.Create`, `payment.CreateIntent`, `payment.SubmitSlip`) take a transaction with the venue organization's tenant context, which is a member's view. The point of this slice is to let those services run for a player while the database still refuses what a player must never do.

## What I found (shapes the design)
- `booking.Create` is not confined to the caller's rows: it deletes **other customers'** expired occupancy rows and marks their bookings `expired` (`markExpired`, with events). A policy that confines `bookings` to the caller's rows would break it.
- `payment.CreateIntent` and `SubmitSlip` lock the booking and write `payment_intents` and a booking event; both only need the caller's own booking.
- The hold expiry is stored in `court_occupancy.hold_expires_at`; the customer role cannot join it to a booking (source ids are hidden).
- Idempotency is already stored for holds (`idempotency_keys`, keyed by user and key); the HTTP `Idempotency-Key` header is required by the contract.

## Goals
1. **Routes** (any signed-in user, `Idempotency-Key` required), exactly as the draft contract names them: `POST /api/v1/booking-holds` (`HoldRequest`: court, start, end), `POST /api/v1/payment-intents` (`IntentRequest`: booking id; the booking must be the caller's), `POST /api/v1/payment-intents/:id/slip` (`SlipRequest`: `slip_reference`, `slip_sha256`; the intent must belong to the caller's booking). Responses follow the contract schemas; no user or organization ids.
2. **One entry package, `internal/player`.** It is the only caller of the write services for players. It takes the user id from the authenticated principal, never from the request, resolves the court's or booking's organization through the customer view (court must be published and active; booking must be the caller's own, else 404 identical to unknown), then runs the service in a tenant transaction of that organization. Every function checks ownership first and the user id is passed down, not read from a body.
3. **Restrictive policies as a backstop.** The package sets `app.actor = 'customer'` (transaction-local) in the tenant transaction. Migration 0021 adds **RESTRICTIVE** policies for `backspin_app` that apply only when that setting is `customer`: tables a player must not touch (ledger, audit, memberships, payment exceptions, reschedules, refunds writes, blackouts, price and policy tables writes, venues and courts writes, scheduled jobs) are fully denied; `bookings`, `payment_intents` and `booking_events` writes are limited to rows of the caller's own bookings (plus the system step below); `court_occupancy` writes are limited to bookings of the caller's own and to removal of expired holds. A completeness test lists every public table and fails when one has no customer-actor classification.
4. **Expired holds of others are cleared outside customer mode.** Immediately before a hold, the package runs the existing expiry step in its own tenant transaction without the actor setting, so `Create` normally finds nothing to clear. If a hold expires in between and the customer-mode transaction runs into it, the call fails with 409 and the client retries; this is the accepted cost of keeping the policy simple.
5. **Hold expiry in the player's view.** Migration 0021 adds `bookings.hold_expires_at` (nullable), set when the hold is created and cleared on confirmation or expiry by the existing transitions; the customer role reads it. `GET /bookings/:id` and `/me/bookings` return it. Occupancy stays the source of truth for blocking; the column is for display and is written in the same transaction.
6. **Cap of 3 active holds per player** (approved 2026-12-25, provisional, configuration not a constant): counted in `Create`'s transaction under a per-user advisory lock so two concurrent holds cannot both pass; over the cap is 409 with a stable code.

## Non-goals
Cancellation, refunds and rescheduling (slice 21), slip image upload and storage (the client sends a reference and hash), anonymous booking, card or provider payment, coach and tournament bookings, staff-entered bookings for players.

## Anti-goals
A player causing any write to another customer's booking, payment, event or ledger row (other than the expiry of an already expired hold by the system step); a player route reachable without the actor setting; a hold cap that two parallel requests can beat; a response that names another person.

## Constraints
No new dependency or service; one forward-only migration (0021); no new database role (slice 19's role stays read-only). Lock order stays booking, court, occupancy (ADR-014). Real PostgreSQL tests with negative controls for each restrictive policy.

## Approaches considered
- **W1 (chosen by the owner).** Existing services in a narrow package plus restrictive policies. Keeps the proven locking; the guarantee depends on the package setting the actor, which a SQL injection or a bug that skips it would defeat.
- W2: SECURITY DEFINER functions per action. Stronger isolation, but duplicates booking, pricing and occupancy logic in SQL and splits the lock order; needs an owner role that is not bound by row-level security, which is unknown for production.
- Expiry column versus a definer function for the hold expiry: the column is simpler and visible to the customer role; a definer function would again depend on the owner role.

## Decisions I made (correct me)
- The cap counts bookings in `held` and `awaiting_payment` whose hold has not expired; `confirmed` bookings do not count.
- Concurrent expiry between the clearing step and the hold is answered with 409, not a hidden retry.
- A player cannot create an intent for a booking that is not theirs even in the same organization; the check runs in the customer view first.
- Slip references are opaque strings of at most 200 characters; the hash must be 64 hex characters (the table already enforces it).

## Left to the builder
Exact policy text per table, name of the setting helper, the cap's configuration key and default location, error codes for cap and expiry conflicts, and the test layout.

## Questions for the owner
1. Approve migration 0021 (restrictive policies, `bookings.hold_expires_at`)? No new role is created.
2. Is a 409 on the rare race with an expiring hold acceptable (instead of an automatic retry)?
3. Should the cap of 3 be per player across all venues (assumed) or per venue?
