# Phase 1 slice 41 (Troops): repeat of a keyed write after its stored answer expired — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** For each money-moving keyed write route (and cancel and reschedule), a test through the real replay wrapper that ages the stored answer, runs the expiry job, repeats the same key and body, and records what happened; the results go in a table in the handoff.

**Architecture:** Tests only, in `backend/internal/platform/httpapi`, on the existing worlds (`writerWorld`, `staffWorld`, `refundWorld`, `staffCancelWorld`, `rescheduleWorld`, `blackoutWorld`) with one shared helper. No production code, migration or contract change.

**Tech Stack:** Go 1.27.4, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice41-replay-expiry-money-routes-design.md` (approved: tests only, stacked on slice 39; stop and report, do not fix, on a real defect; scope: seven money routes plus cancel and reschedule required, the other five where the worlds reach them; decision rule: a second effect on a money route is reported and not pinned, on a non-money route pinned under a name that says so and listed as a finding).

## Global Constraints
- No production file is modified (`git diff --stat` shows only `*_test.go` and docs); no migration, grant, contract or dependency. Stop and ask if that must change.
- Every repeat uses the **same key and the same body** as the first request, after the stored row was aged past `replay.Window` as the database owner and `replay.Expire` ran through `testdb.OpenWorker`.
- A repeat is judged by **state read from the database** (counts of intents, ledger transactions, refunds and their status, outbox events, bookings, blackouts as relevant), not only by the answer.
- A test is first run with a deliberately wrong assertion (or before its helper exists) to see it fail; one negative control per group: the `replay.Expire` call removed, so the repeat is a replay and the "ran again" check fails; and for one route a throw-away weakening of a service guard, restored and diff-checked.
- `bash scripts/check.sh` exit 0; nothing committed or pushed until the user says so. No waiver extension (tests only; no scope or migration change): the handoff says so.

## Review Focus
- A money route that does something twice is **not pinned**; it is reported first, with the steps: Tasks 2 and 3.
- A different answer with the same effect (for example `already_verified` after `verified`) is pinned as that, not as "identical": Task 2.
- The repeat really reached the service (status and body differ from a replay, `Idempotent-Replay` header absent): Task 1 helper.
- Routes the worlds cannot reach are named as not examined in the handoff, never silently dropped: Task 4.

---

### Task 1: helper, intent, slip and cancel

**Files:**
- Create: `backend/internal/platform/httpapi/replay_expiry_integration_test.go`
- Read first: `player_write_routes_integration_test.go` (`writerWorld`), `staff_cancel_integration_test.go` (`staffCancelWorld`), `idempotent_integration_test.go` (the `keyed` type and `send`).

**Interfaces:**
- Produces: `func expireStoredAnswers(t *testing.T, env *testdb.Env)` (ages every row of `idempotent_responses` to 25 hours old as the owner, then runs `replay.Expire(ctx, worker, replay.Window, replay.Batch, replay.MaxRounds)` through `testdb.OpenWorker(t)`, and fails the test if rows remain); `func countRows(t, env, query string, args ...any) int` for the state checks.
- Consumes: the worlds' own request helpers (`postP`, `send`) and token fields.

- [ ] **Step 1: Write failing tests** `TestReplayExpiry_PaymentIntentRepeatReturnsTheActiveIntent` (first POST `/payment-intents` creates an intent; in window the repeat replays; after expiry the repeat answers 200 or 201 with the **same intent id** and the table holds one active intent), `TestReplayExpiry_SlipRepeatWithTheSameSlipChangesNothing` (same slip; the intent stays `pending`, one slip, no second audit or outbox row beyond the first), `TestReplayExpiry_CancelRepeatDoesNotRefundTwice` (a paid booking cancelled by the player: after expiry the repeat is refused with a state error or answers the same cancellation, and the refund rows and ledger transactions are unchanged). Each also asserts the repeat was **not** a replay (header absent).
- [ ] **Step 2: Run** `cd backend && go test -p 1 -count=1 ./internal/platform/httpapi -run TestReplayExpiry`. Expected: FAIL (undefined helper) and then, with the helper, the assertions are first checked against a deliberately wrong expectation to see them fail.
- [ ] **Step 3: Implement** the helper and fix each test to assert the observed, correct behaviour. If a money route doubles an effect, do not pin: record it (route, steps, what doubled) in the ledger of findings and continue.
- [ ] **Step 4: Run** the group. Expected: PASS for everything pinned.
- [ ] **Step 5: Controls:** remove the `replay.Expire` call from the helper (the "not a replay" assertions must fail); one throw-away weakening of a guard in `payment.CreateIntent` (for example skip the active-intent lookup) that makes the intent test see two intents, restored and diff-checked.

### Task 2: staff payment routes

**Files:** Modify `replay_expiry_integration_test.go`. Read first: `staff_helpers_integration_test.go` (`staffWorld`), the verify and reject tests in `staff_routes_integration_test.go`.

- [ ] **Step 1: Write failing tests** `TestReplayExpiry_VerifyRepeatAnswersAlreadyVerifiedWithoutASecondEffect` (first verify returns `verified`; after expiry the repeat answers `already_verified` or the equivalent, status 200; the booking is `confirmed` once, one ledger transaction for the payment, one `booking.confirmed` outbox event), `TestReplayExpiry_RejectSlipRepeatIsRefusedAndWritesNothing` (the repeat fails with the not-pending state error; the intent stays `failed`; one `payment.rejected` event and one notification).
- [ ] **Step 2: Run** the two tests. Expected: FAIL first, then PASS after the helper use is right.
- [ ] **Step 3: Implement** and read the database state after the repeat as in Global Constraints.
- [ ] **Step 4: Control:** a throw-away edit of `VerifySlip` so the `succeeded` case no longer returns early (the second ledger transaction must be seen by the test), restored and diff-checked.

### Task 3: refund routes

**Files:** Modify `replay_expiry_integration_test.go`. Read first: `refund_routes_integration_test.go` (`refundWorld`).

- [ ] **Step 1: Write failing tests** `TestReplayExpiry_RefundApproveRepeatChangesNothing`, `TestReplayExpiry_RefundRejectRepeatChangesNothing`, `TestReplayExpiry_RefundCompleteRepeatPostsNoSecondLedgerTransaction` (after expiry the repeat of complete answers success without a second `refund` ledger transaction; approve and reject repeats are refused or no-ops, the refund status unchanged, no second approval row or audit event).
- [ ] **Step 2: Run** them. Expected: FAIL first, then PASS.
- [ ] **Step 3: Implement.** If approve or reject repeat does something twice, stop pinning that route and report.
- [ ] **Step 4: Control:** a throw-away edit of `CompleteRefund` removing the `completed` early return (the test must see two ledger transactions or an error), restored and diff-checked.

### Task 4: reschedule and the other five routes; findings

**Files:** Modify `replay_expiry_integration_test.go`. Read first: `staff_reschedule_integration_test.go`, `blackout_integration_test.go`, `staff_routes_integration_test.go` (check-in, complete, no-show).

- [ ] **Step 1: Required:** `TestReplayExpiry_RescheduleRepeatDoesNotMoveTheBookingTwice` (same target slot; after expiry the repeat is refused for the slot or answers the same, and the reschedule count and occupancy are unchanged; if it moves a booking twice, report).
- [ ] **Step 2: Where the worlds reach them with little setup:** check-in, complete, no-show (a repeat meets the booking's state machine), blackout lift (already lifted), blackout create (a repeat of the same span: pin whatever happens under a name that says it, for example `…RepeatAfterExpiryMakesASecondBlackout` if so). Anything not reached is written in a list "not examined" with the reason.
- [ ] **Step 3: Run** the whole group and the full file. Expected: PASS for everything pinned.

### Task 5: records and gate

**Files:** Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`; Create `docs/OPERATIONS/PHASE_1_SLICE_41_HANDOFF.md`.

- [ ] **Step 1:** Handoff with the **results table** (route; what the repeat did; second effect yes or no; same or different answer; pinned by which test or not pinned and why), the findings first, the not-examined list, controls (with any not pinned), the rulings, limits (a repeat was tested with one body per route; other states of the booking not enumerated; the window is still provisional), and that no production file changed. Records: changelog bullet, backlog and gate rows (no waiver extension, stated).
- [ ] **Step 2: Gate:** `gofmt -l backend` empty; `git diff --stat` shows only tests and docs; full `go test -race -p 1 -count=1 -v ./...` (base 596, none skipped, none failing); `-count=5 -race` on `httpapi`; `bash scripts/check.sh` exit 0; self-review; `wrap_up` asking to commit slice 41, naming first any money-route finding.
