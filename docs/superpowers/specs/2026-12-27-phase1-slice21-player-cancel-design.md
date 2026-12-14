# Phase 1 slice 21: player cancels a booking (design)

Status: awaiting approval, 2026-12-27. Touches ADR-013 (tenant isolation) and the money path (BR-004, refund request). Builds on slice 20 (actor mode). The owner chose scope A (cancel only) and approach X1 (a narrow migration 0022) on 2026-12-27. Reschedule by players and the staff refund routes are later slices.

## Intent and why
A signed-in player can cancel their own booking. An unpaid hold is released. A paid, confirmed booking is cancelled under its own cancellation policy and a refund request is created for staff to decide. The player sees what refund the policy gives before anything is final in the answer, and nobody else's booking can be touched.

## What I found (shapes the design)
- `payment.CancelBooking` already does the work (slice 3): held or awaiting payment releases the slot and cancels an unsent intent; confirmed needs the policy snapshot, calculates the refund (`refund.Calculate`, initiator customer), cancels, inserts a `requested` refund and writes audit events; a repeat returns the first result. It writes `bookings`, `booking_events`, `payment_intents`, `court_occupancy`, `refunds` and `audit_events`.
- Slice 20's actor-mode policies deny all access to `refunds` and `audit_events`, so it cannot run for a player today. `CancelBooking` also reads `refunds` (the live refund of the booking and the sum already refunded for the payment).
- The contract has `POST /bookings/{id}/cancel` (`CancelRequest {reason}`, `CancelResult {booking_status, refund_id?, refund?}`), `x-implemented: false`. It is one path for both audiences; staff cancellation (initiator venue, `bookings.manage`) is not built.
- Nothing approves or completes refunds over HTTP yet, so a requested refund waits.

## Goals
1. `POST /api/v1/bookings/:id/cancel`, any signed-in user, `Idempotency-Key` required, body `{reason}`.
2. The booking must be the caller's own, else 404 with the same body as an unknown id (no difference between "not yours" and "does not exist"), including for staff of the venue: staff cancellation is not this route.
3. Held, awaiting payment and confirmed bookings that have not started can be cancelled. A booking whose start has passed, or that is in any other state, is 409 (a repeat of a cancel that already succeeded returns the first result with 200).
4. The refund is the policy's, with initiator customer; a zero refund creates no row. The answer shows booking status, refund id and the calculated amount, percent, tier and explanation.
5. The database confines it: migration 0022 opens only what cancelling needs, for the caller's own booking.

## Non-goals
Reschedule by players; approve, reject or complete refund routes; staff or venue-initiated cancellation; partial cancellation; a player's list of refunds; notifications; any ledger entry (money posts only when staff complete a refund, later).

## Anti-goals
A player writing any refund that is not a `requested` customer cancellation refund of their own booking. A player reading or writing audit events. A player cancelling a booking after it started, or choosing the refund amount. A different answer for someone else's booking than for an unknown one.

## Constraints
Stdlib only; no new dependencies, role, toolchain or service. Applied migrations are not edited: 0022 replaces the 0021 policies it changes. `scripts/check.sh` green, tests first, negative controls, handoff and docs.

## Approaches considered
- **X1, chosen:** migration 0022 replaces the deny-all policies on `refunds` and `audit_events` with narrow ones; `CancelBooking` runs unchanged in actor mode. The database stays the last guard.
- X2: check ownership, then run cancel outside actor mode. No migration but the database no longer confines the player on this path.
- X3: a database function with elevated rights doing the whole cancel. Moves money logic into the database and is an architecture change; not chosen.

## Decisions I made (correct me)
1. **Migration 0022, actor mode only (backspin_app):** `refunds`: SELECT only rows of the caller's own bookings; INSERT only when the booking is the caller's own, `kind = 'cancellation'`, `initiator = 'customer'`, `status = 'requested'` and `requested_by` is the caller; UPDATE and DELETE denied. `audit_events`: INSERT only with `actor_type = 'user'`, `actor_id` the caller and an action and target that cancelling writes (booking cancel on the caller's own booking, refund request on a refund of the caller's own booking); SELECT, UPDATE and DELETE denied. All other tables keep their 0021 classification. 0022 drops the two old `*_customer_actor_all` policies and creates the new ones; the completeness test is updated so each table is still classified.
2. **Package `internal/player`:** `Cancel(ctx, userID, bookingID, reason)`: resolves the booking and its organization through the customer view (not the caller's or malformed: `ErrNotFound`), checks the start has not passed using the booking's start (else `ErrNotCancellable`, 409), then runs `payment.CancelBooking` in actor mode with initiator customer. The user id comes from the principal only.
3. **Reason:** required, trimmed, at most 500 characters (422 otherwise); it is stored in the refund and the audit event.
4. **Start check:** read before the cancel in the same transaction. A staff reschedule between the read and the cancel could move the start; accepted (the cancel is still of the caller's own booking and the policy calculation uses the stored start).
5. **Answers:** 200 for a new or repeated cancel (the contract names 200); errors as in slice 20 (generic 404, 409, 422; `Idempotency-Key` missing or malformed 400). The refund shown is the one calculated by `refund.Calculate`; on a repeat the result carries the refund id only (as `CancelBooking` returns), which I accept.
6. **Contract:** `cancelBooking` becomes `x-implemented: true`; description says this route cancels the caller's own booking and staff cancellation is separate.

## Left to the builder
Test names and fixtures; the exact predicates of the audit policy; how the SQL test enumerates actions; wording of change record and handoff.

## Questions for the owner
1. Approve migration 0022 as described (the first time a player's request can write a refund request and audit events).
2. Cancelling after the booking's start is refused with 409 (the alternative is to allow it with the policy's refund, normally zero).
3. A repeated cancel returns the first result without the calculated refund details, only the refund id.
