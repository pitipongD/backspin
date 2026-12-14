# ADR-014: Court occupancy and booking concurrency model

- **Status:** Accepted (2026-11-30), as drafted, by the product owner via chat instruction; a named individual should be entered below for the record
- **Register entry:** `docs/ADR/ADR-0002-OPEN-DECISIONS.md`, decision DR-02
- **Owners (role):** Architecture
- **Related:** BR-002, BR-003, BR-004; REQ-003, REQ-005, REQ-013; T1-AC-015, 016, 018, 087, 091; ADR-013

## Context
_Historical: this describes the position before acceptance; `SYSTEM_ARCHITECTURE.md` §6 and `DATABASE_DESIGN.md` now follow this ADR._

`SYSTEM_ARCHITECTURE.md` §6 and `DATABASE_DESIGN.md` propose a GiST exclusion constraint on `bookings`. That alone cannot cover everything that must block a court: maintenance blackouts, turnover buffers, tournament matches, and holds whose `expires_at` has passed but whose status has not yet been changed. A constraint cannot call `now()`, so an expired hold would keep blocking until a worker flips it. A booking/blackout race (T1-AC-087) cannot be resolved by a constraint on one table only. Redis locks must not be the correctness mechanism.

## Decision
1. **One occupancy table** is the single blocking mechanism for a court:
   `court_occupancy(id, court_id, organization_id, source_type, source_id, during tstzrange, hold_expires_at NULL, created_at)`
   with `EXCLUDE USING gist (court_id WITH =, during WITH &&)` (requires the `btree_gist` extension).
   `source_type` is one of `booking`, `blackout`, `tournament_block`.
2. **Half-open ranges `[start, end)`** (BR-003), in UTC. Turnover buffer is applied as a trailing pad: `during = [start, end + buffer)`. The booking row keeps the real start and end. The buffer value is snapshotted so later config changes do not move existing reservations.
3. **Blocking states** of a booking (`held`, `awaiting_payment`, `confirmed`, `checked_in`) have an occupancy row. Moving to a non-blocking state (`expired`, `cancelled`, `rejected`, `no_show`) deletes it in the same transaction. Completed bookings may keep their row.
4. **Hold creation transaction:** lock the court row `FOR SHARE`; delete any occupancy rows for that court overlapping the requested range whose `hold_expires_at < now()`, marking their bookings `expired` in the same transaction; insert the new occupancy row and the booking; commit. Concurrent overlapping inserts conflict on the exclusion constraint and the loser gets `BOOKING_SLOT_UNAVAILABLE`. No lock is needed between holds for different intervals.
5. **Confirmation transaction:** `SELECT ... FOR UPDATE` the booking and its occupancy row, verify `hold_expires_at > now()` and valid payment, clear `hold_expires_at`, set `confirmed`. If the occupancy row is gone because the hold expired and was cleared, confirmation fails and the late-payment path (REQ-005 T1-AC-092) applies.
6. **Blackouts (maintenance):** applying a blackout takes the court row `FOR UPDATE` (waits for in-flight holds, blocks new ones), computes the free sub-ranges inside the interval, inserts `blackout` occupancy rows for them, and emits `booking.conflict_detected` for confirmed or pending bookings that overlap. When each such booking is cancelled or rescheduled through the resolution workflow, its freed range is claimed by the blackout in that transaction. The blackout record itself stays in `court_blackouts`.
7. **Tournament use** inserts `tournament_block` rows through the same path, after the cross-tenant grant check from ADR-013.
8. **A background worker** also expires holds as an optimisation and cleanup. Correctness never depends on it (T1-AC-091). **Note (2026-12-24, slices 9, 11 and 13):** every path that removes an expired hold (the sweeper, `CreateHold`, `ApplyBlackout`) locks the owning booking first and skips bookings locked elsewhere, then deletes the occupancy row; the order is booking, then occupancy row, the same as a slip verification.
   **Note (2026-12-24, slice 16):** a late verification that re-claims a slot (`booking.Reclaim`, DR-09) takes the court row `FOR UPDATE` after locking the booking and before touching occupancy rows, so it queues behind in-flight hold creations (which hold the court `FOR SHARE`) instead of waiting on their uncommitted occupancy rows. The lock order for this path is booking, court, occupancy. The normal confirmation (item 5) updates an existing row and is unchanged.
9. **A consistency job** verifies every blocking booking has exactly one matching occupancy row and every occupancy row has a live source; discrepancies alert.
10. Only the booking, courts and scheduling application services write `court_occupancy`; direct writes are denied by database permissions.

## Alternatives considered
- **Exclusion constraint on `bookings` with a status predicate:** cannot represent blackouts, tournament blocks, buffers or expiry; would force trigger or application checks that are race-prone. Rejected.
- **Trigger-based overlap checks under SERIALIZABLE isolation:** works but pushes retries into every writer and is harder to reason about than a declarative constraint. Kept as fallback if `btree_gist` is unavailable on the chosen host.
- **Redis distributed lock plus pre-check:** violates the rule that Redis is never the sole correctness guarantee. Rejected.
- **Per-court row lock for all writers:** simple and correct but serialises all holds on a popular court. Used only for blackout application.

## Consequences
- The logical model in `DATABASE_DESIGN.md` changes: add `court_occupancy`; `booking_holds` becomes an attribute (`hold_expires_at`) or is kept only as an idempotency/audit record, with one status source (DR-05).
- Availability queries read operating hours minus `court_occupancy` for the range.
- Requires the `btree_gist` extension on the managed PostgreSQL (check at ADR-005 / ADR-015).
- Booking, cancellation and expiry code must always modify booking and occupancy together; this is enforced by one domain service and tested.

## Required verification
- Concurrent overlapping hold test (many parallel attempts, exactly one wins) (T1-AC-015).
- Adjacent bookings allowed; buffer blocks adjacency when configured (T1-AC-018).
- Expired hold treated as non-blocking without the worker running (T1-AC-091).
- Hold, confirmation and expiry race with payment callback.
- Blackout vs hold concurrency (T1-AC-087) and blackout over confirmed bookings producing conflict events.
- Consistency job detects a deliberately orphaned row.
- Load test of a popular evening slot for contention and latency.

## Open points
- Whether completed bookings keep or drop occupancy rows (storage vs simplicity). BR-004 says all states outside `held`, `awaiting_payment`, `confirmed`, `checked_in` release the court, so keeping a row for `completed` needs either a BR-004 clarification or removal of the row.
- Occupancy for `disputed` bookings (BR-004 treats `disputed` as non-blocking). T1-REQ-005 therefore allows `disputed` only after the interval has ended; whether a dispute before play should block the slot needs a BR-004 decision.
- Late payment after hold expiry (DR-09): item 5 rejects confirmation when `hold_expires_at <= now()` even if the interval is still free. If DR-09 keeps "re-validate and confirm if still free", define a re-claim step that inserts a fresh occupancy row under the exclusion constraint. **Note (2026-12-23, slice 11):** DR-09 keeps "re-validate and confirm if still free"; the slip path does it through `occupancy.Reclaim` and a trigger-guarded `expired -> confirmed` (proposal in `CHANGE_RECORDS/2026-12-23-phase-1-slice-11-waiver-extension.md`); item 5 still rejects a plain confirmation of a booking whose hold ran out.
- Maximum retry/backoff when a blackout application races with new holds.
- Behaviour for multi-court bookings (not in launch scope).

## Implementation note: booking row before hold, hold expiry copy (slice 20, 2026-12-26)
`booking.Create` now inserts the booking row first and then takes the hold (booking, court, occupancy: the order of this ADR), because the actor-mode policy for occupancy admits a write only for a booking of the caller (ADR-013 note). `bookings.hold_expires_at` is a display copy of the hold expiry for the booking's owner; occupancy stays the source of truth for blocking. In actor mode a transaction cannot delete another player's expired hold; the player service clears expired holds in a separate system transaction first, and a hold that expires in between ends as `ErrSlotUnavailable` (409), the caller retries.

## Approval
Approver: product owner (name to be recorded) Date: 2026-11-30 Decision: Accepted as drafted, no changes. Open points listed above remain to be resolved during schema review.
