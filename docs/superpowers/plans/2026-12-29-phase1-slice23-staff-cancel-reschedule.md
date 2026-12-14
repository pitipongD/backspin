# Phase 1 slice 23: staff cancel and reschedule Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Staff with `bookings.manage` cancel a booking as the venue and reschedule a confirmed booking over HTTP, on the contract's existing paths.

**Architecture:** The cancel route dispatches by audience (own booking: player rules of slice 21; else the function holder: venue cancel; else 403 or 404). A new reschedule route sits behind the function guard and calls `booking.Reschedule`. Services and database are unchanged (no migration). One shared helper holds the "not started" rule for both cancel paths.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-29-phase1-slice23-staff-cancel-reschedule-design.md` (approved 2026-12-29: staff cancel on the existing route with venue terms, reschedule without override, second approver for venue-cancel refunds).

## Global Constraints

- No new dependency, DB role, toolchain change, architecture change or external service; no migration (if a test shows one is needed, stop and ask).
- Tests first and watched red; every control restored from a backup copy, never `git checkout`; never claim a result without a run.
- API base `/api/v1`; `Idempotency-Key` 8 to 128 chars (400 otherwise); strict JSON ≤ 8 KiB; reason trimmed 1 to 500 characters (422); times RFC 3339 with offset, end after start (422).
- Run Go tests with `-p 1`; env from `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh`; Docker CLI on PATH for `scripts/check.sh`; macOS `sed -i ''`; no literal password-like strings in tests.
- Docs: change record Extension 24 (approver name and end date blank) plus pointer in the waiver file, backlog row, gate row, CHANGELOG, handoff `PHASE_1_SLICE_23_HANDOFF.md`, authorization matrix status line, note that the slice 21 behaviour "404 for venue staff" is replaced.

## Review Focus

1. A player cancels someone else's booking: unchanged 404, same bytes as unknown, no write, no denial event; staff without the function: 403 and one denial event; staff of another organization: 404.
2. A staff member cancelling their own booking gets customer terms (initiator customer, the customer percent), not the venue percent.
3. A venue cancel creates one `requested` refund with initiator `venue` and the staff member as requester; that same staff member approving it gets 409 (self-approval); two parallel venue cancels make one refund.
4. A started booking cannot be cancelled by staff (409, nothing written); a repeat after a successful cancel returns the first result.
5. Reschedule: other venue's or organization's booking (403 or 404), a court of another venue, a different price, limit used up, too little notice, taken slot: refused with nothing changed; a repeat of the same request is 200 with `changed: false`; no `hold_expires_at` of `0001-01-01` in any staff answer.

---

### Task 1: Venue cancel on the shared route

**Files:**
- Modify: `backend/internal/platform/httpapi/player_write_routes.go` (cancel handler), `backend/internal/platform/httpapi/staff_routes.go` (shared start rule use, `bookingJSON` omits an empty `hold_expires_at`), `backend/internal/player/player.go` or `backend/internal/booking` (shared start rule helper), `backend/internal/platform/httpapi/player_cancel_routes_integration_test.go` (the slice 21 test that expects 404 for venue staff)
- Test: `backend/internal/platform/httpapi/staff_cancel_integration_test.go`

**Interfaces:**
- Consumes: `StaffOrPlayer(a, "bookings.manage", "id", BookingResolver())`, `audienceOf`, `notFoundOrDenied`; `Service.Cancel(ctx, userID, bookingID, reason)`; `payment.CancelBooking` with `refund.Venue`; `booking.Load`.
- Produces: `func booking.CancellableAt(b Booking, now time.Time) error` returning nil for a cancelled booking, nil for held, awaiting payment or confirmed that has not started, and `player.ErrNotCancellable`-equivalent otherwise (name the sentinel `booking.ErrNotCancellable` and make `player.ErrNotCancellable` the same value so one mapping serves both); the cancel route's staff branch: venue initiator, actor the caller, answer `CancelResult` as in slice 21.

- [ ] **Step 1: Write failing tests:** `TestStaffCancel_ConfirmedBookingGetsAVenueRefundRequestedByTheStaffMember` (refund row initiator `venue`, requested_by the staff member, amount the venue percent of the policy snapshot; booking cancelled; audit `booking.cancel` actor the staff member with initiator venue); `TestStaffCancel_UnpaidBookingIsReleasedWithNoRefund`; `TestStaffCancel_TheRequesterCannotApproveTheVenueRefund` (approve route by the same staff member: 409; by another holder: 200); `TestStaffCancel_OwnBookingGetsCustomerTerms` (staff member who is the booking's player: initiator customer); `TestStaffCancel_AfterTheStartIs409AndRepeatKeepsTheFirstResult`; `TestStaffCancel_ParallelCancelsMakeOneRefund` (8 requests); `TestStaffCancel_OtherVenueOtherOrganizationAndPlayersAreRefused` (staff without the function 403 plus one denial event; another organization, another player, unknown, malformed: equal 404 bodies, no denial event, nothing written); `TestStaffCancel_NeedsAKeyAndAValidReason` (key 400; empty, blank, 501 characters 422; unknown field 400). Change the slice 21 test of venue staff to expect the new rule (200 for a holder of the function, 403 for staff without it, 404 for the rest).
- [ ] **Step 2: Run, expect failures.** `go test -p 1 ./internal/platform/httpapi -run 'StaffCancel|PlayerCancel'`.
- [ ] **Step 3: Implement:** replace the cancel route's guard by `StaffOrPlayer`; handler order: try `Player.Cancel` (own booking); on `ErrNotFound` with `audienceOf(c).staff` run the venue cancel in `WithTenantTx` (load, `CancellableAt`, `payment.CancelBooking` with `refund.Venue`), else `notFoundOrDenied`. Put the start rule in `booking.CancellableAt` and use it from `player.Cancel`. Make `bookingJSON` omit `hold_expires_at` when it is the zero time.
- [ ] **Step 4: Run the package.** `go test -race -p 1 ./internal/platform/httpapi ./internal/player ./internal/booking -count=1`. Expected: ok.
- [ ] **Step 5: Negative controls (each fails a named test, then restore):** staff branch uses initiator customer; own-booking check skipped (staff always venue); function not required for the staff branch; start rule removed from the staff branch; requester id replaced by another id; `bookingJSON` prints the zero time again.

### Task 2: Reschedule route and contract

**Files:**
- Modify: `backend/internal/platform/httpapi/staff_routes.go` (route, error mapping), `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go` if it lists served operations
- Test: `backend/internal/platform/httpapi/staff_reschedule_integration_test.go`

**Interfaces:**
- Consumes: `booking.Reschedule(ctx, tx, booking.RescheduleInput{BookingID, ActorID, Reason, NewCourtID, NewStart, NewEnd, Now}) (booking.RescheduleResult, error)`; errors `ErrRescheduleNotAllowed`, `ErrRescheduleLimit`, `ErrRescheduleNotice`, `ErrPriceDiffers` (409), `ErrWrongVenue` (422 field `new_court_id`), `occupancy.ErrSlotUnavailable` (409), `occupancy.ErrCourtNotBookable` (404 in `serviceFailure`; the court field is the caller's input here, so answer 422 field `new_court_id` for it); `RequireFunctionFor(a, "bookings.manage", "id", BookingResolver())`.
- Produces: `POST /api/v1/bookings/:id/reschedule`; 200 `{booking, reschedule_no, changed}`; `bookingJSON` for the booking.

- [ ] **Step 1: Write failing tests:** `TestStaffReschedule_MovesAConfirmedBookingAndAudits` (new interval, `reschedule_count` 1, row in `booking_reschedules`, audit `booking.reschedule` with the staff actor and reason, old interval free for another hold); `TestStaffReschedule_RepeatIs200WithChangedFalse`; `TestStaffReschedule_RefusalsChangeNothing` (limit used up, too little notice, price differs, booking not confirmed, taken slot: 409; court of another venue and unknown court: 422 `new_court_id`); `TestStaffReschedule_OtherVenueOrganizationAndPlayersAreRefused` (403 plus one denial event for staff without the function; 404 equal bodies for another organization, a player, unknown, malformed); `TestStaffReschedule_BodyIsStrictAndNeedsAKey` (unknown field, trailing data 400; missing reason, blank, 501 characters, times without offset, end not after start 422; key 400); `TestStaffReschedule_AnswerOmitsAnEmptyHoldExpiry`.
- [ ] **Step 2: Run, expect failures.** `go test -p 1 ./internal/platform/httpapi -run StaffReschedule`.
- [ ] **Step 3: Implement the route and the contract change** (`rescheduleBooking` and the staff branch of `cancelBooking` described, `x-implemented: true`); run `go test -race -p 1 ./internal/platform/httpapi ./internal/contract -count=1`. Expected: ok.
- [ ] **Step 4: Negative controls:** guard removed; actor id taken from the body; reason not required; key check removed; the wrong-venue error unmapped (500); reschedule allowed for the booking's own player.

### Task 3: Docs and gate

**Files:** change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-29-phase-1-slice-23-waiver-extension.md` and pointer line (Extension 24) in `2026-11-30-phase-1-entry-gates-waiver.md`; `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `PHASE_1_SLICE_23_HANDOFF.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md`.

- [ ] **Step 1: Write the documents with the real numbers from the runs below.** Rulings to record: own booking wins (customer terms for staff cancelling their own); same start rule for staff; second approver needed for venue-cancel refunds (single-decider venues cannot approve their own); no override of reschedule limit or notice (cancel with the venue refund instead); slice 21's "404 for venue staff" replaced; `hold_expires_at` omitted when empty; player reschedule not built.
- [ ] **Step 2: Full gate.** `bash scripts/check.sh` expects exit 0; `go test -race -p 1 -count=1 -v ./...` expects 0 failed, 0 skipped (baseline 469 passed); SQL files 18; `go test -race -p 1 ./internal/platform/httpapi -count=5` ok.
- [ ] **Step 3: Self-review (no subagent unless asked), state it in the handoff, then wrap up and wait for "commit สไลซ์ 23".**

## Self-review

- Spec coverage: goals 1 and 2 map to Task 1, goals 3 and 4 to Task 2, goal 5 to Tasks 1 and 2; anti-goals are Review Focus 1 to 3; the three owner answers map to Task 1 (venue terms, second approver) and Task 2 (no override) with the consequences recorded in Task 3.
- Types: `CancellableAt`, `ErrNotCancellable`, the route paths and error names are used identically across tasks.
- Proportion: tests and signatures only; no bodies.
