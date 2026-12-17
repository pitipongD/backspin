# Phase 1 slice 42 (Troops): refuse a blackout that adds no new closed time — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `ApplyBlackout` refuses, with 409 `BLACKOUT_ALREADY_CLOSED` and no write, a blackout whose whole span is already blocked by other blackouts' occupancy.

**Architecture:** One new sentinel error in `internal/occupancy`, one check inside `ApplyBlackout` under the court row lock it already takes (counts only `source_type = 'blackout'` occupancy), one row in the error table and its contract mirror. No migration, no new dependency.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice42-blackout-overlap-design.md` (approved: approach A, refuse only when the whole span is already blackout-blocked, Extension 42 with contract change, no migration, stacked on slice 41 / pull request 46).

## Global Constraints
- No migration, grant, role or dependency. Stop and ask if that must change.
- Refusal status/code: `409`, `BLACKOUT_ALREADY_CLOSED`; the body names nothing else. A refusal writes **nothing**: no `court_blackouts` row, no occupancy, no audit event.
- Only occupancy rows with `source_type = 'blackout'` count. Bookings, holds and tournament blocks never cause the refusal; a partial overlap, an extension and a span over bookings behave as today.
- The check runs after the court row lock and the expired-hold clearing, before the insert (so two concurrent identical requests have one outcome each).
- The error table (`domain_errors.go`), the contract `x-domain-errors` and the route's documented responses stay in step (T1-AC-066); `bash scripts/check.sh` exit 0.
- Tests first and watched red; no password-like literals; nothing committed until the user says so.

## Review Focus
- A lifted blackout frees its future occupancy, so asking again after a lift succeeds: Task 1.
- The slice 31 path (`CancelConflicting`, which calls `ApplyBlackout` from `payment/court_closure.go`) now can see the new error; it must surface as the same 409 and cancel nothing: Task 2.
- An extension (longer span over a shorter one) and a blackout over bookings still succeed: Task 1.
- Two simultaneous identical requests: one 201, one 409, one row: Task 2.
- The slice 41 finding test flips on purpose and says why: Task 2.

---

### Task 1: the rule in `ApplyBlackout`

**Files:**
- Modify: `backend/internal/occupancy/blackout.go`
- Test: `backend/internal/occupancy/blackout_integration_test.go` (the existing blackout database tests live in this package; add beside them)

**Interfaces:**
- Produces: `var ErrBlackoutNoNewTime = errors.New("occupancy: the court is already closed for all of this time")`; `ApplyBlackout` returns it, with nothing written, when the span has no sub-range outside blackout occupancy.

- [ ] **Step 1: Write the failing tests** (named so the failure is the missing rule, using the package's existing blackout helpers):
  - `TestApplyBlackout_SameSpanAgainIsRefusedAndWritesNothing`: blackout A 08:00–10:00 succeeds; the same span again returns `ErrBlackoutNoNewTime`; counts of `court_blackouts`, `court_occupancy` (blackout) and `audit_events` (`court.blackout`) unchanged.
  - `TestApplyBlackout_SpanInsideAnExistingBlackoutIsRefused` (09:00–10:00 inside 08:00–10:00).
  - `TestApplyBlackout_LongerSpanOverAnExistingOneStillSucceedsAndOwnsOnlyTheExtra` (08:00–12:00 over 08:00–10:00: `InsertedRanges` 1, the new row owns 10:00–12:00).
  - `TestApplyBlackout_AdjacentSpanStillSucceeds` (10:00–12:00 after 08:00–10:00).
  - `TestApplyBlackout_SpanOverBookingsOnlyStillSucceeds` (a booking in the span, no blackout: succeeds, reports the conflict as today).
  - `TestApplyBlackout_AgainAfterTheFirstWasLiftedSucceeds` (lift the first, then the same span succeeds).
- [ ] **Step 2: Run them to see them fail.** Run: `go test -p 1 -count=1 ./internal/occupancy -run 'TestApplyBlackout_(SameSpan|SpanInside|Longer|Adjacent|SpanOverBookings|AgainAfter)' -v`. Expected: build failure on `ErrBlackoutNoNewTime`, then (once the sentinel exists with no check) `SameSpan` and `SpanInside` FAIL, the other four PASS.
- [ ] **Step 3: Implement** the sentinel and the check in `ApplyBlackout`: collect the covered ranges of blackout occupancy separately while reading the existing rows (rows with `typ == "blackout"`), and if `FreeRanges(in.Start, in.End, blackoutCovered)` is empty return `ErrBlackoutNoNewTime` before the insert. Keep `covered` (all sources) for the occupancy rows as today.
- [ ] **Step 4: Run again.** Expected: all six PASS; the rest of `./internal/occupancy` still passes.

### Task 2: route, error table, contract, the flipped finding

**Files:**
- Modify: `backend/internal/platform/httpapi/domain_errors.go`, `contracts/openapi/openapi-v1.json`, `backend/internal/platform/httpapi/replay_expiry_integration_test.go`
- Test: `backend/internal/platform/httpapi/blackout_integration_test.go`

**Interfaces:**
- Consumes: `occupancy.ErrBlackoutNoNewTime` (Task 1).
- Produces: error row `{"occupancy.ErrBlackoutNoNewTime", occupancy.ErrBlackoutNoNewTime, http.StatusConflict, "BLACKOUT_ALREADY_CLOSED"}`; the same row in the contract's `x-domain-errors`; a 409 response on `createCourtBlackout` documented.

- [ ] **Step 1: Write the failing tests:**
  - `TestBlackoutRoutes_SameSpanWithANewKeyIs409AlreadyClosedAndWritesNothing` (route level, new key; code `BLACKOUT_ALREADY_CLOSED`; row, occupancy and audit counts unchanged).
  - `TestBlackoutRoutes_TwoSimultaneousIdenticalRequestsMakeOneBlackout` (one 201, one 409, one row).
  - `TestBlackoutRoutes_CancelConflictingOverAnAlreadyClosedSpanIs409AndCancelsNothing` (slice 31 path: a booking in a span that is already blackout-blocked; bookings stay confirmed, no refund request).
  - Edit `TestReplayExpiry_BlackoutCreateRepeatMakesASecondBlackout` into `TestReplayExpiry_BlackoutCreateRepeatIsRefusedAfterExpiry`: the repeat after expiry is 409 `BLACKOUT_ALREADY_CLOSED`, one blackout row, no row added in any effect table; its comment says the slice 41 finding is closed by slice 42.
- [ ] **Step 2: Run to see red.** Run: `go test -p 1 -count=1 ./internal/platform/httpapi -run 'TestBlackoutRoutes_(SameSpan|TwoSimultaneous|CancelConflictingOver)|TestReplayExpiry_BlackoutCreate' -v`. Expected: FAIL (the error is unmapped, a 500, or a second blackout is made). The error-table/contract agreement test (T1-AC-066) also FAILS once only one side is edited.
- [ ] **Step 3: Add the error-table row, the contract `x-domain-errors` entry and the documented 409 response of `createCourtBlackout`** (keep the file's alphabetical order). Check whether `court_closure.go` wraps the error; if it does, make sure `errors.Is` still reaches the table.
- [ ] **Step 4: Run again.** Expected: PASS, including the T1-AC-066 two-way test and the full `httpapi` package.

### Task 3: controls, records, gate

**Files:** Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`; Create `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-42-waiver-extension.md` (Extension 42, contract change, no migration), `docs/OPERATIONS/PHASE_1_SLICE_42_HANDOFF.md`.

- [ ] **Step 1: Controls**, each restored and diff-checked: the new check removed (the same-span tests fail); the check counting all sources instead of blackouts only (`SpanOverBookingsOnlyStillSucceeds` and the slice 31 test fail or the cancel path changes); the check placed before the court lock is **not** tried (it would be a different design), instead run `-count=5 -race` on `occupancy` and `httpapi` for the concurrency test.
- [ ] **Step 2: Records:** the change record, handoff (what was built, runs, controls, limits: the same-span rule only, a larger blackout covering several smaller ones is refused only when nothing is new; owner decisions still open: the 24-hour window, 409 for late retries), changelog bullet, backlog row (REQ-003 blackouts: refusing a closure that blocks nothing new), gate row.
- [ ] **Step 3: Gate:** `gofmt -l backend` empty; full `go test -race -p 1 -count=1 -v ./...` (base 612, expected 612 + the new tests, 0 failed, 0 skipped); `bash scripts/check.sh` exit 0; self-review stated honestly; `wrap_up` asking to commit slice 42.
