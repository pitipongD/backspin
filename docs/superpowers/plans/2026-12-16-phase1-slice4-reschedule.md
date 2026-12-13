# Phase 1 Slice 4 (Troops): Reschedule of a Confirmed Booking — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A confirmed booking can be moved once to another free slot of the same venue, with at least the policy's notice and at the same price, in one transaction: the old interval is released only if the new hold succeeds, and the payment, ledger and booking identity stay unchanged.

**Architecture:** Migration 0013 adds reschedule limit and notice to the versioned cancellation policy (and so to the booking's policy snapshot), a `booking_reschedules` history table, a `reschedule_count` on bookings, and a guard that lets a booking's court and interval change only together with a matching history row and a count increase. `booking.Reschedule` releases the old occupancy, creates the new hold with the same source, makes it permanent, records the move and queues `booking.rescheduled`. If the new hold fails, the caller's transaction rolls back and the original booking is untouched. No HTTP, no identity, no audit log.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, PostgreSQL 18. **No new dependencies.**

**Spec:** `docs/BUSINESS_RULES.md` (BR-004, BR-007, line "Rescheduling records old/new time, reason, actor"), `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (TJ-R3, TJ-AC-9, 10, 11), `T1-REQ-005` (OD-6), ADR-014. Read slice 3 first: `docs/OPERATIONS/PHASE_1_SLICE_3_HANDOFF.md`, `backend/internal/booking`, `backend/internal/cancellation`, `backend/internal/occupancy`.

## Global Constraints

- **Conflict with a recorded decision:** REQ-005 OD-6 records (DR-25, 2026-11-30) that reschedule is a *later release* and that at launch a player cancels and rebooks. The product owner chose to build it now for Troops (TJ-R3, gap G-03); the change record (Task 1) must say so, and the feature stays off for every venue whose policy version has no reschedule values.
- Waiver: a fourth extension record (Task 1). Nothing may depend on DR-04, DR-16, DR-17, DR-24, DR-25 values or DR-55 being decided.
- Forward-only migrations, local synthetic data only; `.env` never printed or committed; no new dependencies, no toolchain change (CLAUDE.md).
- Reschedule limit and minimum notice are venue data in the versioned cancellation policy and are read from the booking's **snapshot**, never from the live policy. A snapshot without these values (including every snapshot created before this slice, and `not_defined`) means reschedule is refused.
- Troops figures from the Journey PDF (limit 1, notice 24 hours) appear only as test values and a labelled dev-seed placeholder; the venue has not confirmed them.
- A reschedule keeps the price: the new interval priced by the venue's current published rules must equal the booking's stored total, otherwise it is refused (no money moves in this slice). The stored quote snapshot stays the original; the history table records the move.
- Only a `confirmed` booking can be rescheduled; before payment the customer cancels and rebooks. Same venue only; the new court may differ. The new interval must satisfy the venue policy exactly as a new hold does (horizon, slot alignment, hours, buffer).
- Tests proving an AC carry the tag `// @T1-AC-nnn` where an AC exists; the TJ-ACs are tested by name (`TJ_AC_9`). Results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.
- Out of scope: staff override of the notice or limit (needs permission, reason and audit), price differences (extra charge or refund), coach, package and tournament reschedule, rescheduling a booking in `held` or `awaiting_payment`, the per-customer cancellation count, notifications of affected participants, HTTP, identity.

## Review Focus

- Target slot taken (also by a booking that overlaps the old interval itself): original booking, occupancy and counts unchanged.
- Ten parallel identical reschedule requests: one move; two parallel requests to different targets: exactly one wins, the other is refused by the limit or the slot.
- Reschedule at the notice boundary: exactly at the notice allowed, one second inside refused.
- Moving to an adjacent or overlapping interval of the booking's own old slot (17:00-19:00 to 18:00-20:00) works and never conflicts with itself.
- A booking made before this slice, or under a policy without reschedule values, cannot be rescheduled; cancelling after a reschedule uses the new start for the refund tier.
- A direct SQL update of a booking's interval without the history row is refused by the database.

## Task 1: Change record and policy draft addendum (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-16-phase-1-slice-4-waiver-extension.md`, `docs/OPERATIONS/RESCHEDULE-POLICY-DRAFT.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `CHANGELOG.md`

- [ ] **Step 1:** Write the change record from `TEMPLATE.md`: scope is reschedule of a confirmed booking under TJ-R3; state that it brings forward what REQ-005 OD-6 deferred and that the product owner asked for it; approver name and end date **to be entered**; risks: OD-6, DR-17/25 values, price-difference handling, the interval-mutation guard may change when DR-53 is decided; rollback is reverting the slice branch and rebuilding the local database.
- [ ] **Step 2:** Write the draft policy: what may move, limit and notice from the policy version, same price, same venue, one transaction, what is recorded, what is not written (override, price differences, count limit). Every value **[CONFIRM WITH VENUE]**.
- [ ] **Step 3: Verify:** `bash scripts/check-traceability` prints `traceability check passed`.

## Task 2: Reschedule values in the cancellation policy (migration 0013, part 1)

**Files:**
- Create: `backend/migrations/0013_reschedule.sql`
- Modify: `backend/internal/cancellation/cancellation.go`, `cancellation_test.go`, `integration_test.go`, `backend/tests/sql/rls_cancellation_policies_test.sql`

**Interfaces:**
- Produces (SQL): `cancellation_policies` gains `reschedule_limit smallint NULL CHECK (reschedule_limit >= 0)` and `reschedule_min_notice_hours integer NULL CHECK (reschedule_min_notice_hours >= 0)`, with a CHECK that both are null or both set; `cancellation_policies_immutable()` is replaced so the compared row includes both new columns.
- Produces (Go): `Policy` gains `RescheduleLimit, RescheduleNoticeHours *int`; `Validate` enforces both-or-neither and non-negative; `Snapshot()` writes `reschedule_limit` and `reschedule_notice_hours` only when set; `ParseSnapshot` reads them (absent means nil); `func (p Policy) CanReschedule() bool` is true only when both are set and the limit is above 0; `Publish` and `LoadPublished` carry the fields.

- [ ] **Step 1: Write failing tests:** Go unit (validation both-or-neither, negative values, snapshot round trip with and without the fields, an old-format snapshot parses with nil fields and `CanReschedule()` false, limit 0 means no reschedule); SQL (edit of either new column on a published row refused, half-set pair refused). Run; Expected: FAIL.
- [ ] **Step 2:** Write the policy part of migration 0013; migrate and run SQL tests; Expected: PASS.
- [ ] **Step 3:** Implement the Go changes; run `go test ./internal/cancellation/`; Expected: PASS.

## Task 3: Reschedule history and the booking guard (migration 0013, part 2)

**Files:**
- Modify: `backend/migrations/0013_reschedule.sql`, `backend/internal/platform/testdb/testdb.go` (cleanup list)
- Create: `backend/tests/sql/rls_reschedule_test.sql`

**Interfaces:**
- Produces (SQL): `bookings.reschedule_count integer NOT NULL DEFAULT 0 CHECK (>= 0)`; `booking_reschedules(id, organization_id, booking_id, reschedule_no int, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id uuid, reason text NOT NULL, at timestamptz, UNIQUE(booking_id, reschedule_no), FK (booking_id, organization_id) to bookings, CHECK from and to intervals valid)` insert and select only for the runtime role; `bookings_guard()` replaced: court, interval and `reschedule_count` may change only together, only while `status = 'confirmed'`, only if `NEW.reschedule_count = OLD.reschedule_count + 1`, and only if a `booking_reschedules` row with `reschedule_no = NEW.reschedule_count` and matching from and to values exists in the same transaction (`xmin = txid_current()::xid`); all other immutable columns stay immutable. `GRANT UPDATE (court_id, starts_at, ends_at, reschedule_count) ON bookings` to the runtime role. The `venue_id` of the new court must equal the booking's (the existing composite foreign key `(court_id, venue_id, organization_id)` enforces it).

- [ ] **Step 1: Write the failing SQL test:** direct interval update refused; update with the history row but without the count increase refused; count increase with a history row for different values refused; a valid pair accepted; a second reschedule increments again; update on a non-confirmed booking refused; court of another venue refused; history table insert-only and tenant-isolated; runtime role cannot update history. Run; Expected: FAIL.
- [ ] **Step 2:** Complete migration 0013; migrate and run SQL tests; Expected: PASS.

## Task 4: `booking.Reschedule` (service)

**Files:**
- Create: `backend/internal/booking/reschedule.go`
- Create: `backend/internal/payment/reschedule_integration_test.go` (tests live in `payment` because the helpers there create confirmed bookings)
- Modify: `backend/internal/booking/booking.go` (share the quote helper with `Create`), `backend/internal/testfixture/testfixture.go` (`AddCourt`)

**Interfaces:**
- Consumes: `occupancy.Release`, `occupancy.CreateHold`, `pricing.LoadPublished`, `pricing.Resolve`, `cancellation.ParseSnapshot`, `outbox.Enqueue`.
- Produces: `type RescheduleInput struct{ BookingID, ActorID, Reason, NewCourtID string; NewStart, NewEnd, Now time.Time }`; `type RescheduleResult struct{ Booking Booking; RescheduleNo int; Changed bool }`; `func Reschedule(ctx, tx pgx.Tx, in RescheduleInput) (RescheduleResult, error)`; errors `ErrRescheduleNotAllowed` (not confirmed, or the snapshot has no reschedule values), `ErrRescheduleLimit`, `ErrRescheduleNotice`, `ErrPriceDiffers`, `ErrWrongVenue`. A slot conflict returns `occupancy.ErrSlotUnavailable` and other policy violations the occupancy errors, and the caller must roll back.
- Behaviour, one transaction: lock the booking; if it already has the requested court and interval return `Changed = false` (idempotent); require `confirmed` and a snapshot with `CanReschedule()`; `reschedule_count >= limit` gives `ErrRescheduleLimit`; `old start - Now` below the notice gives `ErrRescheduleNotice` (exactly the notice is allowed); the new court must belong to the booking's venue; the new interval priced by `pricing.Resolve` must equal the stored total; release the old occupancy, `CreateHold` for the new interval with the same source, set `hold_expires_at` to NULL, mark bookings of removed expired holds `expired`; insert the history row (reason and actor required), update the booking, write a `booking_events` row (`confirmed` to `confirmed`, reason `rescheduled: ...`) and enqueue `booking.rescheduled` with the dedupe key `booking.rescheduled:<id>:<no>`.

- [ ] **Step 1: Write failing tests:** `TestReschedule_MovesOnceKeepingPaymentAndLedger` (new slot, same court; payment, ledger untouched; occupancy moved and permanent; history row; event; outbox event; `FindOrphans` empty); `TestReschedule_OtherCourtSameVenue`; `TestReschedule_TJ_AC_11_TargetTakenLeavesOriginalUnchanged` (another confirmed booking on the target; the caller's transaction rolls back; old occupancy, count and history unchanged); `TestReschedule_TJ_AC_9_SecondRescheduleRefused`; `TestReschedule_TJ_AC_10_NoticeBoundary` (exactly 24 hours allowed, one second less refused); `TestReschedule_OverlappingOwnOldInterval` (17-19 to 18-20); `TestReschedule_PriceDiffersRefused` (evening court rule); `TestReschedule_WrongVenueRefused`; `TestReschedule_NotAllowedWithoutPolicyValues` (policy without values, no policy, old-format snapshot, limit 0); `TestReschedule_NotConfirmedRefused`; `TestReschedule_RepeatIsNoOp` and `TestReschedule_ParallelSameRequestOneMove` (10 goroutines); `TestReschedule_ParallelDifferentTargetsOneWins`; `TestReschedule_CancelAfterUsesNewStartForRefund`; `TestReschedule_CrossTenantFailsClosed`; `TestReschedule_InputsValidated`. Run; Expected: FAIL.
- [ ] **Step 2:** Implement `Reschedule` and the shared quote helper; run the new tests; Expected: PASS.
- [ ] **Step 3: Negative control:** temporarily remove the `FOR UPDATE` lock in `LockForUpdate` and run the two parallel tests 25 times; Expected: FAIL in some rounds; restore from a backup copy and rerun; Expected: PASS 25 of 25.
- [ ] **Step 4:** `bash scripts/check.sh`; Expected: exit 0.

## Task 5: End-to-end Troops scenario, documentation and handoff

**Files:**
- Create: `backend/internal/payment/e2e_reschedule_test.go`, `docs/OPERATIONS/PHASE_1_SLICE_4_HANDOFF.md`
- Modify: `backend/seeds/troops_sukumwit_dev.sql` (placeholder reschedule values on a new policy version is not possible because published versions are immutable; instead change the placeholder policy row, which exists only in the dev seed), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md`, `CHANGELOG.md`, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (TJ-R3 status), `docs/REQUIREMENTS/T1-REQ-005-AVAILABILITY-BOOKING.md` (a one-line note under OD-6 that a Troops-only slice exists, without changing the decision)

- [ ] **Step 1:** `TestE2E_TroopsReschedule`: book 17:00-19:00, pay by slip, verify, reschedule to the next day at the same hours, move once more refused, cancel and check the refund tier uses the new start, ledger balanced, no orphans. Run; Expected: PASS.
- [ ] **Step 2:** Write the handoff note in the format of `PHASE_1_SLICE_3_HANDOFF.md`; update the other documents using only results from actual runs.
- [ ] **Step 3:** Final `bash scripts/check.sh`; Expected: exit 0; report the test counts truthfully.
