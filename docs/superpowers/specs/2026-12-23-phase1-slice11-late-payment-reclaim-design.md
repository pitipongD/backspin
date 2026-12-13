# Design: Phase 1 slice 11 (Troops) — confirm a late-verified slip when the slot is still free

Status: **Draft for approval** (2026-12-23). Design only; nothing is built. Follows the slice 1–10 pattern: waiver-extension change record, plan under `docs/superpowers/plans/`, handoff note.

## Intent and why
Troops customers pay by bank slip and staff verify it by hand, which easily takes longer than the hold. Today a slip verified after the hold expired is ledgered but the booking is **never** confirmed, even when the court is still free: the booking becomes `expired` and an open `late_payment` exception waits for a refund. DR-09 (decided 2026-11-30) says the opposite: re-validate, confirm if the slot is still free, otherwise refund. Slice 9 makes the case common, because the sweeper now frees and expires holds on time.

This slice builds DR-55 part B option 1 for the manual slip path: a guarded `expired → confirmed` re-claim inside the verification transaction.

## Rules (product owner, 2026-12-23, and proposed defaults)
- **Cut-off (owner):** a late slip is re-claimed only while the booking's start is still in the future, and only if the slot is still free. No maximum lateness after expiry.
- **Price (proposed default):** the booking is confirmed at the price already paid. Verification already refuses an amount different from the intent, and the intent equals the booking's own quote snapshot, so no new quote and no re-pricing (DR-08: an issued quote is honoured).
- **Where it runs (proposed):** in the same transaction as the verification, not as a later event consumer. Receipt, re-claim and the closing of the exception then succeed or fail together.
- **Not free or too late:** unchanged: receipt ledgered, booking `expired`, `late_payment` exception stays open for the refund path (slice 3).

## Goals
- `payment.VerifySlip` returns a new outcome `confirmed_late` when it confirms a late slip, with the booking `confirmed`, a permanent occupancy row, the `late_payment` exception resolved (if one was opened) and one `booking.confirmed` event.
- The database allows `expired → confirmed` **only** when a succeeded payment and an open `late_payment` exception exist for that booking (trigger guard). The plain transition table still says `expired` is terminal; no other code path can revive an expired booking.
- Re-validation uses the same rules as a hold: court `active` and venue `published`, operating hours, no overlapping occupancy (including blackouts and the turnover buffer).
- Fix the lock-order hazard between the sweeper and a verification (below), so the common race does not end in a deadlock error.

## Non-goals
- Telling the customer (REQ-017), automatic refunds, a cut-off value per venue, a provider-webhook path (only the slip path exists), HTTP, re-pricing, quote expiry.
- Reworking the same hazard inside `booking.Create`'s own cleanup of expired holds (noted in the handoff).
- Changing the refund approval thresholds (DR-16).

## Anti-goals
- Any way to confirm a booking that was never paid, or to revive an `expired` booking outside this path, even by a bug in another module.
- Two confirmed bookings on one interval, or a receipt posted twice, under any race.
- Confirming a slot that a blackout, another booking or a closed court should refuse.

## Facts found in the code
- `VerifySlip` locks booking then payment, posts the receipt (same ledger lines as a normal confirm), then if the booking is not `awaiting_payment` or its hold expired: moves an `awaiting_payment` booking to `expired`, opens `late_payment`, returns `late_receipt`.
- A booking still `awaiting_payment` whose occupancy row still exists has not lost its slot (another booking can take it only by deleting the expired row, which marks this booking expired in the same transaction). That case needs no new transition: clear `hold_expires_at` and confirm normally, if the start is in the future.
- `bookings_guard` (migration 0009) enforces `booking_transition_allowed`; a test keeps that function equal to the Go table, so the new rule goes into the trigger body, not the function.
- The runtime role may already insert `court_occupancy`, clear `hold_expires_at`, and resolve an open `payment_exceptions` row (slice 3). No new privilege is needed.
- **Lock-order hazard:** `booking.ExpireDue` (the sweeper, slice 9) deletes occupancy rows first and then locks the bookings; `VerifySlip` locks the booking first and then touches the occupancy row. Run together they can deadlock; PostgreSQL aborts one side (no corruption, but staff would see an error). `booking.Create`'s inline cleanup has the same order (since slice 2).
- An exclusion violation aborts the surrounding transaction in PostgreSQL, so the re-claim insert must run under a savepoint.

## Approaches
A. **Guarded transition with a trigger condition plus Go functions (chosen).** Data-based guard in `bookings_guard`; `booking.Reclaim` and `occupancy.Reclaim` in Go.
B. Add `expired → confirmed` to the transition table. Simplest, but any code could revive an expired booking. Not chosen.
C. A `SECURITY DEFINER` SQL function doing the whole re-claim. One place for the rule but a new pattern for ADR-013 and the hours/blackout rules would be written again in SQL. Not chosen.

## Design (as proposed)

**Migration `0017_reclaim_guard`**: `CREATE OR REPLACE FUNCTION bookings_guard()` adds one branch: if `OLD.status = 'expired' AND NEW.status = 'confirmed'` it is allowed only when an `payment_intents` row of this booking has `status = 'succeeded'` **and** a `payment_exceptions` row of kind `late_payment` and status `open` references such an intent; otherwise the existing "transition not allowed" error. Everything else in the guard is unchanged (version bump, interval immutability). `booking_transition_allowed` is not touched.

**`occupancy.Reclaim(ctx, tx, in ReclaimInput) error`** (`ReclaimInput{CourtID, SourceID string; Start, End, Now time.Time}`): lock the court row `FOR SHARE`; `ErrCourtNotBookable` unless court `active` and venue `published`; `withinOperatingHours` (`PolicyError` `outside_hours`); insert a `court_occupancy` row for `[start, end + buffer)` with `hold_expires_at` NULL; exclusion violation → `ErrSlotUnavailable`; unique violation → `ErrSourceConflict`. No `ValidateRequest` (alignment is unchanged and the past check is the caller's start-in-the-future rule).

**`booking.Reclaim(ctx, tx, bookingID string, verifier *string, now time.Time) error`** (the caller already holds the booking lock): requires `now` before the booking's start (`ErrReclaimTooLate`) and a status of `awaiting_payment` (hold expired) or `expired` (`ErrReclaimNotAllowed` otherwise).
- `awaiting_payment` with the occupancy row present: clear `hold_expires_at`, then `ConfirmPaid`.
- `expired` (or `awaiting_payment` with the row gone): `occupancy.Reclaim` under a savepoint, then the guarded update to `confirmed` with a `booking_events` row, reason "slip payment verified after the hold expired", actor the verifier.
- On any failure the savepoint is rolled back and the error returned; the caller treats `ErrSlotUnavailable`, `ErrCourtNotBookable`, `ErrReclaimTooLate`, `ErrReclaimNotAllowed` and `PolicyError` as "not re-claimable" and falls back; other errors abort the verification.

**`payment.VerifySlip` late branch**: after posting the receipt and marking the intent `succeeded`: open the `late_payment` exception (needed by the guard for an `expired` booking); call `booking.Reclaim` under a savepoint; on success resolve the exception (`resolution = 'reclaimed'`), enqueue `booking.confirmed` (payload as today plus `late: true`), audit the verification with outcome `confirmed_late`, return `Result{Outcome: "confirmed_late", BookingStatus: confirmed}`. On a "not re-claimable" error keep today's behaviour (booking `expired`, exception open, outcome `late_receipt`). A booking still `awaiting_payment` with its row present is confirmed without opening an exception. Idempotency is unchanged: a repeated verification returns `already_verified`.

**Sweeper order fix (`booking.ExpireDue`)**: select the source IDs of expired booking holds without locking; lock those bookings `ORDER BY id FOR UPDATE SKIP LOCKED`; delete the occupancy rows of the locked bookings (re-checking the expiry); mark them expired. A booking that a verification holds is skipped and retried at the next interval. `occupancy.ExpireDue` and its tests stay for other callers.

**Contract and docs**: add `confirmed_late` to the `VerifyResult` outcome enum; change record for the REQ-005 transition table (guarded exception) and BR-004 wording; note in ADR-014 item 5 and DR-55 part B (option 1 implemented for the slip path); TJ-AC-3 status.

## Tests (written first; each new check gets a named negative control)
- SQL: the guard accepts `expired → confirmed` with a succeeded intent and an open `late_payment` exception; refuses it with no intent, with a pending intent, with no exception, with a resolved exception, with an intent of another booking; refuses every other transition out of `expired`; `booking_transition_allowed('expired','confirmed')` is still false.
- Go, service level: late slip with the slot free and booking already `expired` → `confirmed_late`, status `confirmed`, one permanent occupancy row, receipt ledgered once and balanced, exception resolved, exactly one `booking.confirmed` event, one audit event with outcome `confirmed_late`; late slip with the booking still `awaiting_payment` and its row present → `confirmed_late`, no exception; slot taken by another booking, covered by a blackout, court suspended, hours no longer covering the slot, start already passed, booking `cancelled` → `late_receipt` as before (exception open, booking `expired` or unchanged as today); a repeated verification → `already_verified`; wrong amount → `amount_mismatch` as before.
- Races: verification against the sweeper (repeat rounds): no deadlock error, ledger and booking consistent whichever wins; verification against a `booking.Create` for the same slot: exactly one wins, never two occupancy rows; the sweeper skips a booking whose lock is held.
- Contract: `VerifyResult` lists `confirmed_late`; the existing contract tests stay green.
- Negative controls: drop the guard's exception condition; skip the start-in-the-future check; skip the occupancy insert; leave the exception open after a re-claim; remove `SKIP LOCKED` or lock-first in the sweeper; ignore the savepoint (conflict aborts the verification). Each must fail a named test, then be restored.

## Left to the builder (my calls, changeable)
Names of the new errors and files; the audit field names; `resolution` text; whether `late: true` is in the event payload or a separate event name (proposed: payload field, same event name, so consumers see one catalogue entry).

## Open points to record in the handoff
The same lock-order hazard in `booking.Create`; no customer notification; no maximum lateness (owner's rule); a different provider path will need its own re-claim trigger; REQ-005 and BR-004 are unapproved so the change record is a proposal; DR-16 (refund thresholds) untouched.
