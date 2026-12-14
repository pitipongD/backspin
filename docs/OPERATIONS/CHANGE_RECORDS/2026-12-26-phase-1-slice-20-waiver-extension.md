# Change record: Extend the Phase 1 entry-gate waiver to slice 20 (player writes: hold, payment intent, slip)

- **Date:** 2026-12-26
- **Decision or change ID:** ADR-013 (tenant isolation), ADR-014 (occupancy), DR-11 (authorization matrix); REQ-001 T1-AC-002, 003; extends `2026-11-30-phase-1-entry-gates-waiver.md`; design `docs/superpowers/specs/2026-12-26-phase1-slice20-player-writes-design.md`; plan `docs/superpowers/plans/2026-12-26-phase1-slice20-player-writes.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-26: asked for the next slice, chose approach W1 (existing services in a narrow package, fenced by restrictive policies), approved migration 0021, the 409 answer to the expiry race and the cap of 3 holds per player across all venues ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- Migration 0021: column `bookings.hold_expires_at` (display copy of the hold expiry, filled in by `booking.Create`, cleared by every status change out of held or awaiting payment); function `app.current_actor()`; RESTRICTIVE policies for `backspin_app`, active only when `app.actor = 'customer'`: nine tenant tables denied for every command, seven configuration tables readable but not writable, five tables writable only for the caller's own booking rows. No new role.
- `database.Pool.WithActorTx` (the only way to set the actor; accepts `customer` only).
- Package `internal/player` (`Hold`, `CreateIntent`, `SubmitSlip`): user id from the authenticated principal, court, booking and intent resolved through the customer view (not public or not the caller's: `ErrNotFound`), a system step that clears expired holds, a cap of active holds per player counted across all venues under a per-user advisory lock.
- Routes `POST /api/v1/booking-holds`, `/payment-intents`, `/payment-intents/:id/slip` (any signed-in user, `Idempotency-Key` required); `GET /bookings/:id` and `/me/bookings` show `hold_expires_at`. Setting `PLAYER_MAX_ACTIVE_HOLDS` (default 3, 1 to 20).
- `booking.Create` now inserts the booking row before the hold (the occupancy policy needs it); lock order unchanged.

Not waived and not started: cancel, refund and reschedule by players (slice 21), slip image storage, anonymous booking.

## Why
Players must be able to hold a slot and pay by slip while the database still refuses what a player must never write.

## Impact and risk
First routes where a player's request writes into an organization's tables, as the app role in the organization's tenant context. The actor policies guard against bugs in calling code; code that leaves the actor unset is not stopped, and neither is SQL injection in the API process. Reads stay organization-wide in actor mode for bookings, intents, events and occupancy because the duplicate-slip and overlap checks need other customers' rows. No independent review.

## Follow-up
Enter approver name and end date; independent review of migration 0021 and `internal/player`; slice 21; contract error codes (`BOOKING_SLOT_UNAVAILABLE`, `DUPLICATE_SLIP`) are not emitted yet, all conflicts answer the generic 409; review of slices 14, 15, 17, 18 and 19.
