# Phase 1 slice 31: bookings inside a court closure Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `POST /api/v1/courts/{id}/blackouts` takes an optional `cancel_conflicting_bookings`; when true it cancels the conflicting bookings that have not started as the venue (full refund request) and blocks the freed time, all in one transaction.

**Architecture:** `occupancy` gets `CoverBlackout` (extend a blackout's blocking rows over every free part of its interval). `payment` (which already imports `occupancy` and owns `CancelBooking`, so no import cycle) gets `CloseCourtCancellingBookings`: `ApplyBlackout`, then `CancelBooking` per conflicting booking, then `CoverBlackout`. The route adds the flag, a second function check, and the response lists.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only. **No migration** (if one seems needed: stop and ask).

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice31-blackout-booking-conflicts-design.md` (approved: "อนุมัติ ทั้งสามข้อตามที่เสนอ": stack on the slice 29 branch; opt-in flag, full refund, second person approves, no player notice; started bookings are skipped and reported). Branch `phase1-slice31-blackout-booking-conflicts` is cut from `phase1-slice29-blackout-routes` (PR 34 unmerged); the pull request targets that branch.

## Global Constraints
- No migration, role, grant, dependency, toolchain or external service. Commit, push and PR only when the user asks (no per-task commits).
- Flag default false keeps slice 29 behaviour byte for byte (T1-AC-010 report-only).
- All or nothing: any failure rolls back blackout, cancels and refunds.
- At most 50 conflicting bookings per call; more answers 422 `TOO_MANY_CONFLICTS`, nothing written.
- Flag true needs `blackouts.manage` (guard) and `bookings.manage` (checked in the handler; missing answers 403 plus a denial event, nothing written).
- Booking reason is `court closed: ` plus the blackout reason (already 1 to 200 characters).
- Bookings that have started (`booking.CancellableAt` fails) are skipped and reported with reason `started`.
- Cancel order: court row lock first (inside `ApplyBlackout`), then bookings in ascending id order.
- Error codes and statuses go through `domain_errors.go` and `x-domain-errors` (`TestDomainErrors_TableEqualsContract`); no tenant fields in bodies or responses (T1-AC-066).
- Go tests `-p 1`; test env: `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh >/dev/null` then `cd backend`; Docker CLI on PATH for `scripts/check.sh`. No password-like literals in tests. macOS BSD `sed -i ''`.
- Reply to the user in Thai. Final review is a self-review and says so.

## Review Focus
1. A cancelled booking's freed time must be blocked when the call returns (a hold on it is refused). Pinned in Task 1 and Task 2.
2. A player cancelling the same booking while the closure runs: one cancel, one refund, no deadlock. Task 2 parallel test.
3. A held (unpaid) booking in the interval: released, no refund row. Task 2.
4. A booking that started, a booking of another court and a booking of another venue are untouched. Task 2 and Task 3.
5. Rollback: a failure on the last booking leaves no blackout, no cancel, no refund. Task 2.
6. Flag false still only reports (no booking changes). Task 3.

---

### Task 1: `occupancy.CoverBlackout` and the audit flag

**Files:**
- Modify: `backend/internal/occupancy/blackout.go`
- Test: `backend/internal/occupancy/blackout_cover_integration_test.go` (new; reuse the helpers of `blackout_lift_integration_test.go`)

**Interfaces:**
- Produces: `func CoverBlackout(ctx context.Context, tx pgx.Tx, blackoutID string, now time.Time) (inserted int, err error)`; `BlackoutInput` gains `CancelRequested bool`, written into the `court.blackout` audit detail as `cancel_requested`.

- [ ] **Step 1: Write failing tests** `TestCoverBlackout_BlocksTimeFreedAfterTheBlackout` (blackout over an interval holding a confirmed booking; free the booking's occupancy row; `CoverBlackout` inserts rows so that a hold over the freed range is refused by the exclusion constraint and the blackout rows then cover the whole interval with no gap), `TestCoverBlackout_TouchesOnlyFreeTime` (rows of other sources unchanged, second call inserts 0), `TestCoverBlackout_LiftedOrUnknownBlackoutIsRefused` (unknown id and an already lifted blackout return an error and insert nothing), `TestApplyBlackout_AuditDetailRecordsCancelRequested`.
- [ ] **Step 2: Run, expect FAIL** (`go test -p 1 -count=1 ./internal/occupancy -run 'CoverBlackout|CancelRequested'`; compile failure counts after adding a stub that returns an error).
- [ ] **Step 3: Implement** `CoverBlackout`: lock the blackout's court row `FOR UPDATE`, read the blackout (not lifted, interval not ended), collect all occupancy rows overlapping its interval, insert `blackout` rows over `FreeRanges`, return the count. Add `cancel_requested` to the audit detail.
- [ ] **Step 4: Run, expect PASS**; then the whole `occupancy` package.

### Task 2: `payment.CloseCourtCancellingBookings`

**Files:**
- Create: `backend/internal/payment/court_closure.go`
- Test: `backend/internal/payment/court_closure_integration_test.go` (reuse the confirmed-booking helpers of `refund_integration_test.go`)

**Interfaces:**
- Consumes: `occupancy.ApplyBlackout`, `occupancy.CoverBlackout`, `payment.CancelBooking`, `booking.CancellableAt`, `booking.LockForUpdate`.
- Produces:
  - `var ErrTooManyConflicts = errors.New("payment: more than 50 bookings are inside the closure")`
  - `type ClosureCancel struct{ BookingID, RefundID string; RefundMinor int64 }`, `type ClosureSkip struct{ BookingID, Reason string }`
  - `type ClosureResult struct{ Blackout occupancy.BlackoutResult; Conflicts []string; Cancelled []ClosureCancel; Skipped []ClosureSkip }`
  - `func CloseCourtCancellingBookings(ctx, tx pgx.Tx, in occupancy.BlackoutInput) (ClosureResult, error)`; `in.CancelRequested` is set by the function.

- [ ] **Step 1: Write failing tests:** `TestClosure_CancelsConfirmedWithFullRefundRequestAndBlocksTheTime`, `TestClosure_HeldBookingIsReleasedWithNoRefund`, `TestClosure_StartedBookingIsSkippedAndReported`, `TestClosure_OtherCourtAndOtherVenueBookingsAreUntouched`, `TestClosure_MoreThanFiftyIsRefusedAndWritesNothing`, `TestClosure_FailureOnTheLastBookingRollsEverythingBack` (force the failure with a confirmed booking whose policy snapshot is removed, which makes `CancelBooking` return `ErrNoCancellationPolicy`; assert no blackout row, no occupancy change, no refund, bookings still confirmed), `TestClosure_ParallelPlayerCancelMakesOneCancelAndOneRefund` (run the closure and `CancelBooking` as customer concurrently in separate transactions, five rounds), `TestClosure_AuditHasBlackoutAndOneCancelEventPerBooking`.
- [ ] **Step 2: Run, expect FAIL** (stub returns an error).
- [ ] **Step 3: Implement.** Call `ApplyBlackout` with `CancelRequested` true; if conflict ids exceed 50 return `ErrTooManyConflicts`; keep only ids that are rows of `bookings`; load each in ascending id order; `CancellableAt` failure goes to `Skipped{Reason:"started"}`; else `CancelBooking` with `Initiator: refund.Venue`, reason `court closed: <reason>`; collect refund id and amount; finally `CoverBlackout`. `Conflicts` is the full conflict id list.
- [ ] **Step 4: Run, expect PASS**; then `go test -race -p 1 -count=1 ./internal/payment`.
- [ ] **Step 5: Negative controls** (restore and diff-check each): skip `CoverBlackout`; cancel without the started check; cancel ids in non-sorted order; drop the 50 limit; use initiator `customer`; each must fail at least one test above, else say so.

### Task 3: route, errors and contract

**Files:**
- Modify: `backend/internal/platform/httpapi/blackout_routes.go`, `domain_errors.go`, `staff_routes.go` (only if `serviceFailure` needs a case), `backend/internal/platform/httpapi/domain_errors_integration_test.go`, `contracts/openapi/openapi-v1.json`
- Test: `backend/internal/platform/httpapi/blackout_cancel_integration_test.go` (new; reuse the slice 29 blackout world)

**Interfaces:**
- Consumes: `payment.CloseCourtCancellingBookings`, `membership.Can`, `recordDenial`.
- Produces: request field `cancel_conflicting_bookings` (boolean, optional); 201 fields `cancelled_bookings` `[{booking_id, refund_id, refund_amount_minor}]` and `skipped_bookings` `[{booking_id, reason}]` (both `[]` when flag false); error row `payment.ErrTooManyConflicts` 422 `TOO_MANY_CONFLICTS`.

- [ ] **Step 1: Write failing tests:** `TestBlackoutCancel_FlagFalseOnlyReports` (bookings unchanged, lists empty), `TestBlackoutCancel_FlagTrueCancelsAndAnswersTheLists`, `TestBlackoutCancel_NeedsBookingsManageOrNothingIsWritten` (only `blackouts.manage` holder gets 403, one denial event, no blackout), `TestBlackoutCancel_RefundIsRequestedAndTheClosingPersonCannotApproveIt` (approve route answers 409 for the same user, succeeds for a second manager), `TestBlackoutCancel_TooManyAnswers422AndWritesNothing`, `TestBlackoutCancel_HoldOnFreedTimeIsRefused`, `TestBlackoutCancel_ForeignCourtIs404`, `TestBlackoutCancel_UnknownFieldAndNonBooleanAreRefused`, plus a `notfound`-style row in `TestDomainErrors_ServiceFailureBranches` for `TOO_MANY_CONFLICTS`.
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement.** Add the optional boolean to the body struct; when true, inside the transaction look up the court's organization and venue, call `membership.Can(..., "bookings.manage", now)`, and if false return a sentinel that the handler turns into `recordDenial` plus 403 after the rollback; otherwise call `payment.CloseCourtCancellingBookings`; build the lists (empty arrays, never null). Add the error row; update the OpenAPI operation `createCourtBlackout` (request field, response fields, `TOO_MANY_CONFLICTS` in `x-domain-errors`, 403 documented) and its description that now says bookings are cancelled only when asked.
- [ ] **Step 4: Run, expect PASS**; then `go test -p 1 -count=1 ./internal/contract ./internal/platform/httpapi`.
- [ ] **Step 5: Negative controls:** guard without the second function; flag ignored (always report); error row removed; `cancelled_bookings` null instead of `[]`; contract entry removed; each must fail a test.

### Task 4: records, gate, self-review

**Files:** change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-31-waiver-extension.md` (Extension 32; approver name and end date blank; quotes: "เลือก B เขียนเอกสารออกแบบสไลซ์ 31", "อนุมัติ ทั้งสามข้อตามที่เสนอ"; says it implements the DR-17 default only and does not close DR-17; no migration), pointer line in the waiver file, rows in `PHASE_1_BACKLOG.md` and `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md` status line, handoff `docs/OPERATIONS/PHASE_1_SLICE_31_HANDOFF.md` (what built, real runs and numbers, controls including any that did not fail, the rulings, no notification so staff must tell players, the one-manager venue cannot approve its own refunds, DR-17 compensation and notice still open, stacked on PR 34 so PR 34 must merge first or this retargets, no independent review).

- [ ] **Step 1:** write the records above (numbers only from real runs).
- [ ] **Step 2:** `bash scripts/check.sh` exit 0; `go test -race -p 1 -count=1 -v ./...` all pass (count top-level passes against 509 on the slice 29 base); `-count=5 -race` on occupancy, payment, httpapi, contract; `gofmt -l backend` empty.
- [ ] **Step 3:** self-review of the branch diff as a separate pass against Review Focus; fix any finding test-first and record it.
- [ ] **Step 4:** `wrap_up` asking whether to commit slice 31; do not commit, push or open a PR until asked.
