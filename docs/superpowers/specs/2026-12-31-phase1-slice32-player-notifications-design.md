# Phase 1 slice 32: players are told about their bookings, in the app (design)

Status: awaiting approval, 2026-12-31. The owner chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 32"). **This slice needs one new migration (0024). The owner has not yet allowed it: nothing is built until question 1 is answered.** No new database role, no dependency, no toolchain change and **no external service** (no email, no LINE, no SMS).

## Intent and why
Today a player is never told anything. A booking is confirmed, moved or cancelled by the venue (slice 31 makes the last one routine: closing a court cancels the bookings inside it) and the player learns it only by opening the app and reading their list. DR-17's default says venue-initiated cancellations come "with player notice". The outbox that should carry this exists, but nothing consumes it.

This slice delivers **in-app notifications**: a row per player per event, readable and markable as read over HTTP. It builds the consumer side of the outbox once, so a later slice can add a channel (LINE or email) as a second consumer without touching the producers.

## What I found
- `cmd/worker` builds an outbox worker with an **empty registry**: no handler exists anywhere.
- Events enqueued today: `booking.held`, `booking.confirmed`, the lifecycle events (check-in, complete, no-show) and `booking.rescheduled`. **Cancelling a booking enqueues nothing**, and neither do refunds. No payload carries the player's user id.
- The worker role may only `SELECT, UPDATE` outbox rows and `INSERT, SELECT` inbox rows; it cannot read bookings or users and there is no place to store a notification.
- `users` holds email and phone, but there is no sender and no consent or preference model; an external channel needs both.
- The player database role (`backspin_customer`) reads its own rows through row-level policies keyed on `app.current_user_id()`; writes by players use a separate actor mode (slice 20, 21).

## Goals
1. **Migration 0024:** table `notifications` (`id`, `user_id`, `kind`, `booking_id`, `payload jsonb`, `created_at`, `read_at`, unique on `(user_id, dedupe_key)`); row-level security; `INSERT` to `backspin_worker`; `SELECT` and `UPDATE (read_at)` to `backspin_customer` for rows where `user_id = app.current_user_id()` only; nothing for `backspin_app`. No new role.
2. **Producers:** `payment.CancelBooking` enqueues `booking.cancelled` (booking id, user id, court, start, end, initiator, refund amount and id when owed) inside its transaction, with a dedupe key per booking; `booking.confirmed` and `booking.rescheduled` payloads gain `user_id` (additive; existing consumers none).
3. **Consumers** registered in `cmd/worker` (consumer name `notifications`): `booking.confirmed` makes `booking_confirmed`, `booking.rescheduled` makes `booking_rescheduled`, `booking.cancelled` with initiator `venue` makes `booking_cancelled_by_venue`. Idempotent through the inbox and the unique dedupe key. An event without a `user_id` is acknowledged and writes nothing.
4. **Routes** (customer role, signed-in player, own rows only): `GET /api/v1/me/notifications` (newest first, at most 50, `unread` filter) and `POST /api/v1/me/notifications/{id}/read` (Idempotency-Key, 200 with the row, another player's or unknown id 404 with the generic body). Contract operations and schemas.
5. The payload holds identifiers and amounts only; the **text is rendered by the client** from `kind` and `payload` (so Thai wording is a client decision, not stored).
6. Tests first and seen red; negative controls; the worker run against a real database; `scripts/check.sh` exit 0.

## Non-goals
Email, LINE, SMS or push (needs a channel choice, consent and a new external service); notifying staff; notification settings or opt-out; refund approved or completed notices; reminders before a booking; a "mark all as read" route; deleting notifications; localization on the server.

## Anti-goals
A player who can read another player's notification; a notification for a change that rolled back; two notifications for one event after a retry or redelivery; a producer that fails because no consumer is registered; personal data (email, phone, name) copied into the payload; a notice for a cancellation the player made themselves.

## Approaches
**B1 (chosen): outbox consumers write an in-app notifications table.** Reuses the outbox as designed (ADR-007), needs no external service, and gives every later channel the same event source. One migration.
**B2: a channel adapter now with a fake that logs.** Looks like progress but delivers nothing a player can see, and the adapter shape would be guessed before a real channel is chosen. Rejected.
**B3: compute notifications on read from `booking_events` and `refunds`.** No migration and no worker, but there is no read state, no per-event dedupe, and the venue-cancel reason and refund text would have to be reconstructed from several tables on every request. Rejected for read state alone; it is the fallback if the migration is refused (list of status changes without read marks).

## Decisions I made (you can change any)
1. Kinds are `booking_confirmed`, `booking_rescheduled`, `booking_cancelled_by_venue` only.
2. The player's own cancellation produces no notification (they know).
3. `payload` of a venue cancel carries the refund amount and id when one is owed, so the client can say "refund requested".
4. Old events already in the outbox without `user_id` are acknowledged and ignored.
5. A closure that cancels 50 bookings makes 50 notifications, one per player (nothing is batched).
6. `GET` lists at most 50 and is not paged in this slice.

## Questions for you
1. **Migration and base:** may I add migration 0024 (the `notifications` table with `INSERT` for the worker role and `SELECT` plus `UPDATE (read_at)` for the player role, own rows only, no new role)? And stack slice 32 on the slice 31 branch (as 31 sits on 29), opening its pull request against that branch?
2. **Scope:** in-app only, the three kinds in decision 1, venue-initiated cancels only, no external channel. Is that the right first step, or do you want a channel (LINE or email) decided now?
3. **Old events:** acknowledge and ignore queued events that lack a user id (my proposal), or have the worker look the user up from the booking (needs a read grant on bookings for the worker role)?
