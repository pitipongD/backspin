# Phase 1 slice 42: a blackout over time that is already closed (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice42-blackout-overlap`, stacked on `phase1-slice41-replay-expiry-money-routes` (pull request 46). Requirement: REQ-003 (court blackouts), ADR-014 item 6; T1-AC-087.

## Why
Slice 41 found that a repeat of a blackout create, after its stored answer expired, makes a second blackout. Reading `occupancy.ApplyBlackout` shows the cause is not the repeat: **nothing refuses a blackout whose span is already closed.** `court_blackouts` has no overlap rule, and `ApplyBlackout` writes occupancy only for the free parts of the span (`FreeRanges`), so a second blackout over the same span gets a row, an audit event, and **zero occupancy rows** (`InsertedRanges` 0). It is a ghost closure.

What a person gets today (my reading; slice 42 starts by proving it with a test, and drops the change if it is wrong):
- Close Court 1, 08:00 to 10:00, twice (any key). The list of closures shows two closures.
- Lift the first: its occupancy is deleted, so the court is **open**, while the second closure is still listed as active.
- Lift the second instead: nothing changes on the court (it owns no occupancy), and the first still blocks.
So the closure list and the court's real state can disagree, and a lift by staff can silently reopen a court the list says is closed.

## Goals
- A blackout request never creates a closure that blocks nothing new without saying so.
- The closure list stays true to what blocks the court.
- Same outcome for a repeat after replay expiry and for a new key with the same span.

## Non-goals / anti-goals
- No change to how bookings inside a closure are reported or cancelled (slices 29, 31).
- No change to the replay window or wrapper.
- Not an exclusion constraint on `during` if a service rule is enough: a migration needs approval (CLAUDE.md) and a constraint would also reject partial overlaps that are legitimate (a longer closure over a shorter one).
- Anti-goal: refusing a legitimate extension (close 08:00 to 10:00, then 08:00 to 12:00).

## Constraints
Go service rule under the court row lock `ApplyBlackout` already takes, so two requests cannot both pass. Contract, error table and `x-domain-errors` stay in step (T1-AC-066). A new refusal needs a domain code and a row in the error table. No password-like literals in tests; tests first and watched red.

## Approaches
- **A. Refuse a span that adds nothing (recommended).** Under the lock, compute the free ranges; when they are empty (every part of the span is already blocked **by blackouts**), refuse with 409 `BLACKOUT_ALREADY_CLOSED` and write nothing. Partial overlap, or a span partly covered by bookings, behaves as today. Cost: a new domain code; a refusal to a late retry (the slice 41 owner question about 409 for late retries applies, and this answer is at least a clear one).
- **B. Answer the existing blackout.** When an active blackout already covers exactly the same court and span, return it (201 or 200) instead of making a row. Idempotent for clients; but only for exact matches, and a covering-but-larger blackout still needs a rule, so it needs A anyway.
- **C. Database exclusion constraint** on `(court_id, during)` for active blackouts. Strongest guarantee, but needs migration 0028 (approval), rejects legitimate extensions, and interacts with lift columns.

I recommend **A**: smallest change, it removes the ghost closure in every path (repeat and new key), and it needs no migration.

## Design (A)
- `ApplyBlackout`: after the court lock and expired-hold clearing, if `FreeRanges` against **blackout** occupancy only is empty, return `ErrBlackoutNoNewTime`. The check counts only occupancy of `source_type = 'blackout'`; bookings inside the span never cause the refusal, because a closure over booked time is the existing conflict flow.
- Route: map `ErrBlackoutNoNewTime` to 409 `BLACKOUT_ALREADY_CLOSED` ("the court is already closed for all of this time"); the body names nothing else. Nothing is written: no row, no audit event, no occupancy.
- Wrapper: an error is not stored for replay (only first 2xx is), so a retry after the refusal behaves the same.
- Tests (database): a second identical blackout with a new key is refused and writes nothing; the same after expiry (replacing the finding test `…RepeatMakesASecondBlackout`, whose name and assertion flip on purpose); a larger span over a smaller one succeeds and owns only the extra time; a span over bookings (not blackouts) still succeeds as today; two concurrent identical requests: one 201 and one 409; lifting the first then asking again succeeds. Contract and error-table tests updated.
- Controls: remove the new check (the duplicate test fails); check bookings too (the booking-conflict test fails).

## Left to the builder
Wording of the error message, the contract example, the test names.

## Decisions for you
1. **Approach:** A (refuse, 409 `BLACKOUT_ALREADY_CLOSED`, no migration), instead of B (return the existing one) or C (constraint, needs migration 0028)?
2. **Scope of "already closed":** refuse only when the whole span is already blocked by other blackouts; partial overlap and spans over bookings stay allowed as today?
3. **Change type:** this changes behaviour of a shipped route and the contract, so a waiver extension (Extension 42) with a contract change, stacked on slice 41 and its pull request 46; no migration. Is that the right shape?
