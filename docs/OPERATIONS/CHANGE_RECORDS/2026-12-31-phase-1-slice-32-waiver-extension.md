# Change record: Extend the Phase 1 entry-gate waiver to slice 32 (in-app notifications for players)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirements T1-REQ-017 (notifications), DR-17 (notice of a venue-initiated cancellation); design `docs/superpowers/specs/2026-12-31-phase1-slice32-player-notifications-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice32-player-notifications.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_32_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 32"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": migration 0024 allowed and stacked on the slice 31 branch; in-app only, three kinds, venue-initiated cancels only, no external channel; queued events without a user are acknowledged and ignored, the worker gets no read grant on bookings) and told me to execute the plan inline ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration 0024 (one, approved):** table `notifications` (kind, booking id, payload object, dedupe key, read time), unique `(user_id, dedupe_key)`, row level security enabled and forced. **Grants:** `backspin_worker` INSERT only; `backspin_customer` SELECT and UPDATE of `read_at` only, on own rows; nothing for `backspin_app`; no delete for anyone. **No new database role.**
- **Producers:** `payment.CancelBooking` queues `booking.cancelled` (initiator, refund id and amount) in the cancelling transaction; `booking.confirmed` and `booking.rescheduled` payloads gain `user_id`.
- **Consumers:** new package `internal/notification`, registered in `cmd/worker`. Booking confirmed, booking rescheduled and booking cancelled **by the venue** each write one row for the player; a player's own cancel writes none. The payload is an allow-list of identifiers, times and amounts (no names, contact details or user id). A queued event without a user id is acknowledged and ignored.
- **Routes:** `GET /api/v1/me/notifications` (own rows, newest first, at most 50, `unread=true`) and `POST /api/v1/me/notifications/{id}/read`. Contract updated.
- **No dependency, external service or new role.**

## Why
A player whose booking the venue cancelled (slice 31 closures and staff cancels) had no way to learn it in the product.

## Impact and risk
This meets the DR-17 notice in-app only; no email, LINE or push is sent, so a player who does not open the app is not reached. DR-17 compensation and platform limits remain open. Event types other than the three still go dead with class `no_handler`. Redelivery writes one row (inbox plus unique key).

## Follow-up
Enter approver name and end date; an external channel and its consent rules; the pull request is stacked on slice 31 (pull request 36, itself on pull request 34).
