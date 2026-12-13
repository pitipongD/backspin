# Phase 1 Slice 5 (Troops): Check-in, Completion and No-show — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A confirmed booking can be checked in inside the venue's check-in window, completed after its end, or marked no-show after the window has closed, each exactly once, with the court released at the right moment and an outbox event queued.

**Architecture:** Migration 0014 adds the check-in window (minutes before start it opens, minutes after start it closes) to the versioned cancellation policy, so it is snapshotted on the booking like the reschedule values. `booking.CheckIn`, `booking.Complete` and `booking.MarkNoShow` lock the booking, read the window from the booking's own snapshot, test the time, and use the existing transition table (`confirmed → checked_in → completed`, `confirmed → no_show`, already enforced by the database guard). `checked_in` still blocks the court; `completed` and `no_show` release it through the existing `apply`. No HTTP, no identity, no audit log, no automation.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, PostgreSQL 18. **No new dependencies.**

**Spec:** `docs/BUSINESS_RULES.md` (BR-004, BR-007: "No-show marking requires check-in window expiry and authorized venue action or approved automation"), `T1-REQ-005` (state machine, check-in/completion line 26, AC at line 111, OD-3), `docs/OPERATIONS/PHASE_1_SLICE_4_HANDOFF.md` (the snapshot pattern this slice reuses).

## Global Constraints

- Waiver: a fifth extension record (Task 1). Nothing may depend on DR-04, DR-16, DR-17, DR-24, DR-25 values or DR-55 being decided. OD-3 (check-in window) has no value set; the window is venue data and the figures in tests and the dev seed are labelled placeholders.
- Forward-only migration 0014; local synthetic data only; `.env` never printed or committed; no new dependencies, no toolchain change.
- The window is read from the booking's **snapshot**, never the live policy. A snapshot without a window (every earlier booking, `not_defined`) means check-in and no-show are refused with `ErrCheckInNotConfigured`; a person must act outside the system. Completion needs no window (it needs only the end time).
- Authorization is NOT built (DR-04): the actor is an unchecked UUID recorded in `booking_events`. Say so in the handoff; do not imply that "authorized actor" is satisfied.
- "Approved automation" for no-show is undecided: build the service call only, no worker, no schedule.
- A no-show creates no refund and posts no ledger entry: what happens to the money (forfeit, partial refund, settlement) is a decision not yet made; the funds stay in `booking_funds_held`. Say so in the handoff.
- Tests proving an AC carry `// @T1-AC-nnn` where an AC exists. Results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.
- Out of scope: coach and package session deduction at check-in (TJ-R8), QR codes, staff override of windows, disputes (`disputed`), refunds or fees for no-show, auto-completion and auto-no-show workers, HTTP, identity, audit, notifications.

## Review Focus

- Window edges: check-in exactly at open and exactly at close allowed, one second outside refused; no-show exactly at close refused, one second after allowed.
- No-show on a booking that is already `checked_in`, and check-in on a `no_show` or `cancelled` booking, are refused and change nothing.
- Repeat of a successful check-in, completion or no-show changes nothing and queues no second event; ten parallel check-ins give one transition and one event.
- Check-in racing a cancellation: exactly one wins, the booking never ends both refunded-cancelled and checked in.
- Completion before the booked end is refused; after the end it releases the court and leaves no orphan occupancy.
- A booking whose policy has no window cannot be checked in or marked no-show; a booking of another tenant fails closed.
- Cancelling a `checked_in` booking is refused by the existing transition table (confirm the service returns `ErrInvalidTransition`, not a refund).

## Task 1: Change record and policy draft (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-17-phase-1-slice-5-waiver-extension.md`, `docs/OPERATIONS/CHECKIN-NOSHOW-POLICY-DRAFT.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer "Extension 6")

- [ ] **Step 1:** Write the change record from `TEMPLATE.md`: scope is check-in, completion and no-show of a court booking; approver name and end date **to be entered**; state that authorization (DR-04), automation, money consequences of a no-show and window values (OD-3) are open; rollback is reverting the slice branch and rebuilding the local database.
- [ ] **Step 2:** Write the draft policy: window definition (opens N minutes before start, closes M minutes after start), who may act (undecided), completion rule, no-show rule, no money effect. Every value **[CONFIRM WITH VENUE]**.
- [ ] **Step 3: Verify:** `bash scripts/check-traceability` prints `traceability check passed`.

## Task 2: Check-in window in the policy (migration 0014)

**Files:**
- Create: `backend/migrations/0014_checkin_window.sql`
- Modify: `backend/internal/cancellation/cancellation.go`, `cancellation_test.go`, `integration_test.go`, `backend/tests/sql/rls_cancellation_policies_test.sql`

**Interfaces:**
- Produces (SQL): `cancellation_policies` gains `check_in_opens_minutes_before integer NULL CHECK (>= 0)` and `check_in_closes_minutes_after integer NULL CHECK (>= 0)`, both null or both set; `cancellation_policies_immutable()` replaced so the compared row includes both.
- Produces (Go): `Policy` gains `CheckInOpensMinutes, CheckInClosesMinutes *int`; `Validate` enforces both-or-neither and non-negative; `Snapshot()` writes `check_in_opens_minutes_before` and `check_in_closes_minutes_after` only when set; `ParseSnapshot` reads them; `func (p Policy) HasCheckInWindow() bool`; `Publish` and `LoadPublished` carry the fields.

- [ ] **Step 1: Write failing tests:** Go unit (validation, snapshot round trip with and without the fields, old-format snapshot has no window, half-set snapshot invalid); integration (published policy persists and loads the window); SQL (half-set refused, negative refused, edit of either column on a published row refused). Run; Expected: FAIL.
- [ ] **Step 2:** Write migration 0014 (apply it; if it must change after being applied locally, revert it by hand in the local database and say so, as in slice 4); run SQL tests; Expected: PASS.
- [ ] **Step 3:** Implement the Go changes; `go test ./internal/cancellation/`; Expected: PASS.

## Task 3: `CheckIn`, `Complete`, `MarkNoShow` (service)

**Files:**
- Create: `backend/internal/booking/lifecycle.go`, `backend/internal/payment/lifecycle_integration_test.go` (tests live in `payment` because the confirmed-booking helpers are there)

**Interfaces:**
- Consumes: `LockForUpdate`, `apply`, `CanTransition`, `cancellation.ParseSnapshot`, `outbox.Enqueue`.
- Produces: `type LifecycleInput struct{ BookingID, ActorID string; Reason string; Now time.Time }`; `type LifecycleResult struct{ Booking Booking; Changed bool }`; `func CheckIn(ctx, tx, in LifecycleInput) (LifecycleResult, error)`, `func Complete(...)`, `func MarkNoShow(...)` (`MarkNoShow` requires a non-blank Reason); errors `ErrCheckInNotConfigured`, `ErrOutsideCheckInWindow`, `ErrNotYetEnded`, `ErrWindowStillOpen`. Wrong source status returns `ErrInvalidTransition`.
- Behaviour, each in the caller's transaction after locking the booking: validate UUIDs; a booking already in the target state returns `Changed = false` and writes nothing; `CheckIn` needs `confirmed`, a snapshot window, and `start - opens <= Now <= start + closes` (else `ErrOutsideCheckInWindow`); `Complete` needs `checked_in` and `Now >= end` (else `ErrNotYetEnded`); `MarkNoShow` needs `confirmed`, a snapshot window, and `Now > start + closes` (else `ErrWindowStillOpen`). Each uses `apply` (event row with actor and reason; `Complete` and `MarkNoShow` release occupancy) and enqueues `booking.checked_in`, `booking.completed` or `booking.no_show` with dedupe key `<event>:<booking id>`.

- [ ] **Step 1: Write failing tests:** `TestCheckIn_WindowEdges` (open and close edges allowed, one second outside refused), `TestCheckIn_RepeatIsNoOp` and `TestCheckIn_ParallelOneTransition` (10 goroutines, one event row, one outbox event), `TestCheckIn_RacingCancelOneWins` (parallel; final state is exactly one of cancelled or checked_in and the refund exists only for cancelled), `TestCheckIn_NotConfiguredRefused` (no policy, policy without window), `TestCheckIn_WrongStatusRefused` (held, cancelled, no_show), `TestComplete_NeedsCheckInAndEnd` (before end refused; from confirmed refused; after end allowed, court released, no orphans, repeat no-op), `TestNoShow_NeedsClosedWindow` (at close refused, one second after allowed; checked_in refused; releases the court; no refund row and no ledger posting; repeat no-op), `TestNoShow_ThenCheckInRefused`, `TestCancel_CheckedInRefused`, `TestLifecycle_CrossTenantFailsClosed`, `TestLifecycle_InputsValidated`, `TestLifecycle_UsesSnapshotNotLivePolicy`. Run; Expected: FAIL.
- [ ] **Step 2:** Implement `lifecycle.go`; run the new tests; Expected: PASS.
- [ ] **Step 3: Negative control:** temporarily remove the row lock in `LockForUpdate`; run the parallel tests 25 times; Expected: FAIL in some rounds; restore from a backup copy; Expected: PASS 25 of 25.
- [ ] **Step 4:** `bash scripts/check.sh`; Expected: exit 0.

## Task 4: End-to-end Troops scenario, documentation and handoff

**Files:**
- Create: `backend/internal/payment/e2e_lifecycle_test.go`, `docs/OPERATIONS/PHASE_1_SLICE_5_HANDOFF.md`
- Modify: `backend/seeds/troops_sukumwit_dev.sql` (placeholder window on the placeholder policy row), `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md`, `CHANGELOG.md`, `TROOPS-JOURNEY-ADAPTATION.md` (status note), `T1-REQ-005-AVAILABILITY-BOOKING.md` (one-line note under OD-3 that values are still not set)

- [ ] **Step 1:** `TestE2E_TroopsCheckInAndComplete` (book, pay, verify, check in at start, complete after end, ledger balanced, no orphans) and `TestE2E_TroopsNoShow` (book, pay, verify, window closes, no-show, court bookable again, funds still held, no refund). Run; Expected: PASS.
- [ ] **Step 2:** Write the handoff note in the format of `PHASE_1_SLICE_4_HANDOFF.md`; update the other documents using only results from actual runs.
- [ ] **Step 3:** Final `bash scripts/check.sh`; Expected: exit 0; report the test counts truthfully.
