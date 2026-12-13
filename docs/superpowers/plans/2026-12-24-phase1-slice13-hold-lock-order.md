# Phase 1 Slice 13 (Troops): One Lock Order For Clearing Expired Holds Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `CreateHold` and `ApplyBlackout` lock the bookings that own expired holds before deleting their occupancy rows, skipping bookings locked elsewhere, so they cannot deadlock with a slip verification.

**Architecture:** One unexported helper in `internal/occupancy` does "lock owning bookings (id order, `SKIP LOCKED`), then delete the expired rows of the locked bookings and of non-booking sources, return the source IDs". Both callers use it. No migration, no API change.

**Tech Stack:** Go 1.27.4, pgx v5, PostgreSQL 18, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-24-phase1-slice13-hold-lock-order-design.md`

## Global Constraints

- No new dependency, no migration, no new privilege (the runtime role already `SELECT`s and row-locks `bookings` for its own tenant: `booking.LockForUpdate` does it).
- `occupancy.ExpireDue` is left unchanged (other callers). The helper never deletes a live hold (`hold_expires_at < now` only) and never deletes the row of a booking it could not lock.
- A skipped (locked) booking's row stays; the exclusion constraint then makes the new hold fail with `ErrSlotUnavailable`. Nothing waits on a booking another transaction holds.
- Commits: none in this plan; the user asks for the commit. Create branch `phase1-slice13-hold-lock-order` from the tip of `phase1-slice12-daily-report` before the first edit.
- Test env: `/private/tmp/claude-501/s/903802699700/scratchpad/env.sh` exports the `TEST_DATABASE_*` variables (never print `.env`); run Go tests with `-p 1 -timeout`; gate `bash scripts/check.sh` with `/Applications/Docker.app/Contents/Resources/bin` on PATH. No `timeout` command on this Mac.

## Review Focus

- A booking locked by another transaction (a verification in progress) is left alone by `CreateHold`, `Reschedule` and `ApplyBlackout`; the caller sees `ErrSlotUnavailable` (or the blackout reports the booking), not a wait or a deadlock.
- A hold that is still live is never deleted; an expired hold of an unlocked booking is cleared exactly as before and its booking is marked expired by the caller.
- `Reschedule` clears the same booking's own expired row (`source_id = $5` clause); that booking is locked by the caller's transaction already and must still be cleared.
- Non-booking expired rows (tournament holds) are still cleared.
- A test that must fail on the old order: `booking.Create` racing `VerifySlip` shows the deadlock before the fix.

---

### Task 1: Helper, `CreateHold` and `ApplyBlackout`

**Files:**
- Modify: `backend/internal/occupancy/occupancy.go` (add helper, use it in `CreateHold`), `backend/internal/occupancy/blackout.go` (use it)
- Test: `backend/internal/occupancy/lock_order_integration_test.go` (new; copy the fixture helpers of `integration_test.go`/`reclaim_integration_test.go`)
- Test: `backend/internal/payment/lock_order_race_integration_test.go` (new)

**Interfaces:**
- Produces: `func clearExpiredHolds(ctx context.Context, tx pgx.Tx, courtID string, now time.Time, from, to time.Time, selfSource string) ([]string, error)` (unexported). It selects the `court_occupancy` rows of `courtID` with `hold_expires_at < now` that overlap `[from, to)` or whose `source_id` equals `selfSource` (empty string matches nothing: pass a value that cannot match, e.g. the NIL uuid, when there is no self source), locks their bookings with `SELECT b.id::text FROM bookings b WHERE b.id IN (...) ORDER BY b.id FOR UPDATE OF b SKIP LOCKED`, deletes the matching rows whose `source_type <> 'booking'` or whose `source_id::text` is among the locked IDs, and returns the deleted `source_id`s. `CreateHold` returns them as `Hold.ExpiredSourceIDs`; `ApplyBlackout` as `BlackoutResult.ExpiredSourceIDs`.

- [ ] **Step 1: Write failing tests.**
  - `TestCreateHold_SkipsABookingLockedElsewhere`: create a booking row via `booking.Create` is not available in the occupancy package (import cycle), so insert a `bookings` row and an expired `court_occupancy` row for it with the owner connection (pattern of `tests/sql`), hold the booking `FOR UPDATE` in one open tenant transaction (channel handshake, `sync.Once` release in a `defer`), call `CreateHold` over that slot in a second tenant transaction with a 5 s context: expect `ErrSlotUnavailable`, elapsed under 2 s, the expired row still present. After the first transaction ends, the same call succeeds and `ExpiredSourceIDs` contains the booking.
  - `TestApplyBlackout_SkipsABookingLockedElsewhere`: same setup; the blackout returns without waiting, the locked booking's row is still there and is not in `ExpiredSourceIDs`; after release a second blackout clears it.
  - `TestCreateHold_StillClearsUnlockedAndNonBookingExpiredHolds`: an expired row of an unlocked booking and an expired row with `source_type = 'tournament'` over the slot are both cleared and the hold succeeds (include the tournament row only if the table allows that `source_type` with a plain insert; otherwise assert only the booking row and record a ruling).
  - `TestCreateHold_NeverDeletesALiveHold`: a live (unexpired) hold over the slot stays; the new hold gets `ErrSlotUnavailable`.
  - In the payment package, `TestPayment_CreateRacingLateVerifyNeverDeadlocks`: 25 rounds, each with a fresh fixture: booking A with a pending slip whose hold has expired by `late`; goroutine 1 `VerifySlip(A)` at `late`, goroutine 2 `booking.Create` of customer B for A's slot at `late`. Assert: neither returns an error containing `deadlock`; the only acceptable errors are `occupancy.ErrSlotUnavailable` from `Create`; afterwards exactly one of A and B holds the slot (`SELECT count(*) FROM court_occupancy WHERE court_id = $1` equals 1) and never two live rows.
- [ ] **Step 2: Run to verify they fail.** Run: `go test -p 1 ./internal/occupancy -run 'SkipsABooking|StillClears|NeverDeletes' -count=1 -timeout 120s` and `go test -p 1 ./internal/payment -run CreateRacing -count=3 -timeout 200s`. Expected: the two skip tests fail by waiting past the 5 s context (or `ErrSlotUnavailable` missing); the race test fails with `deadlock detected (SQLSTATE 40P01)` in at least one round (if it never fails on the old code in three runs, record that as a ruling and rely on the two skip tests).
- [ ] **Step 3: Implement** `clearExpiredHolds` and call it from `CreateHold` (replacing its `DELETE ... RETURNING`) and `ApplyBlackout` (replacing its `DELETE ... RETURNING`). Keep the court row locks that precede them. In `CreateHold` the overlap range is the padded `[lo, hi)` and `selfSource` is `in.SourceID`; in `ApplyBlackout` the range is `[in.Start, in.End)` and there is no self source.
- [ ] **Step 4: Run to verify they pass.** Run: `go test -p 1 ./internal/occupancy ./internal/booking ./internal/payment ./internal/availability -count=1 -timeout 300s`. Expected: ok everywhere (existing `CreateHold`, `Reschedule`, blackout and sweep tests unchanged).
- [ ] **Step 5: Negative controls** (restore each): remove `SKIP LOCKED` → the skip tests fail; delete the rows without the locked-booking filter → the skip tests fail; restore the old delete-then-lock order → the race test shows the deadlock (or, if it never did, only the skip tests are claimed).

### Task 2: Documentation and gate

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_13_HANDOFF.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-12-24-phase-1-slice-13-waiver-extension.md` ("Extension 14", approver name and end date blank)
- Modify: waiver pointer, `PHASE_1_BACKLOG.md` row, `PHASE_1_GATE_STATUS.md` row, `CHANGELOG.md`, the slice 11 handoff open point (one line: the `booking.Create` lock order is now fixed in slice 13), `docs/ADR/ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md` item 8 note (lock order: booking before occupancy row)

- [ ] **Step 1: Docs.** The handoff records what changed, the real test counts, negative controls and their results, the layering note (occupancy reads `bookings` by name in one SQL statement), that `Create` can now answer `ErrSlotUnavailable` for a slot whose old hold is being verified, that multi-process behaviour is only tested with goroutines, and that no fresh-context review was run unless the user asks.
- [ ] **Step 2: Gate.** Run `bash scripts/check.sh`. Expected: exit 0, "all local checks passed". Then `go test -race -p 1 -count=1 -v ./...` and count `--- PASS`, `--- FAIL`, `--- SKIP` (baseline 297 passed, 0 failed, 0 skipped; 14 SQL test files, no new one). Also run the race test with `-count=5`.
- [ ] **Step 3: Report** in Thai with real numbers and rulings; do not commit.
