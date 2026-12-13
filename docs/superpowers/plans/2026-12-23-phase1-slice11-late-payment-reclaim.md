# Phase 1 Slice 11 (Troops): Late-Slip Re-claim Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A slip verified after its hold expired confirms the booking when the booking has not started and its slot is still free; otherwise the existing refund path stands.

**Architecture:** `payment.VerifySlip` tries a guarded re-claim inside its own transaction. The database allows `expired → confirmed` only through a trigger condition (succeeded payment + open `late_payment` exception); Go supplies `occupancy.Reclaim` (re-validated insert) and `booking.Reclaim`. The sweeper is reordered (lock booking first, `SKIP LOCKED`) so it cannot deadlock with a verification.

**Tech Stack:** Go 1.27.4, pgx v5, PostgreSQL 18, standard library only (no new dependencies).

**Spec:** `docs/superpowers/specs/2026-12-23-phase1-slice11-late-payment-reclaim-design.md`

## Global Constraints

- No new dependencies, no toolchain change, no new external service (CLAUDE.md).
- Cut-off: re-claim only while `now < booking.starts_at`; no maximum lateness. Price: the paid amount (intent amount = booking total), no re-pricing.
- `booking_transition_allowed` and the Go `transitions` table are NOT changed (a test keeps them equal; `expired` stays terminal in both).
- No new privileges are needed: `backspin_app` already may insert `court_occupancy`, clear `hold_expires_at`, and `UPDATE (status, resolved_at, resolution)` on `payment_exceptions` (migration 0012 lines 116–118). The slice adds no grant.
- Lock order is always booking, then payment intent. Test values are synthetic; never print `.env`.
- Commits: none in this plan. The user asks for the commit. Work on branch `phase1-slice11-late-payment-reclaim` cut from the tip of `phase1-slice10-availability-grid` (PRs #10 and #11 are unmerged). The design doc is untracked and travels with the branch.
- Test env: export `TEST_DATABASE_URL`, `TEST_DATABASE_WORKER_URL`, `TEST_DATABASE_OWNER_URL` from `.env` without printing it; apply migrations with `bash scripts/db.sh migrate` from the repo root; full gate is `bash scripts/check.sh`.

## Review Focus

- `now` exactly equal to `starts_at` → not re-claimable (boundary), `late_receipt`.
- Booking `cancelled` (or `rejected`) before a late verification → never revived; receipt ledgered, exception open.
- Court suspended, venue unpublished, or operating hours changed after booking → `late_receipt`.
- Another booking immediately before the slot, inside the turnover buffer → conflict, `late_receipt`.
- Two parallel verifications of the same late intent → one `confirmed_late`, one `already_verified`; one confirmation event.
- A failed re-claim attempt must not poison the verification transaction (savepoint), and must not leave a half-inserted occupancy row.
- Existing test `TestPayment_T1_AC_137_LateSlipAfterExpiryNeverConfirms` encodes the old behaviour for a future free slot and must change (Task 4).

---

### Task 1: Trigger guard (migration 0017) and SQL tests

**Files:**
- Create: `backend/migrations/0017_reclaim_guard.sql`
- Create: `backend/tests/sql/reclaim_guard_test.sql`

**Interfaces:**
- Produces: `bookings_guard()` accepts `expired → confirmed` iff the booking has a `payment_intents` row with `status = 'succeeded'` AND a `payment_exceptions` row `kind = 'late_payment' AND status = 'open'` for such an intent. Every other rule of the function is unchanged. `booking_transition_allowed` is untouched.

- [ ] **Step 1: Write the failing SQL test** `reclaim_guard_test.sql` in the style of `scheduled_jobs_test.sql` (synthetic org/venue/court/booking rows inserted as the owner, `BEGIN … ROLLBACK`, `DO $$ … ASSERT/RAISE` blocks). Cases, each as its own block, each setting a booking to `expired` (insert directly with status `expired`, or move through allowed states) then attempting `UPDATE bookings SET status = 'confirmed'`:
  - accepted: succeeded intent + open `late_payment` exception;
  - refused (expect the exception text `is not allowed`): no intent; pending intent; succeeded intent but no exception; succeeded intent with a `resolved` exception; exception open but intent `pending`; exception of an intent that belongs to a different booking;
  - refused: `expired → cancelled`, `expired → awaiting_payment` even with the full evidence;
  - `SELECT booking_transition_allowed('expired','confirmed')` is false.
- [ ] **Step 2: Run to verify it fails.** Run: `bash scripts/check.sh` (or the SQL test runner it calls for this file only). Expected: the accepted case fails with "transition expired -> confirmed is not allowed".
- [ ] **Step 3: Write the migration.** `CREATE OR REPLACE FUNCTION bookings_guard()` copying the 0009 body; in the `NEW.status <> OLD.status` branch, replace the plain table check with: allowed if `booking_transition_allowed(OLD.status, NEW.status)` OR (`OLD.status = 'expired' AND NEW.status = 'confirmed' AND EXISTS (SELECT 1 FROM payment_exceptions e JOIN payment_intents p ON p.id = e.payment_id AND p.organization_id = e.organization_id WHERE p.booking_id = OLD.id AND p.status = 'succeeded' AND e.kind = 'late_payment' AND e.status = 'open')`). Keep the trigger itself. The function must read the two tables as the invoking role: confirm `backspin_app` and `backspin_worker` can SELECT both (they can); do not make it `SECURITY DEFINER`.
- [ ] **Step 4: Apply and run.** Run: `bash scripts/db.sh migrate` twice (second run skips) then the SQL test. Expected: all blocks pass. Also run `go test ./internal/booking -run Transition` and confirm the table-equality test still passes.
- [ ] **Step 5: Negative control.** Temporarily drop the `e.status = 'open'` condition from the migration function (re-apply into the test database); the "resolved exception" block must fail. Restore.

### Task 2: `occupancy.Reclaim`

**Files:**
- Modify: `backend/internal/occupancy/occupancy.go`
- Test: `backend/internal/occupancy/reclaim_integration_test.go` (new; copy the setup helpers of the existing occupancy integration tests)

**Interfaces:**
- Produces:
  - `type ReclaimInput struct { CourtID, SourceID string; Start, End time.Time }`
  - `func Reclaim(ctx context.Context, tx pgx.Tx, in ReclaimInput) error`
  - Errors reuse `ErrCourtNotBookable`, `ErrSlotUnavailable`, `ErrSourceConflict`, `*PolicyError{Reason: "outside_hours"}`.
- Consumes: the court/venue/policy query and padding logic of `CreateHold` (lines ~88–180). Extract the shared "load court status, venue status, timezone and policy under `FOR SHARE OF c`" part into an unexported helper used by both, rather than copying it.

- [ ] **Step 1: Write failing tests** (all assert on `court_occupancy` rows): free slot → one row `[start, end+buffer)` with `hold_expires_at IS NULL`; slot overlapped by a live hold of another source → `ErrSlotUnavailable`, no row; overlapped only by a buffer of a neighbouring booking → `ErrSlotUnavailable`; covered by a blackout row → `ErrSlotUnavailable`; court `suspended` → `ErrCourtNotBookable`; venue `draft` → `ErrCourtNotBookable`; unknown court → `ErrCourtNotBookable`; hours that no longer cover the slot → `*PolicyError` with `outside_hours`; the same `SourceID` already has a row → `ErrSourceConflict`; a start in the past is NOT rejected here (the caller owns the cut-off).
- [ ] **Step 2: Run to verify they fail.** Run: `go test ./internal/occupancy -run Reclaim -count=1`. Expected: build failure `undefined: Reclaim`.
- [ ] **Step 3: Implement `Reclaim`** with the helper extraction; no `ValidateRequest`, no expired-hold cleanup (an expired hold row of another source would be deleted by `CreateHold`; here an overlapping expired row is deleted the same way, so copy that DELETE for overlapping expired holds only, keeping behaviour identical to a fresh hold). Exclusion violation `23P01` → `ErrSlotUnavailable`, `23505` → `ErrSourceConflict`.
- [ ] **Step 4: Run to verify they pass.** Run: `go test ./internal/occupancy -count=1`. Expected: all pass including the existing `CreateHold` tests (the extraction must not change them).
- [ ] **Step 5: Negative control.** Remove the operating-hours call; the hours test must fail. Restore.

### Task 3: `booking.Reclaim`

**Files:**
- Modify: `backend/internal/booking/booking.go` (add `Reclaim` and errors; keep the guard-free `CanTransition` untouched)
- Test: `backend/internal/booking/reclaim_integration_test.go` (new; use `testfixture` as in `integration_test.go`)

**Interfaces:**
- Consumes: `occupancy.Reclaim`, `occupancy.ReclaimInput` (Task 2); the migration 0017 guard (Task 1); `ConfirmPaid`, `load`, `event`, `apply`.
- Produces:
  - `var ErrReclaimTooLate`, `var ErrReclaimNotAllowed` (errors.New, messages prefixed `booking:`)
  - `func Reclaim(ctx context.Context, tx pgx.Tx, bookingID string, verifier *string, now time.Time) error` — caller already holds the booking lock (it re-loads with lock anyway). Behaviour:
    1. status not `awaiting_payment` or `expired` → `ErrReclaimNotAllowed`; `!now.Before(starts_at)` → `ErrReclaimTooLate`.
    2. `awaiting_payment`: `UPDATE court_occupancy SET hold_expires_at = NULL WHERE source_type='booking' AND source_id=$1`; if it affected one row call `ConfirmPaid`; if it affected zero rows fall through to step 3.
    3. Under a savepoint (`tx.Begin(ctx)`, rolled back on any error, committed on success; same pattern as `moveInSavepoint` in `reschedule.go`): `occupancy.Reclaim`, then for an `expired` booking `UPDATE bookings SET status='confirmed'` plus a `booking_events` row (from `expired`, to `confirmed`, actor verifier, reason "slip payment verified after the hold expired", at `now`); for an `awaiting_payment` booking call `ConfirmPaid`. Reuse `apply` only if it does not re-check `CanTransition`; otherwise issue the UPDATE and `event` directly.
  - Callers treat `ErrReclaimNotAllowed`, `ErrReclaimTooLate`, `occupancy.ErrSlotUnavailable`, `occupancy.ErrCourtNotBookable`, `occupancy.ErrSourceConflict` and `*occupancy.PolicyError` as "not re-claimable".

- [ ] **Step 1: Write failing tests.** Each test builds a booking with `booking.Create`, a pending then succeeded intent row and an open `late_payment` exception inserted with the owner/test helper (the guard needs them), moves time past the hold, and asserts: (a) booking `expired`, slot free, `now` before start → `Reclaim` nil, status `confirmed`, version bumped, one permanent occupancy row (`hold_expires_at IS NULL`), one `booking_events` row `expired→confirmed` with the verifier as actor; (b) `awaiting_payment` with the row present and expired → confirmed, no new row inserted; (c) `now == starts_at` → `ErrReclaimTooLate`, nothing changed; (d) status `cancelled`, `confirmed`, `held` → `ErrReclaimNotAllowed`; (e) slot taken by another booking → `occupancy.ErrSlotUnavailable`, booking still `expired`, the surrounding transaction is still usable afterwards (run a trivial query after the error); (f) without the exception row, the database refuses and `Reclaim` returns an error that is not one of the "not re-claimable" values and leaves no occupancy row.
- [ ] **Step 2: Run to verify they fail.** Run: `go test ./internal/booking -run Reclaim -count=1`. Expected: `undefined: Reclaim`.
- [ ] **Step 3: Implement** per the Interfaces block above.
- [ ] **Step 4: Run to verify they pass.** Run: `go test ./internal/booking -count=1`. Expected: pass.
- [ ] **Step 5: Negative controls** (restore each): remove the `now.Before(starts_at)` check → test (c) fails; skip the savepoint → test (e)'s "transaction still usable" assertion fails.

### Task 4: `payment.VerifySlip` re-claim branch

**Files:**
- Modify: `backend/internal/payment/payment.go` (late branch of `VerifySlip`, package comment, `Result` doc)
- Modify: `backend/internal/payment/integration_test.go` (rewrite the old late-slip test; add new tests) and `backend/internal/payment/lifecycle_integration_test.go` only if a test there relied on the old behaviour

**Interfaces:**
- Consumes: `booking.Reclaim` and its error set (Task 3), `openException`, `auditVerify`, `outbox.Enqueue`, `ledger.Post` as already used in `VerifySlip`.
- Produces: `Result.Outcome == "confirmed_late"` with `BookingStatus == booking.Confirmed`. Behaviour of the late branch, after the receipt is posted and the intent is `succeeded` (the condition `b.Status != AwaitingPayment || expired(b, now)` is kept):
  1. If `b.Status` is `expired`: `openException(late_payment)` first (the guard needs it). If `awaiting_payment`: no exception yet.
  2. Run `booking.Reclaim` inside a savepoint. On success: if an exception was opened, set it `resolved` with `resolution = 'reclaimed'` and `resolved_at = now`; enqueue `booking.confirmed` with the usual payload plus `"late": true` and the same dedupe key `booking.confirmed:<id>`; `auditVerify` with outcome `confirmed_late`; return `confirmed_late`.
  3. On a "not re-claimable" error: roll back the savepoint and continue with today's code (move `awaiting_payment` to `expired`, open the exception if not open, audit `late_receipt`, return `late_receipt`).
  4. Any other error aborts the verification.

- [ ] **Step 1: Update and add tests** (use the existing `ready`, `verify`, `newBooking`, `count`, `bookingStatus` helpers; verify times are passed in):
  - Rewrite `TestPayment_T1_AC_137_LateSlipAfterExpiryNeverConfirms` as `TestPayment_T1_AC_137_LateSlipAfterStartNeverConfirms`: verify at `b.Start.Add(time.Minute)`; keep every existing assertion (outcome `late_receipt`, booking `expired`, no occupancy row, one ledger transaction, one open exception, no outbox event, repeat → `already_verified`). Add `// @T1-AC-137` and `// @T1-AC-092`.
  - New `TestPayment_LateSlipSlotFreeConfirms` (`@T1-AC-137`, `@T1-AC-092`): hold expired and booking already `expired` (run `booking.ExpireDue` first), verify at t0+20min → `confirmed_late`; booking `confirmed`; exactly one permanent occupancy row; exactly one ledger transaction, balanced; the exception row is `resolved` with resolution `reclaimed`; exactly one `booking.confirmed` outbox event whose payload has `late = true`; one audit event with outcome `confirmed_late`; repeat verify → `already_verified` with no second ledger, event or occupancy row.
  - New `TestPayment_LateSlipBookingStillAwaitingConfirmsWithoutException`: no sweep, verify at t0+20min → `confirmed_late`, zero `payment_exceptions` rows, one occupancy row.
  - Not re-claimable, each asserting `late_receipt`, receipt ledgered once, exception open, no `booking.confirmed` event, no new occupancy row: slot taken (existing test `…SlotTakenByAnotherNeverOverlaps` must keep passing unchanged); `now == starts_at`; booking cancelled before verification; court suspended (`UPDATE courts SET status='suspended'` as owner); a blackout over the slot; an adjacent booking inside the buffer; operating hours replaced so they no longer cover the slot.
  - New `TestPayment_LateSlipParallelVerifyOneConfirmation`: run N=8 parallel `verify` calls for the same late intent (pattern of `…T1_AC_262_ParallelVerifyOneConfirmation`); exactly one `confirmed_late`, the rest `already_verified`; one event, one ledger transaction, one occupancy row.
  - Wrong amount on a late slip → `amount_mismatch` as today, nothing re-claimed.
- [ ] **Step 2: Run to verify they fail.** Run: `go test ./internal/payment -count=1`. Expected: `SlotFreeConfirms`, `StillAwaiting…` and `Parallel…` fail with outcome `late_receipt`; the rewritten start test passes.
- [ ] **Step 3: Implement** the branch as described; update the package comment's outcome list (`confirmed`, `confirmed_late`, `late_receipt`, `already_verified`, `amount_mismatch`).
- [ ] **Step 4: Run to verify they pass.** Run: `go test ./internal/payment ./internal/booking ./internal/refund ./internal/cancellation -count=1`. Expected: all pass. Any other existing test whose premise was "a late slip for a free future slot is refused" is changed the same way as the rewritten one and ledgered as a ruling.
- [ ] **Step 5: Negative controls** (restore each): skip the exception resolve → the resolved assertion fails; skip the savepoint → the slot-taken test fails with a transaction-aborted error; enqueue the event without `late` → the payload assertion fails; call `Reclaim` before posting the receipt → ledger assertions fail in the not-re-claimable cases.

### Task 5: Sweeper lock order (`booking.ExpireDue`)

**Files:**
- Modify: `backend/internal/booking/booking.go` (`ExpireDue`, `markExpired`)
- Test: `backend/internal/booking/sweep_race_integration_test.go` (new) and the existing `TestBooking_ExpireDueMarksBookingsExpired`

**Interfaces:**
- Produces: `func ExpireDue(ctx, tx, now) (int, error)` keeps its signature and return meaning (number of expired occupancy rows removed in this call). New order: (1) `SELECT DISTINCT o.source_id` of expired booking-source rows joined to their bookings, `ORDER BY b.id FOR UPDATE OF b SKIP LOCKED`; (2) delete the expired occupancy rows of those locked bookings, plus expired rows whose `source_type` is not `booking`; (3) mark the locked bookings expired as `markExpired` does (only `held` and `awaiting_payment`). A booking whose lock is held elsewhere keeps its row and is retried at the next interval. `occupancy.ExpireDue` and its tests stay for other callers; `booking.ExpireDue` no longer calls it.

- [ ] **Step 1: Write failing tests.** (a) In one transaction lock a booking `FOR UPDATE` (a verification stand-in) with an expired hold, and in a second tenant transaction call `booking.ExpireDue`: it returns without waiting, returns 0 for that booking, leaves its occupancy row, and a later call after the first transaction ends expires it. (b) A loop of 30 rounds racing `payment.VerifySlip` (late slip, slot free) against `booking.ExpireDue` for the same booking in two goroutines: no returned error contains `deadlock`, and after each round the booking is either `confirmed` with one permanent occupancy row (verification won) or `expired` with a late-payment exception (sweeper won first and the re-claim ran after it); never confirmed without an occupancy row. Put this race test in the `payment` package (it needs both) as `lifecycle_race_integration_test.go`; keep (a) in `booking`.
- [ ] **Step 2: Run to verify they fail.** Run: `go test ./internal/booking -run ExpireDue -count=1` and the race test with `-count=1`. Expected: (a) fails because the current order deletes the row of the locked booking (or blocks); (b) may be flaky-green on the old code, so also record how it fails under the negative control below.
- [ ] **Step 3: Implement** the new order.
- [ ] **Step 4: Run to verify they pass.** Run: `go test ./internal/booking ./internal/payment ./internal/platform/jobs -count=1` then the whole suite `go test ./... -count=1`. Expected: all pass.
- [ ] **Step 5: Negative control.** Remove `SKIP LOCKED` (leave `FOR UPDATE`): test (a) must fail (it would wait). Restore.

### Task 6: Contract, documentation, handoff, gate

**Files:**
- Modify: `contracts/openapi/openapi-v1.json` (`VerifyResult.outcome` enum gets `confirmed_late`); keep `internal/contract` tests green
- Create: `docs/OPERATIONS/PHASE_1_SLICE_11_HANDOFF.md`
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-23-phase-1-slice-11-waiver-extension.md` and a REQ-005 transition-table change proposal inside it (guarded `expired → confirmed`, BR-004 wording; mark as unapproved proposal, approver and end date blank, like extensions 10 and 11)
- Modify: waiver pointer ("Extension 12"), `PHASE_1_BACKLOG` and `PHASE_1_GATE_STATUS` rows, `CHANGELOG`, ADR-0014 item 5 note, DR-55 proposal part B status line, `TROOPS-JOURNEY-ADAPTATION.md` (TJ-AC-3 and the implementation-status line), `docs/superpowers/` spec stays as is

- [ ] **Step 1: Contract.** Add the enum value; run `go test ./internal/contract -count=1`. Expected: pass.
- [ ] **Step 2: Docs.** Handoff must list: what was built, test counts from real runs, the negative controls and their results, the open points of the spec (same lock-order hazard in `booking.Create`, no customer notification, no maximum lateness by the owner's rule, other provider paths need their own re-claim, REQ-005/BR-004 unapproved, DR-16 untouched), and that no fresh-context review was run unless the user asks. Update the rest as listed.
- [ ] **Step 3: Gate.** Run `bash scripts/check.sh`. Expected: exit 0; read the Go summary line (baseline 266 tests passed, 0 failed, 0 skipped before this slice), the SQL file count (14 now) and traceability. Run `bash scripts/db.sh migrate` twice on a fresh database state: second run skips.
- [ ] **Step 4: Smoke.** With a real `go run ./cmd/worker` against the dev database, seed one expired hold with a pending slip and one free future slot, verify the slip through a short Go test or `psql` helper at a time after expiry, and confirm the booking is `confirmed` with a permanent occupancy row; remove the smoke data and stop only the worker process you started, by pid.
- [ ] **Step 5: Report.** Summarise to the user in Thai with real numbers, the rulings made, and what was not verified. Do not commit; wait for the user's request.
