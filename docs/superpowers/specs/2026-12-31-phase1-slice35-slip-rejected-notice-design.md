# Phase 1 slice 35 (Troops): the player learns a slip was rejected (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice35-slip-rejected-notice`, cut from `phase1-slice34-staff-queues` (pull request 39; chain 34, 36, 37, 38, 39, none merged). Requirements: T1-REQ-007 (payments and ledger, manual slip verification), T1-REQ-017 (notifications). Builds on slice 32 (in-app notifications) and slice 34 (staff payment queue).

## Intent and why
Staff can reject a slip with a reason (`POST /payments/{id}/reject`). Nothing tells the player. The rejection writes an audit row and flips the intent to `failed`, and that is all: no outbox event, no notification, and the player has no route that reads the status of their own payments. A player whose slip was rejected sees nothing change, so they wait until the hold runs out and the booking expires. The pilot's whole payment flow is manual transfer plus slip, so a wrong slip is the common failure, not the rare one.

The fix is two small pieces: tell the player when it happens, and let them read why.

## Findings from the code
- `payment.RejectSlip` (`internal/payment/payment.go`) sets the intent to `failed` with `rejection_reason`, `verified_by`, `verified_at` and records the audit event. It enqueues **no outbox event**. `booking.confirmed` is the only payment event today (`enqueueConfirmed`).
- A rejected intent is not "active": `CreateIntent` looks only at `created` and `pending`, so after a rejection `POST /payment-intents` creates a fresh intent and `POST /payment-intents/{id}/slip` submits a new slip, as long as the hold has not expired. The resubmission path already exists; only the player's knowledge is missing.
- The player-facing reads are `GET /me/bookings` and `GET /bookings/{id}` (player view: no payment fields). There is no payment read for a player.
- The customer role (`backspin_customer`, migration 0020) already has column `SELECT` on `payment_intents` (`id, booking_id, method, amount_minor, currency, status, slip_ref, submitted_at, verified_at, rejection_reason, created_at`) with a row policy that follows the player's own bookings. A read route needs **no new grant and no migration**.
- Notifications (slice 32): consumers are registered per outbox event name; the table's `kind` has a CHECK listing three kinds (`booking_confirmed`, `booking_rescheduled`, `booking_cancelled_by_venue`). A new kind needs that CHECK widened: **one forward-only migration (0026)**, no new table, role or grant.
- Replay and idempotency: the reject route is already wrapped by the slice 33 replay, and a second reject of the same intent answers `PAYMENT_NOT_PENDING`; the event needs a dedupe key per payment so a redelivery writes one notification.
- The contract test T1-AC-066 forbids `slip_ref`, `slip_sha256`, `user_id` and `organization_id` in any response (slice 34 met it by dropping `slip_ref` from the staff queue).

## Goals
- `RejectSlip` enqueues an outbox event `payment.rejected` in the same transaction, with `user_id`, `booking_id`, `payment_id`, `amount_minor`, `currency` and the booking's `hold_expires_at` (null when none). Dedupe key `payment.rejected:<payment_id>`.
- A notification consumer turns it into a notification of kind `payment_slip_rejected` with that payload (identifiers, amount, deadline). It does **not** carry the staff's free-text reason.
- `GET /api/v1/bookings/{id}/payments`: the signed-in player's own payment intents of that booking, newest first. Item: `payment_id`, `status`, `amount{amount_minor,currency}`, `submitted_at` when set, `rejection_reason` on `failed` intents only. At most 50 items. Another player's booking, an unknown id and a staff-only caller all answer the same generic 404.
- Contract: operation `listBookingPayments`, schema `PlayerPayment`, the new notification kind in the enum; authorization matrix status line; change record (Extension 36); handoff.

## Non-goals and anti-goals
- No email, LINE or push (still in-app only), no notification text (the client renders it from kind and payload), no notification for slips that are accepted (the player already gets `booking_confirmed`).
- Anti-goal: the staff's reason must not be copied into the notifications table. It is free text and may contain a name or a bank detail; it would then live in a table nobody can edit or delete. It stays on the intent, where the player reads it on demand.
- Anti-goal: no `slip_ref`, no slip hash, no `verified_by`, no user or organization id in the new route (T1-AC-066).
- No change to who may reject, to the hold rules or to the refund path. A rejected slip does not extend the hold.

## Approaches
- **A. Event from `RejectSlip` plus a read route (recommended).** The event is written in the transaction that decides, so a notification can never be missed or sent for a rolled-back decision. Trade-off: one migration for the new kind; one existing test that asserts the outbox is empty after a rejection will need adapting.
- **B. Read route only.** No migration, no event. Trade-off: the player has to open the booking to find out; this is the gap we are fixing, so it only half solves it.
- **C. Notification written directly by the reject route.** No outbox. Trade-off: breaks the pattern that every notification comes from an outbox event (ADR-007), so retries, redelivery and the dedupe test do not apply, and a second consumer later (email, LINE) would need a second change.

I recommend A.

## Design (approach A)
- `payment.RejectSlip` loads the booking (it already holds the lock) and calls a new `enqueueRejected(ctx, tx, b, p)` next to `enqueueConfirmed`; event name `payment.rejected`, aggregate `booking`.
- `internal/notification`: `KindSlipRejected = "payment_slip_rejected"`, allow-list `booking_id, payment_id, amount_minor, currency, hold_expires_at`, registered for `payment.rejected` with the same handler as the other kinds (a missing or invalid user id is acknowledged and writes nothing).
- Migration `0026_notification_slip_rejected.sql`: drop and recreate the `kind` CHECK with the fourth value, forward-only; `rls_customer_test.sql` gets a check that the worker can insert the new kind and that the player reads it.
- Route in `player_routes.go` (or a small new file), `Authenticator`, `WithCustomerTx`, reading `payment_intents` where `booking_id = $1` through the customer policy; a booking the player does not own returns no rows, which is the same 404 as an unknown id (`notFoundOrDenied`).
- Contract operation and schema; `NotificationKind` enum widened; a contract test already walks the enum against the database check if one exists (to be confirmed while building).

## Constraints
- Stdlib only; one migration, no new role or grant, no dependency. Tests first and watched red; negative controls restored and diff-checked; `scripts/check.sh` exit 0 before wrap-up. A migration changed after being applied locally is refused, so the migration is written once.

## Left to the builder
Exact SQL, field order, the shape of the `hold_expires_at` null in the payload, which existing outbox assertion needs adapting, and whether `notFoundOrDenied` or a plain 404 fits the route (same bytes either way).

## Questions for approval
1. May this branch stack on the slice 34 branch (pull request against it), with **one new migration, 0026**, that only widens the notification `kind` check (no new table, role or grant), and stop to ask if anything else turns out to need a schema change?
2. Is it right that the notification carries only identifiers, amount and the hold deadline, and **not** the staff's free-text reason, which the player reads through the new route instead?
3. Is the read route right: `GET /bookings/{id}/payments`, only for the booking's own player (everyone else the same generic 404), newest first, at most 50, `rejection_reason` on failed intents only, never `slip_ref` or the slip hash?
