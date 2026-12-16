# Phase 1 slice 35 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice35-slip-rejected-notice`, **stacked on `phase1-slice34-staff-queues`** (pull request 39, on 38, 37, 36, 34; none merged); its pull request targets the slice 34 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-35-waiver-extension.md` (Extension 36). Design: `docs/superpowers/specs/2026-12-31-phase1-slice35-slip-rejected-notice-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice35-slip-rejected-notice.md`. Nothing committed or pushed when this was written.

## What was built
- `payment.RejectSlip` loads the booking and enqueues `payment.rejected` (payload: booking, user, payment, amount, currency, hold deadline; dedupe key `payment.rejected:<payment_id>`) after the audit record, in the same transaction.
- Migration `0026_notification_slip_rejected.sql`: the `notifications.kind` check gains `payment_slip_rejected`. Nothing else changes.
- `notification`: kind `KindSlipRejected`, allow-list `booking_id, payment_id, amount_minor, currency, hold_expires_at`, consumer registered for `payment.rejected`.
- `GET /api/v1/bookings/{id}/payments` (`httpapi/player_payment_routes.go`): the booking's own player; newest first; at most 50; `rejection_reason` on failed intents only; no slip reference, hash, verifier or ids of users or organizations. Others (another player, staff, unknown or malformed id) get the same plain 404. Contract: `listBookingPayments`, `PlayerPayment`, notification kind enum widened.
- Tests: 13 new (4 payment, 4 notification, 5 httpapi) and three added SQL assertions in `rls_notifications_test.sql` (the new kind is accepted for the owner and the worker, the player reads both rows; one existing row-count assertion changed from two to four for that reason). No existing Go test changed.

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` exit 0: **580 top-level passed (567 on the slice 34 base plus 13 new), 0 failed, 0 skipped**, 22 packages ok. `bash scripts/check.sh` and `-count=5 -race` results are recorded in the wrap-up of this build.
- Controls, each restored and diff-checked, that failed the intended tests: event not enqueued; staff reason put into the event; reason allowed through the notification allow-list (with the extra-field test); kind check not widened (the new tests and the SQL test failed before the migration); route order reversed; limit ignored; ownership check removed; slip reference added to an item; uuid pre-check removed.
- **Not pinned (did not fail):** removing the per-payment dedupe key from the event (a second rejection is already refused with `PAYMENT_NOT_PENDING`, so the key is defence in depth); showing `rejection_reason` on all items (only failed intents hold a reason, so the condition is redundant).
- Found while testing: my extra-field test first used event ids outside the pattern the suite's cleanup deletes, so a leftover event for a deleted user went dead and made `TestNotify_RedeliveryMakesOneRow` fail in the next run. Fixed by using ids the cleanup covers; the leftover row was deleted from the local database.

## Rulings made while building
1. Staff (even of the venue) calling the player route get the plain 404, not a 403 with a denial event: the route answers only the booking's player, as approved; staff read slips through the slice 34 queue.
2. The `payment.rejected` event is written even when the hold has already expired; the player then sees a deadline in the past. Cost if wrong: a notification about a booking that can no longer be paid.

## Not built, not verified
- **Not built:** email, LINE, push; notification text; a notification when a slip is merely received; paging of the intent list.
- **Not verified:** no independent review (self-review by the author); the staff's reason is shown to the player as typed, so staff should be told not to type personal data in it (a policy, not enforced here); the pull request is stacked and cannot merge before pull requests 34, 36, 37, 38 and 39.

## Decisions that can force rework
Whether the player should see the staff's free-text reason at all; delivery channels beyond in-app.
