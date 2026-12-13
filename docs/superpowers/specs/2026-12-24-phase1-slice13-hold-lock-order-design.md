# Design: Phase 1 slice 13 (Troops) — one lock order for every path that clears expired holds

Status: **Draft for approval** (2026-12-24). A hardening slice: no new capability. Branch from the tip of `phase1-slice12-daily-report` (PRs 10 to 13 are unmerged). Short design per the small-change rule; a plan follows approval.

## Intent and why
Slice 11 found that the sweeper cleared an expired hold's occupancy row first and locked the booking second, while a slip verification locks the booking first and then touches that booking's row. Run together they deadlocked; PostgreSQL aborted one side and staff would have seen an error. The sweeper was fixed. The same order still exists wherever an expired hold is removed to make room for something else:
- `occupancy.CreateHold` (used by `booking.Create` and `booking.Reschedule`) deletes overlapping expired rows, and the caller then locks those bookings in `markExpired`;
- `occupancy.ApplyBlackout` does the same for the bookings it frees.

A customer booking a slot whose old hold has just lapsed, at the moment staff verify that old hold's slip, can therefore still end in a deadlock error. This slice makes every path use the order **booking first, occupancy second**.

## Goals
- A shared helper in `occupancy` clears expired overlapping holds in the new order: first lock the owning bookings (`SELECT ... FROM bookings WHERE id IN (...) ORDER BY id FOR UPDATE OF b SKIP LOCKED`), then delete the expired rows of the locked bookings and of non-booking sources, and return those source IDs. `CreateHold` and `ApplyBlackout` both call it.
- The booking that a verification (or any other writer) holds is skipped, so its expired row stays in place. For `Create` this means the exclusion constraint refuses the new hold: the caller gets `ErrSlotUnavailable` instead of a deadlock or a wait. This is the right answer, because that booking may be about to be confirmed by the late-slip re-claim (slice 11); a retry a moment later finds the slot free if it was not.
- Tests prove it: a booking locked elsewhere is not touched by `CreateHold` or `ApplyBlackout`; a race of `booking.Create` against `payment.VerifySlip` on the same expired slot never returns a deadlock error and never produces two live rows; an unlocked expired hold is still cleared exactly as before (existing tests unchanged).

## Non-goals
Changing `Release`, `occupancy.ExpireDue` (kept for other callers), the transition table, the hold TTL, the re-claim rules, or any API. No migration.

## Anti-goals
- A hold that is still live ever being deleted, or a new hold overlapping a live one.
- A booking left `held` or `awaiting_payment` with its row removed and no `expired` mark (the helper returns only locked bookings' IDs, and the callers still mark them expired).
- Waiting indefinitely on a lock: nothing in the new path waits on a booking another transaction holds.

## Facts found in the code
- `CreateHold` already locks the court row `FOR SHARE`, and `ApplyBlackout` locks it `FOR UPDATE`; those stay first.
- The `source_id = $5` clause of `CreateHold` also clears the same source's own expired row (reschedule, retry); that booking is already locked by the caller's transaction, so locking it again is a no-op.
- `booking.markExpired` locks each returned booking and moves `held` and `awaiting_payment` to `expired`; it stays as it is.

## Approaches
A. **Shared helper in `occupancy` with the booking lock taken in SQL (chosen).** One place, no new Go dependency between packages (occupancy already names `bookings` only in SQL elsewhere? it does not today; this adds one SQL-level reference, noted below).
B. Let the callers lock first (`booking.Create` locks candidate bookings before calling `CreateHold`). Keeps `occupancy` ignorant of bookings but duplicates the logic in `Create`, `Reschedule` and the blackout path.
C. Leave it: the window is narrow and PostgreSQL resolves it by aborting one side. Rejected: the error reaches staff during a verification, and the fix is small.

Noted cost of A: `occupancy` now reads the `bookings` table by name in one query, a layering shortcut. `occupancy` rows already carry `source_type = 'booking'`, so the dependency exists in the data; it is recorded in the handoff.

## Tests (written first; each new check gets a named negative control)
- `occupancy`: hold a booking row `FOR UPDATE` in one transaction, call `CreateHold` over its expired slot in another: it returns `ErrSlotUnavailable` without waiting and the row is still there; the same for `ApplyBlackout` (the booking is reported as a conflict or left, never silently freed); after release the next call clears it.
- `payment` (race): 25 rounds of `booking.Create` for the slot of an expired hold against `VerifySlip` of that hold's slip: no `deadlock` error from either side; the slot ends either confirmed for the paid booking (re-claim) or held by the new customer, never both.
- Negative controls: remove `SKIP LOCKED` (the wait test fails); delete rows without the locked-booking filter (the lock test fails); restore the old order (the race test shows the deadlock, as the sweeper's did).

## Left to the builder (my calls)
Helper name and file; whether `ApplyBlackout` keeps its separate result field names (it does).

## Open points for the handoff
The layering note above; callers outside `booking` that later clear expired holds must use the same helper; multi-process behaviour is still only tested with goroutines.
