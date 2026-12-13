# Phase 1 slice 4 (Troops): handoff note for review

**Status:** Draft, written 2026-12-16 on branch `phase1-slice4-reschedule`. Built under `CHANGE_RECORDS/2026-12-16-phase-1-slice-4-waiver-extension.md`; no requirement is approved and nothing here is a decision. Plan: `docs/superpowers/plans/2026-12-16-phase1-slice4-reschedule.md`. Nothing is committed yet.

**This slice brings forward something a recorded decision deferred:** T1-REQ-005 OD-6 (DR-25) says reschedule is a later release and that at launch a player cancels and rebooks. The product owner asked for it for the Troops pilot. OD-6 itself is unchanged.

## What was built
| Area | Files | Covers |
|---|---|---|
| Reschedule limit and minimum notice as venue data in the versioned cancellation policy; copied into the booking's policy snapshot; both set or both null; snapshots without them mean "no reschedule" | `backend/migrations/0013_reschedule.sql`, `backend/internal/cancellation` | TJ-R3, BR-007, T1-AC-100 |
| `booking_reschedules` history (insert-only, tenant isolated), `bookings.reschedule_count`, a stricter `bookings_guard` (court and interval change only on a confirmed booking, count +1, with a history row naming exactly the old and new values), a deferred check that a history row has its move | `0013_reschedule.sql` | BR-004, ADR-013 |
| `booking.Reschedule`: limit and notice from the booking's own snapshot, same venue, same price, release and re-hold inside a savepoint, history, `booking_events` row, `booking.rescheduled` outbox event; repeat is a no-op | `backend/internal/booking/reschedule.go`; `priceQuote` extracted from `Create` | TJ-AC-9, 10, 11 |
| Test support | `testfixture.AddCourt`, `testfixture.Day`; `booking_reschedules` in the cleanup list | |
| Dev seed: the placeholder policy row now has reschedule values (once, 24 h) | `backend/seeds/troops_sukumwit_dev.sql` | dev only |
| SQL test | `backend/tests/sql/rls_reschedule_test.sql`; `rls_cancellation_policies_test.sql` extended | |
| Documents | `RESCHEDULE-POLICY-DRAFT.md`, the slice 4 change record | |

## Verified by actual runs (2026-12-16)
- `bash scripts/check.sh` exit 0 (secret scan, traceability, migrations 0001 to 0013, gofmt, vet, build, `go test -race -p 1 ./...`, frontend build, `npm audit`, 11 SQL test files).
- `go test -race -p 1 -v ./...` with the same environment as `check.sh`: 168 top-level tests passed, 0 failed, 0 skipped. New in this slice: 22 (cancellation 4, payment 18: 17 reschedule tests, among them one with three sub-cases, and the end-to-end test; booking package 0, because the reschedule tests live in `payment` where the confirmed-booking helpers are).
- Negative control: with the row lock removed from `booking.LockForUpdate`, `TestReschedule_ParallelSameRequestOneMove` and `TestReschedule_ParallelDifferentTargetsOneWins` failed in roughly 30 of 50 runs (duplicate history key, "source already holds a different interval"); with the lock restored all 25 rounds of both passed.
- 10 parallel identical requests: one move and one history row. Two parallel requests to different targets: one wins, the other gets `ErrRescheduleLimit`.
- A failed move (target taken) leaves the caller's transaction usable and the booking, occupancy and history unchanged.

## Not built, not verified
- *Update 2026-12-18: audit events for the actions of this slice were added in slice 6 (`PHASE_1_SLICE_6_HANDOFF.md`); the audit-related items below are therefore no longer entirely open, but the actor is still unchecked (DR-04).*
- No HTTP, identity, authorization, audit events (actor, reason and times are stored in the history row and the booking event only), notifications to affected participants, OpenAPI.
- Not built: staff override of the limit or notice (TJ-AC-10 says "unless staff override"; needs permission, reason and audit), extra charge or refund for a different price, rescheduling before payment, coach, package and tournament reschedule, the per-customer cancellation count.
- Not run: load tests, vulnerability scan beyond `npm audit`, SAST, frontend lint. No fresh-context code review has been done on this slice yet.
- The values (once, 24 hours) are the Journey PDF's, not confirmed by the venue.

## Rulings made while building (proposals for the reviewer)
1. Reschedule is built although OD-6 deferred it (product owner's request); it is inactive for any policy version without reschedule values.
2. Limit and notice live in the policy version and the booking's snapshot. A booking made before this slice, or under a policy without the values, or with limit 0, cannot be rescheduled. A later policy never changes what an existing booking may do (`TestReschedule_UsesSnapshotNotLivePolicy`).
3. Notice is `current start - request time`, compared as a duration; exactly the notice is allowed, one second less is refused. A request after the start is refused by the same rule.
4. The price must equal the stored total. It is recomputed from the venue's current published rules for the new court and interval, so a court-specific rule or a different duration can block a move. The booking's original quote snapshot is not rewritten; the history row records the move.
5. The move runs in a savepoint inside the caller's transaction. A conflict returns `occupancy.ErrSlotUnavailable` (or a policy error) and leaves the caller's transaction usable.
6. The database guard enforces the record and the sequence (confirmed, count +1, matching history row), not the limit, notice or price: the runtime role holds UPDATE on `court_id`, `starts_at`, `ends_at`, `reschedule_count`, so code other than `Reschedule` could move a booking with a history row. Moving that check into the database would need the limit in a column of the booking.
7. A repeat of a request that already succeeded is a no-op only while the booking is still confirmed and at the requested place; after a cancellation the same request is refused as `ErrRescheduleNotAllowed`.
8. A reschedule writes a `booking_events` row `confirmed -> confirmed` with reason `rescheduled: <reason>` and queues `booking.rescheduled` with dedupe key `<booking>:<no>`.
9. A new court that is missing or hidden by tenant isolation returns `ErrCourtNotBookable`; a court of another venue returns `ErrWrongVenue`.
10. Opening hours, slot alignment, horizon and buffer are checked on the new interval by the same hold logic as a new booking, with the request time as "now".
11. Cancelling after a reschedule uses the booking's current start for the refund tier (`TestReschedule_CancelAfterUsesNewStartForRefund`).
12. During development migration 0013 had been applied locally and then edited, which the checksum guard refuses. I reverted my own part by hand in the local development database (dropped the two policy columns, restored the earlier trigger function, deleted the `schema_migrations` row) and applied the final file. Nothing outside this branch and this local database was touched. Anyone who applied an earlier draft of 0013 must do the same or rebuild the local database.
13. The dev seed's policy row now has the reschedule values; a local database that already has that row keeps the old one (published policies are immutable and the seed uses `ON CONFLICT DO NOTHING`).

## Decisions that can force rework
OD-6 and DR-25 (whether and when reschedule exists), DR-17 (values), price-difference handling (extra charge or refund), DR-24 (audit events), DR-04 (who may reschedule: the customer, staff, an override), DR-53 (disputed exits, and whether occupancy rows may change interval), DR-55 part B, TJ-R3's cancellation count (shares the policy row).
