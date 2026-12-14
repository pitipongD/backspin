# Phase 1 slice 21: player cancels a booking Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A signed-in player cancels their own booking through `POST /api/v1/bookings/:id/cancel`; a paid booking gets a policy-based refund request; the database confines every write to the caller's own booking.

**Architecture:** Migration 0022 replaces the 0021 deny-all policies on `refunds` and `audit_events` with narrow actor-mode policies. `internal/player` gets `Cancel`, which resolves the booking through the customer view, refuses a started booking, and runs the existing `payment.CancelBooking` (initiator customer) in actor mode. One route, contract entry, config unchanged.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-27-phase1-slice21-player-cancel-design.md` (approved 2026-12-27: migration 0022, 409 after start, repeat returns first result with refund id only).

## Global Constraints

- No new dependency, DB role, toolchain change, architecture change or external service.
- Applied migrations are never edited: 0021 is committed, so 0022 drops and recreates the policies it changes.
- Tests first and watched red; every control restored; never claim a result without a run.
- API base `/api/v1`; unknown and not-yours are the same 404 body; `Idempotency-Key` header 8 to 128 chars (400 otherwise); body strict JSON ≤ 8 KiB; `reason` trimmed, 1 to 500 characters (422).
- Run Go tests with `-p 1`; env from `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh`; Docker CLI on PATH for `scripts/db.sh` and `scripts/check.sh`; macOS `sed -i ''`; no literal password-like strings in tests.
- Docs: change record Extension 22 (approver name and end date blank) plus pointer in the waiver file, backlog row, gate row, CHANGELOG, handoff `PHASE_1_SLICE_21_HANDOFF.md`, ADR-013 note, authorization matrix status line.

## Review Focus

1. A player cancels someone else's booking, or a staff member of the venue uses the route: 404, same bytes as an unknown id, nothing written, no denial audit event.
2. Cancelling after the start time: 409, nothing changed; repeating a cancel that already succeeded after the start: 200 with the first result.
3. Two parallel cancels of one confirmed booking: one booking cancelled, exactly one refund row.
4. Direct SQL in actor mode: refund with another initiator, another status, another requester, another user's booking, or any UPDATE/DELETE on refunds; audit insert with another actor or an unrelated action or target; any audit read: all refused.
5. Refund amount: the player cannot influence it (no amount field; unknown fields 400); a zero refund creates no row and the answer says so.

---

### Task 1: Migration 0022 and its SQL test

**Files:**
- Create: `backend/migrations/0022_player_cancel.sql`
- Modify: `backend/tests/sql/rls_customer_actor_test.sql`

**Interfaces:**
- Produces: in actor mode (`app.actor = 'customer'`, role `backspin_app`): `refunds` SELECT only where the booking belongs to `app.current_user_id()`; INSERT only when booking is the caller's, `kind = 'cancellation'`, `initiator = 'customer'`, `status = 'requested'`, `requested_by = app.current_user_id()`; no UPDATE or DELETE. `audit_events` INSERT only when `actor_type = 'user'`, `actor_id = app.current_user_id()` and either (`action = 'booking.cancel'`, `target_type = 'booking'`, target is the caller's booking) or (`action = 'refund.request'`, `target_type = 'refund'`, target is a refund of the caller's booking); no SELECT, UPDATE or DELETE. Policy names `<table>_customer_actor_<cmd>`. Other tables and the no-actor path unchanged.

- [ ] **Step 1: Extend `rls_customer_actor_test.sql` (red).** Seed a confirmed booking with a succeeded intent for each of two synthetic users, and a refund of user 1's booking. Assertions as `SET LOCAL app.actor = 'customer'` as user 1: INSERT of a valid requested customer cancellation refund for own booking succeeds; the same for user 2's booking, with `initiator = 'venue'`, with `status = 'approved'`, with `requested_by` of user 2, with `kind = 'late_payment'`: each raises insufficient_privilege (RLS violation); UPDATE and DELETE of own refund affect 0 rows or raise; SELECT of own refund returns 1 row and of user 2's refund 0 rows; audit INSERT for `booking.cancel` on own booking succeeds, on user 2's booking, with another `actor_id`, with `actor_type = 'system'`, with action `booking.complete`, with `refund.request` targeting user 2's refund: each refused; `SELECT count(*) FROM audit_events` returns 0 rows visible; UPDATE/DELETE of audit rows refused. No-actor and empty-actor staff path still reads and writes both tables. Move `refunds` and `audit_events` from `deny_all` to a new `own_scoped` list in the completeness check, which requires at least one restrictive policy on each and no restrictive `*` policy. Run `bash scripts/db.sh test`. Expected: FAIL (policies still deny).
- [ ] **Step 2: Write `0022_player_cancel.sql`.** Drop `refunds_customer_actor_all` and `audit_events_customer_actor_all`; create restrictive per-command policies as in Interfaces (SELECT, INSERT, UPDATE, DELETE each; actor-distinct OR rule form, same style as 0021). Run `bash scripts/db.sh migrate`, then `bash scripts/db.sh test`. Expected: all SQL files pass, the actor file prints `rls_customer_actor_test: all assertions passed`.
- [ ] **Step 3: Negative controls (each fails the SQL test, then restore):** refund INSERT rule without `initiator`; without the own-booking check; audit INSERT without the `actor_id` check; audit SELECT left open; refund UPDATE left open.

### Task 2: `player.Cancel`

**Files:**
- Modify: `backend/internal/player/player.go`
- Test: `backend/internal/player/cancel_integration_test.go`

**Interfaces:**
- Consumes: Task 1 policies; `payment.CancelBooking(ctx, tx, payment.CancelInput{BookingID, ActorID, Reason, Initiator: refund.Customer, Now}) (payment.CancelResult, error)`; `booking.Load`; `database.Pool.WithCustomerTx`, `WithActorTx`.
- Produces: `func (s *Service) Cancel(ctx context.Context, userID, bookingID, reason string) (payment.CancelResult, error)`; `var ErrNotCancellable = errors.New("player: booking can no longer be cancelled")` (booking started or not in a cancellable state); `ErrNotFound` for malformed, unknown or not-the-caller's id; `payment.ErrInvalidInput` for an empty or over-500-character trimmed reason.

- [ ] **Step 1: Write failing tests (compile red, `undefined: Cancel`)** using the existing `newWorld` helper: `TestCancel_HeldBookingIsReleasedAndNoRefund`; `TestCancel_ConfirmedBookingGetsARequestedCustomerRefundOfThePolicyAmount` (compare with `refund.Calculate` for the booking's snapshot; row has `requested_by` = caller, `initiator = 'customer'`); `TestCancel_ZeroRefundCreatesNoRow`; `TestCancel_RepeatReturnsTheFirstResultAndOneRefund`; `TestCancel_ParallelCancelsMakeOneRefund` (8 goroutines); `TestCancel_AnotherPlayersOrUnknownBookingIsNotFoundAndWritesNothing` (no audit, refund or status change); `TestCancel_AfterTheStartIsNotCancellableAndWritesNothing`; `TestCancel_RepeatAfterTheStartReturnsTheFirstResult`; `TestCancel_ReasonIsRequiredAndCapped`; `TestCancel_WritesCancelAndRefundAuditEventsForTheCaller`.
- [ ] **Step 2: Run, expect compile failure.** `go test -p 1 ./internal/player`.
- [ ] **Step 3: Implement `Cancel`.** Resolve organization and status through `WithCustomerTx` (query bookings by id; no row: `ErrNotFound`). Validate the reason before any write (`strings.TrimSpace`, rune length ≤ 500). In `WithActorTx` with the caller's tenant context: `booking.Load`; if status is held, awaiting_payment or confirmed and `b.Start` is not after `s.Now()`, return `ErrNotCancellable`; other states except cancelled return `ErrNotCancellable`; then `payment.CancelBooking`. A cancelled booking goes straight to `CancelBooking`.
- [ ] **Step 4: Run player and database tests.** `go test -race -p 1 ./internal/player ./internal/platform/database -count=3`. Expected: ok.
- [ ] **Step 5: Negative controls (each fails a named test, then restore):** actor mode not used; start check removed; initiator `venue`; ownership resolve skipped; reason cap removed.

### Task 3: Route, mapping and contract

**Files:**
- Create: `backend/internal/platform/httpapi/player_cancel_routes.go` (or extend `player_write_routes.go`)
- Modify: `backend/internal/platform/httpapi/staff_routes.go` (`serviceFailure`: `player.ErrNotCancellable` and `booking.ErrInvalidTransition` map to 409), `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go` if the contract test lists served operations
- Test: `backend/internal/platform/httpapi/player_cancel_routes_integration_test.go`

**Interfaces:**
- Consumes: `Service.Cancel`; helpers `idempotencyKey`, `decodeBody`, `writeFieldErrorStatus`, `serviceFailure`; harness `newWriterWorld`, `postKey`.
- Produces: `POST /api/v1/bookings/:id/cancel`, registered only when `AuthOptions.Player != nil`; 200 body `{booking_status, refund_id?, refund?: {amount: {amount_minor, currency}, percent, tier, explanation}}` (fields omitted when absent); no user or organization ids in any response.

- [ ] **Step 1: Write failing route tests:** 401 without a token; missing, short and long key 400; happy path for a held booking (status `cancelled`, booking view shows it) and for a confirmed booking (refund fields equal the policy calculation, row visible nowhere else in the response); unknown field (`amount`, `initiator`, `user_id`) 400; empty and 501-character reason 422; others', unknown, malformed and staff-of-venue attempts: 404 byte-identical, no denial audit event written; after-start 409; repeat 200 with `refund_id` and without `refund`; two parallel requests one refund row.
- [ ] **Step 2: Run, expect 404/405 failures.** `go test -p 1 ./internal/platform/httpapi -run PlayerCancel`.
- [ ] **Step 3: Implement the route and the mapping; mark `cancelBooking` `x-implemented: true` with the description from the design.** Run the package. Expected: ok, and `go test -p 1 ./internal/contract`.
- [ ] **Step 4: Negative controls:** user id accepted from the body; key check removed; `ErrNotCancellable` unmapped (500); response includes the organization id.

### Task 4: Docs and gate

**Files:** change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-27-phase-1-slice-21-waiver-extension.md` and pointer line (Extension 22) in `2026-11-30-phase-1-entry-gates-waiver.md`; `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `PHASE_1_SLICE_21_HANDOFF.md`, ADR-013 note, `docs/SECURITY/AUTHORIZATION_MATRIX.md`.

- [ ] **Step 1: Write the documents with the real numbers from the runs below.** Rulings to record: start check read before the cancel (a staff reschedule in between is accepted); refunds readable in actor mode only for own bookings (needed by `CancelBooking`); reason cap 500; repeat returns the refund id only; 0022 replaces rather than edits 0021; staff cancellation, reschedule and refund decision routes unbuilt, so a requested refund waits.
- [ ] **Step 2: Full gate.** `bash scripts/check.sh` expects exit 0; `go test -race -p 1 -count=1 -v ./...` expects 0 failed, 0 skipped (baseline 438 passed); SQL files unchanged in count (18); `go test -race -p 1 ./internal/platform/httpapi ./internal/player -count=5` ok.
- [ ] **Step 3: Self-review (no subagent unless asked), state it in the handoff, then wrap up and wait for "commit สไลซ์ 21".**

## Self-review

- Spec coverage: goals 1 to 5 map to Tasks 3, 3, 2, 3 and 1 and 2; non-goals untouched; the three owner answers map to Task 2 (start check), Task 3 (409, repeat 200) and Task 4 (ruling).
- Types: `ErrNotCancellable`, `Cancel` and `CancelResult` are named the same in Tasks 2 and 3.
- Proportion: the plan lists tests and signatures, not bodies.
