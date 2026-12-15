# Phase 1 slice 32 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice32-player-notifications`, **stacked on `phase1-slice31-blackout-booking-conflicts`** (pull request 36, itself on slice 29, pull request 34; none merged); its pull request targets the slice 31 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-32-waiver-extension.md` (Extension 33). Design: `docs/superpowers/specs/2026-12-31-phase1-slice32-player-notifications-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice32-player-notifications.md`. Nothing committed or pushed when this was written.

## What was built
- **Migration 0024** `notifications` (applied to the **local database only**): kinds `booking_confirmed`, `booking_rescheduled`, `booking_cancelled_by_venue`; payload must be a JSON object; unique `(user_id, dedupe_key)`; row level security enabled and forced. Grants: worker INSERT; customer SELECT and UPDATE(`read_at`) on own rows; nothing for the app role; no delete. No new role.
- **Producers:** `payment.CancelBooking` queues `booking.cancelled` (held and confirmed branches, dedupe `booking.cancelled:<id>`, same transaction and row lock); `user_id` added to the `booking.confirmed` and `booking.rescheduled` payloads.
- **Consumers** (`internal/notification`, registered in `cmd/worker/main.go`): allow-listed payload, no user id stored, dedupe key `<event type>:<event id>`; player's own cancel writes nothing; an event without a valid `user_id` is acknowledged with no row. Because the worker may insert but not read, a duplicate is detected from the unique violation in a savepoint (`ON CONFLICT` needs read rights and failed with permission denied).
- **Routes** (`notification_routes.go`): `GET /api/v1/me/notifications[?unread=true]` (own rows, newest first, 50) and `POST /api/v1/me/notifications/{id}/read` (first read time kept; another player's or unknown id: generic 404). Contract: `listMyNotifications`, `markNotificationRead`, schema `Notification`.
- **Found by `scripts/check.sh`, not by my own runs:** the SQL completeness tests `rls_customer_actor_test.sql` and `rls_customer_test.sql` rejected the new table. Fixed by a restrictive policy `notifications_customer_actor_all` (API role denied in actor mode; the API role has no grant anyway) in 0024, `notifications` in the actor test's deny-all list, and in the customer test `notifications` as readable with an explicit check that only `read_at` is updatable. To change 0024 after applying it I dropped the table and its `schema_migrations` row in the **local** database and applied the corrected file again (the migration is unmerged; nothing else had used it).
- Tests: 5 in `payment` (cancel event and user id), 7 in `notification`, 7 in `httpapi`, 1 SQL file `rls_notifications_test.sql`. One existing assertion in `refund_integration_test.go` now ignores the new `booking.cancelled` event ("no confirmation event" is its intent).

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` exit 0: **546 top-level passed (527 on the slice 31 base plus 19 new), 0 failed, 0 skipped**, 22 packages ok (worker tests ran against the worker role). 20 SQL test files. `-count=5 -race` on notification, payment, booking, httpapi, contract: exit 0. `bash scripts/check.sh` exit 0 ("all local checks passed") after the SQL fixes below; the full Go run above was made before them and the SQL tests were rerun alone (all 20 passed).
- Controls, each restored and diff-checked, that failed the intended tests: SQL (customer select policy open, whole-table UPDATE grant, worker SELECT grant); producers (confirmed-branch event removed, `user_id` dropped); consumers (user id check removed, initiator filter removed, whole payload stored, duplicate not tolerated, after the redelivery test also asserted every event ends `processed`); routes (unread ignored, oldest first, limit raised, first read time overwritten, after the test moved the clock).
- **Not pinned (did not fail):** the customer UPDATE policy opened to `USING (true) WITH CHECK (true)` (the select policy already hides other rows); removing the cancel dedupe key (the repeated-cancel test passes because the second cancel is refused before it queues anything).
- First attempts that did not work: the first redelivery control passed until the test checked the event status; the first mark-read control passed until the test clock moved.

## Rulings made while building
1. Idempotency-Key on the read route is checked for shape only (400), as everywhere; the contract declares 422 because a shared contract test requires it for mutating operations, though it is never returned.
2. Worker duplicate handling uses a savepoint and the unique violation, not `ON CONFLICT` (worker has no read grant, by decision).
3. Event types other than the three still end `dead` with class `no_handler` (existing behaviour; unchanged).

## Not built, not verified
- **Not built:** email, LINE or push; notification text (the client renders it from kind and payload); a notification for a player's own cancel; unread count; delete; cleanup of old rows; DR-17 compensation.
- **Not verified:** no independent review (self-review by the author); delivery latency (worker poll interval is provisional); behaviour with the real worker process and a real browser; the pull request is stacked and cannot merge before pull requests 34 and 36.
- **Migration** is applied to the local database only; a deployment must run 0024.

## Decisions that can force rework
External channel and consent; DR-17 notice and compensation; whether the player should also be told about a staff reschedule.
