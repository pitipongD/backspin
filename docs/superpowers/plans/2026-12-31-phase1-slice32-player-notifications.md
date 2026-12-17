# Phase 1 slice 32: in-app notifications for players Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A player gets an in-app notification when their booking is confirmed, rescheduled, or cancelled by the venue, and can list and mark them read over HTTP.

**Architecture:** Producers (`payment.CancelBooking`, confirm, reschedule) put the player's `user_id` in outbox events, and cancel gets its first event. A new package `notification` registers outbox consumers in `cmd/worker` that insert rows into a new `notifications` table (migration 0024). Players read and mark their own rows through the existing customer database role.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice32-player-notifications-design.md` (approved: "อนุมัติ ทั้งสามข้อตามที่เสนอ", which **allows migration 0024** and stacking on the slice 31 branch; in-app only, three kinds, venue-initiated cancels only; queued events without `user_id` are acknowledged and ignored). Branch `phase1-slice32-player-notifications`, cut from `phase1-slice31-blackout-booking-conflicts` (PRs 34 and 36 unmerged); the pull request targets that branch.

## Global Constraints
- Exactly one new migration, `0024_notifications.sql`, forward-only, earlier migrations untouched. No new role, no dependency, no toolchain change, **no external service**. Anything beyond 0024 (another migration, a grant on `bookings` or `users` for the worker): stop and ask.
- Commit, push and PR only when the user asks (no per-task commits).
- Grants: `INSERT` on `notifications` to `backspin_worker`; `SELECT` and `UPDATE (read_at)` to `backspin_customer` for own rows (`user_id = app.current_user_id()`); nothing for `backspin_app`; no delete for anyone.
- Kinds: `booking_confirmed`, `booking_rescheduled`, `booking_cancelled_by_venue`. A cancel by the player writes no notification.
- Stored and returned payload holds identifiers, times and amounts only: **no email, phone or name, and no `user_id` or `organization_id`** (T1-AC-066 forbids them in responses). The client renders the text.
- Events without `user_id` in the payload are acknowledged with no row.
- Error codes and statuses through `domain_errors.go` and `x-domain-errors` when a new error is added (none expected: unknown and foreign ids answer the generic 404).
- Go tests `-p 1`; test env: `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh >/dev/null` then `cd backend` (it sets `TEST_DATABASE_WORKER_URL`; worker tests skip without it, so check they ran); Docker CLI on PATH for `scripts/db.sh` and `scripts/check.sh`. No password-like literals in tests. macOS BSD `sed -i ''`.
- Reply to the user in Thai. The final review is a self-review and says so.

## Review Focus
1. Player A never reads or marks player B's notification (SQL level in Task 1, HTTP level in Task 4).
2. A cancel that rolls back leaves no outbox event and no notification (Task 2).
3. Redelivery of the same event gives one row (Task 3).
4. The player's own cancel gives no notification (Task 3).
5. No personal data and no `user_id` in the stored or returned payload (Tasks 3 and 4).
6. A venue closure that cancels two bookings of two players makes one notification each (Task 3).

---

### Task 1: migration 0024 and its SQL test

**Files:**
- Create: `backend/migrations/0024_notifications.sql`, `backend/tests/sql/rls_notifications_test.sql`
- Modify: `backend/internal/platform/testdb/testdb.go` (clean `notifications` before the identity tables)

**Interfaces:**
- Produces: table `notifications(id uuid pk default gen_random_uuid(), user_id uuid not null references users(id) on delete cascade, kind text not null check in the three kinds, booking_id uuid not null, payload jsonb not null default '{}' (a JSON object), dedupe_key text not null, created_at timestamptz not null default now(), read_at timestamptz)`, unique `(user_id, dedupe_key)`, index `(user_id, created_at desc, id)`; row-level security enabled and forced.

- [ ] **Step 1: Write the SQL test** `rls_notifications_test.sql` in the style of `rls_refunds_test.sql` (synthetic users, rolled back): owner inserts rows for two users; as `backspin_worker` an insert works and a select, update and delete are denied; as `backspin_customer` with `app.user_id` set to user 1, only user 1's rows are visible, `UPDATE notifications SET read_at = now()` changes only own rows (other user's row unchanged), updating `kind` or `payload` is refused by privilege, delete and insert are refused, a second insert with the same `(user_id, dedupe_key)` is refused for the owner; `backspin_app` can do nothing on the table; `kind` outside the three values and a non-object payload are refused.
- [ ] **Step 2: Run, expect FAIL** (`bash scripts/db.sh` applies migrations and runs SQL tests as `scripts/check.sh` does; the new test fails because the table does not exist).
- [ ] **Step 3: Write the migration** with the table, constraints, policies (`FOR INSERT TO backspin_worker WITH CHECK (true)`; `FOR SELECT` and `FOR UPDATE TO backspin_customer USING/WITH CHECK (user_id = app.current_user_id())`) and exactly the grants in Global Constraints. Add the table to the test cleanup.
- [ ] **Step 4: Run, expect PASS**; then the other SQL tests (they must stay green).
- [ ] **Step 5: Controls** (apply a broken statement by hand with `scripts/db.sh psql`, run the SQL test, restore, check the final state): customer policy without the user condition; `UPDATE` granted on the whole table; worker granted `SELECT`; each must fail the SQL test, otherwise say so.

### Task 2: producers

**Files:**
- Modify: `backend/internal/payment/refund.go` (`CancelBooking`), `backend/internal/payment/payment.go` (`enqueueConfirmed`), `backend/internal/booking/reschedule.go`
- Test: `backend/internal/payment/cancel_event_integration_test.go` (new); adjust any existing test that asserts a payload exactly.

**Interfaces:**
- Produces: outbox event `booking.cancelled` (aggregate `booking`, dedupe key `booking.cancelled:<booking id>`), payload `{booking_id, user_id, court_id, starts_at, ends_at, initiator, refund_id, refund_amount_minor}` (`refund_id` empty and amount 0 when none owed); `user_id` added to the `booking.confirmed` and `booking.rescheduled` payloads.

- [ ] **Step 1: Write failing tests:** `TestCancelEvent_VenueCancelOfAConfirmedBookingQueuesOneEventWithTheRefund`, `TestCancelEvent_CustomerAndHeldCancelsQueueTheirEventsWithTheInitiator`, `TestCancelEvent_RepeatedCancelQueuesNoSecondEvent`, `TestCancelEvent_AFailedCancelQueuesNothing` (a confirmed booking whose payment is gone, as in the slice 31 rollback test), `TestEvents_ConfirmedAndRescheduledCarryTheUserId`.
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement** the enqueue in the three branches of `CancelBooking` (the booking lock is already held; same transaction) and the `user_id` additions.
- [ ] **Step 4: Run, expect PASS**; then `go test -race -p 1 -count=1 ./internal/payment ./internal/booking`.
- [ ] **Step 5: Controls:** enqueue outside the success path; dedupe key removed; `user_id` dropped from the confirmed payload; each must fail a test.

### Task 3: consumers

**Files:**
- Create: `backend/internal/notification/notification.go`, `backend/internal/notification/notification_integration_test.go`
- Modify: `backend/cmd/worker/main.go`

**Interfaces:**
- Consumes: `outbox.Registry.Register(eventType, consumer string, h outbox.Handler)`, `outbox.NewWorker`, `testdb.OpenWorker`.
- Produces: `const (KindConfirmed = "booking_confirmed"; KindRescheduled = "booking_rescheduled"; KindCancelledByVenue = "booking_cancelled_by_venue")`; `func Register(reg *outbox.Registry) error` (consumer name `notifications`).

- [ ] **Step 1: Write failing tests** (real bookings and payments through the existing helpers, then `Worker.RunOnce` on the worker pool): `TestNotify_ConfirmedRescheduledAndVenueCancelEachMakeOneRow`, `TestNotify_PlayersOwnCancelMakesNone`, `TestNotify_RedeliveryMakesOneRow` (clear the inbox row and reprocess, or process the same event twice), `TestNotify_EventWithoutUserIdIsAcknowledgedWithNoRow`, `TestNotify_PayloadHoldsNoPersonalDataAndNoUserId`, `TestNotify_ClosureCancellingTwoBookingsNotifiesBothPlayers` (use `payment.CloseCourtCancellingBookings`), `TestNotify_HandlerFailureLeavesTheEventToBeRetried` (a handler error is not swallowed).
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement** `Register` and the three handlers: parse the payload, require `user_id`, build the stored payload from an allow-list of fields (`booking_id`, `court_id`, `starts_at`, `ends_at`, plus `from_*`, `to_*` and `reschedule_no` for a reschedule, `refund_id` and `refund_amount_minor` for a cancel), `INSERT ... ON CONFLICT (user_id, dedupe_key) DO NOTHING` with dedupe key `<event type>:<event id>`. Register in `cmd/worker/main.go` and update its comment.
- [ ] **Step 4: Run, expect PASS**; then `go test -race -p 1 -count=1 ./internal/notification ./internal/platform/outbox`.
- [ ] **Step 5: Controls:** `user_id` check removed; initiator filter removed; the allow-list replaced by the whole payload; `ON CONFLICT` removed; each must fail a test.

### Task 4: routes and contract

**Files:**
- Create: `backend/internal/platform/httpapi/notification_routes.go`, `backend/internal/platform/httpapi/notification_integration_test.go`
- Modify: `backend/internal/platform/httpapi/staff_routes.go` (one registration call), `contracts/openapi/openapi-v1.json`

**Interfaces:**
- Consumes: `WithCustomerTx`, `Authenticator`, `idempotencyKey`, `writeError`.
- Produces: `GET /api/v1/me/notifications?unread=true` answering `{items:[Notification]}` (own rows, newest first, at most 50); `POST /api/v1/me/notifications/{id}/read` answering the `Notification` (Idempotency-Key; first read time kept on a repeat; another player's or an unknown id: the generic 404). `Notification` is `{id, kind, booking_id, payload, created_at, read_at}`.

- [ ] **Step 1: Write failing tests:** `TestNotifications_PlayerListsOnlyOwnNewestFirst`, `TestNotifications_UnreadFilterAndLimit`, `TestNotifications_MarkReadKeepsTheFirstTime`, `TestNotifications_AnotherPlayersAndUnknownIdsAre404WithTheSameBody`, `TestNotifications_NeedASignedInUserAndAnIdempotencyKey`, `TestNotifications_ResponsesHoldNoUserOrOrganizationFields`, `TestNotifications_StaffTokenSeesOnlyTheirOwnPlayerRows` (a staff member who is also a player reads only rows where they are the player).
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement** the two handlers on the customer transaction (`UPDATE ... SET read_at = coalesce(read_at, now()) WHERE id = $1 RETURNING ...`; zero rows is 404); contract operations `listMyNotifications`, `markNotificationRead`, schema `Notification`, `x-implemented: true`.
- [ ] **Step 4: Run, expect PASS**; then `go test -p 1 -count=1 ./internal/contract ./internal/platform/httpapi`.
- [ ] **Step 5: Controls:** list without the unread filter honoured; mark-read overwriting the first time; query without ordering by newest; cross-player id returning 200 (drop the policy by hand is Task 1's control, here drop the `WHERE` user condition if one exists in SQL, else report that RLS alone enforces it); contract operation removed; each must fail a test.

### Task 5: records, gate, self-review

**Files:** change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-32-waiver-extension.md` (Extension 33; approver name and end date blank; quotes "เลือก B เขียนเอกสารออกแบบสไลซ์ 32", "อนุมัติ ทั้งสามข้อตามที่เสนอ", "ดำเนินการ"; **names migration 0024, the two grants and that no role is new**; says in-app only and DR-17's notice is met in the app only; no external channel), pointer line in the waiver file, rows in `PHASE_1_BACKLOG.md` and `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md` status line, `docs/ARCHITECTURE` or ADR-007 note if the worker section lists handlers (check with grep), handoff `docs/OPERATIONS/PHASE_1_SLICE_32_HANDOFF.md` (what built; real runs and numbers; controls including any that did not fail; rulings; migration applied to the local database only; other event types still go dead with `no_handler` as before; no external channel, no preferences, no staff notices; stacked on 34 and 36; no independent review).

- [ ] **Step 1:** write the records (numbers only from real runs).
- [ ] **Step 2:** `bash scripts/check.sh` exit 0; `go test -race -p 1 -count=1 -v ./...` all pass (count against 527 on the slice 31 base; confirm the worker tests ran, not skipped); `-count=5 -race` on notification, payment, httpapi, contract; `gofmt -l backend` empty.
- [ ] **Step 3:** self-review of the branch diff as a separate pass against Review Focus; fix any finding test-first and record it.
- [ ] **Step 4:** `wrap_up` asking whether to commit slice 32; do not commit, push or open a PR until asked.
