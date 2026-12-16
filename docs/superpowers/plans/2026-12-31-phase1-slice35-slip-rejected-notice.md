# Phase 1 slice 35 (Troops): slip-rejected notice and player payment read — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A player is told in-app when staff reject their slip, and can read their booking's payment intents (with the staff's reason on failed ones).

**Architecture:** `payment.RejectSlip` enqueues an outbox event `payment.rejected`; the notification package consumes it into a new kind `payment_slip_rejected` (identifiers, amount, hold deadline; never the reason). A read route lists the player's own intents through the customer role, which already holds the column grants. One forward-only migration widens the notification `kind` check.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice35-slip-rejected-notice-design.md` (approved: stacked on slice 34 branch, migration 0026 only, no reason in the notification, route shape as written there).

## Global Constraints
- No new dependency, role, grant or table; exactly one migration, `0026_notification_slip_rejected.sql`, written once (a migration changed after it was applied locally is refused).
- T1-AC-066: no `slip_ref`, `slip_sha256`, `verified_by`, `user_id`, `organization_id` in any response.
- The notification payload allow-list is `booking_id, payment_id, amount_minor, currency, hold_expires_at`; the staff's reason never enters `notifications`.
- Tests first and watched red; negative controls restored and diff-checked; `bash scripts/check.sh` exit 0; nothing committed or pushed until the user says so.

## Review Focus
- A rejection that is rolled back (for example a failed audit write) leaves no event: pinned in Task 1.
- Rejecting twice (second answers `PAYMENT_NOT_PENDING`) leaves one event and one notification: Task 1 and 2.
- A booking whose hold has already expired still rejects and notifies, with the deadline in the past: Task 1.
- Another player's booking, an unknown id and a malformed id answer the same generic 404: Task 3.
- A player with several failed intents sees newest first and only failed ones carry a reason: Task 3.

---

### Task 1: `payment.rejected` outbox event

**Files:**
- Modify: `backend/internal/payment/payment.go` (`RejectSlip`; new `enqueueRejected`)
- Test: `backend/internal/payment/integration_test.go` (add tests next to `TestPayment_RejectSlipFreesIntent`; adapt any existing assertion that no outbox event exists after a rejection, found by running the package)

**Interfaces:**
- Produces: outbox event `EventType "payment.rejected"`, `AggregateType "booking"`, `AggregateID` = booking id, `DedupeKey "payment.rejected:<payment_id>"`, payload JSON `{booking_id, user_id, payment_id, amount_minor, currency, hold_expires_at}` (`hold_expires_at` RFC 3339 UTC, always present because bookings always carry one).

- [ ] **Step 1: Write failing tests** `TestPayment_RejectSlipEnqueuesOneRejectedEvent` (after `RejectSlip`, exactly one `outbox_events` row with type `payment.rejected` for the booking, payload has the six keys with the booking's user, the intent's amount and the booking's `HoldExpiresAt`, and no `reason`, `rejection_reason`, `slip_ref` or `slip_sha256` key), `TestPayment_RejectTwiceKeepsOneEvent` (second call returns `ErrNotPending`, still one row), `TestPayment_RejectWithExpiredHoldStillEnqueues` (submit slip, then reject with the clock past the hold: row exists and its `hold_expires_at` is before now), `TestPayment_RejectRolledBackLeavesNoEvent` (run the reject inside a transaction the test rolls back: zero rows).
- [ ] **Step 2: Run** `cd backend && go test -p 1 -count=1 ./internal/payment -run 'RejectSlipEnqueues|RejectTwice|RejectWithExpired|RejectRolledBack'`. Expected: FAIL (no event).
- [ ] **Step 3: Implement** `enqueueRejected(ctx context.Context, tx pgx.Tx, b booking.Booking, p Intent) error` next to `enqueueConfirmed` and call it at the end of `RejectSlip` (load the booking with `booking.Load` after the lock; the audit record stays as is and runs first).
- [ ] **Step 4: Run** the four tests, then `go test -p 1 -count=1 ./internal/payment ./internal/platform/httpapi`. Expected: PASS; adapt, and list in the handoff, any existing test that asserted an empty outbox after a rejection.

### Task 2: migration 0026 and the notification consumer

**Files:**
- Create: `backend/migrations/0026_notification_slip_rejected.sql`
- Modify: `backend/internal/notification/notification.go`, `backend/internal/notification/notification_integration_test.go`, `backend/tests/sql/rls_notifications_test.sql`

**Interfaces:**
- Consumes: Task 1 event and payload.
- Produces: `const KindSlipRejected = "payment_slip_rejected"`; `Register` also registers `payment.rejected` with `handler(KindSlipRejected, slipRejectedFields, nil)`; `slipRejectedFields = []string{"booking_id", "payment_id", "amount_minor", "currency", "hold_expires_at"}`.

- [ ] **Step 1: Write failing tests** in the notification package: `TestNotify_RejectedSlipMakesOneRowWithoutTheReason` (use the world helpers: a booking with a submitted slip, `payment.RejectSlip` with reason `"blurry slip"`, drain; one row of kind `payment_slip_rejected` for the booking's player; payload keys are exactly the allow-list; the stored payload text does not contain the reason), `TestNotify_RejectedSlipRedeliveryMakesOneRow` (drain twice, requeue the event as `TestNotify_RedeliveryMakesOneRow` does), `TestNotify_ConfirmedAfterRejectedResubmissionMakesTwoRows` (reject, new intent and slip, verify: kinds rejected 1 and confirmed 1). In `rls_notifications_test.sql` add: the worker can insert kind `payment_slip_rejected`, the player reads it, and an unknown kind is still refused.
- [ ] **Step 2: Run** `go test -p 1 -count=1 ./internal/notification` and `bash scripts/db.sh test`. Expected: FAIL (kind refused by the check).
- [ ] **Step 3: Write the migration:** drop the `kind` check constraint of `notifications` (look up its generated name from `\d notifications`) and add one with the four kinds; header comment as in 0024 (forward-only, no grant change). Apply with `bash scripts/db.sh migrate`.
- [ ] **Step 4: Implement** the constant, field list and registration in `notification.go`; update the package comment's list of events.
- [ ] **Step 5: Run** the package tests and `bash scripts/db.sh test`. Expected: PASS.

### Task 3: player payment read, contract, records

**Files:**
- Create: `backend/internal/platform/httpapi/player_payment_routes.go`, `backend/internal/platform/httpapi/player_payment_integration_test.go`
- Modify: `backend/internal/platform/httpapi/player_routes.go` (one registration call from `registerPlayerRoutes`), `contracts/openapi/openapi-v1.json`, `CHANGELOG.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-35-waiver-extension.md` (Extension 36; migration 0026, no role or grant), `docs/OPERATIONS/PHASE_1_SLICE_35_HANDOFF.md`

**Interfaces:**
- Consumes: customer role's column grants on `payment_intents` (0020); `WithCustomerTx`, `notFoundOrDenied`, `database.IsUUID`.
- Produces: `registerPlayerPaymentRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool)`; `var maxBookingPayments = 50`; `GET /api/v1/bookings/:id/payments` answering `{"items":[{payment_id, status, amount{amount_minor,currency}, submitted_at?, rejection_reason? (failed only)}]}` newest first (`created_at DESC, id`). Contract operation `listBookingPayments` (200, 401, 404, default; `x-implemented: true`), schema `PlayerPayment`, `NotificationKind` enum with the fourth value.

- [ ] **Step 1: Write failing tests** (player world as in the player route tests): `TestPlayerPayments_ListsOwnIntentsNewestFirstWithReasonOnlyOnFailed` (reject the first slip with reason `"blurry slip"` through the staff route, create a new intent and submit: two items, newest `pending` without reason, older `failed` with it), `TestPlayerPayments_NoInternalFields` (body has none of `slip_ref`, `slip_sha256`, `verified_by`, `user_id`, `organization_id`, `verified_at`), `TestPlayerPayments_OtherPlayersUnknownAndMalformedIdsAnswerAlike` (same bytes for another player's booking, an unknown uuid and `not-a-uuid`; no token 401), `TestPlayerPayments_EmptyListForABookingWithoutIntents` (200 with `items: []`), `TestPlayerPayments_LimitFlagsNothingButCuts` (lower `maxBookingPayments` with `t.Cleanup`; items cut to the limit).
- [ ] **Step 2: Run** `go test -p 1 -count=1 ./internal/platform/httpapi -run TestPlayerPayments`. Expected: FAIL (404 route).
- [ ] **Step 3: Implement** the route: `Authenticator`, then `WithCustomerTx` selecting from `payment_intents WHERE booking_id = $1 ORDER BY created_at DESC, id LIMIT $2`; a booking that is not the caller's yields no intents, so existence is decided with a `SELECT 1 FROM bookings WHERE id = $1` in the same customer transaction (own bookings only by policy) and a miss goes to `notFoundOrDenied`; malformed ids are 404 before any query.
- [ ] **Step 4: Contract** operation, schema and enum; run `go test -p 1 -count=1 ./internal/contract ./internal/platform/httpapi`. Expected: PASS (T1-AC-066 included).
- [ ] **Step 5: Records and handoff:** change record, pointer line after the "Extension 35" line, backlog and gate rows, changelog bullet, authorization matrix status line, handoff (stacked on 34 and the chain; self-review; the adapted tests; controls, with any not pinned; limits).
- [ ] **Step 6: Gate:** `gofmt -l backend` empty; full `go test -race -p 1 -count=1 -v ./...` (base 567, none skipped); `-count=5 -race` on payment, notification, httpapi, contract; negative controls, each restored and diff-checked (event not enqueued; reason added to the payload; dedupe key removed; kind check not widened; route without the booking-ownership check; reason shown on all items; order reversed; limit ignored); `bash scripts/check.sh` exit 0; self-review; `wrap_up` asking to commit slice 35.
