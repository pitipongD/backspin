# Phase 1 slice 5 (Troops): handoff note for review

**Status:** Draft, written 2026-12-17 on branch `phase1-slice5-checkin-noshow`. Built under `CHANGE_RECORDS/2026-12-17-phase-1-slice-5-waiver-extension.md`; no requirement is approved and nothing here is a decision. Plan: `docs/superpowers/plans/2026-12-17-phase1-slice5-checkin-noshow.md`. Nothing is committed yet.

**"Authorized actor" is NOT satisfied.** T1-AC-096 rejects check-in or no-show "by an unauthorized actor"; identity and permissions (DR-04) are not built, so the actor is an unchecked identifier recorded in the event log. Only the window part of T1-AC-096 is implemented and tested.

## What was built
| Area | Files | Covers |
|---|---|---|
| Check-in window (minutes before the start it opens, minutes after the start it closes) as venue data in the versioned cancellation policy; copied into the booking's policy snapshot; both set or both null; snapshots without it mean "not configured" | `backend/migrations/0014_checkin_window.sql`, `backend/internal/cancellation` | BR-007, OD-3 (no value set), T1-AC-100 |
| `booking.CheckIn`, `booking.Complete`, `booking.MarkNoShow`: lock the booking, read the window from its own snapshot, check the time, use the existing transition table, queue `booking.checked_in`, `booking.completed`, `booking.no_show`; repeat is a no-op | `backend/internal/booking/lifecycle.go` | T1-AC-096 (window part), BR-004 |
| Dev seed: the placeholder policy row gets a window (30 min before, 15 min after) | `backend/seeds/troops_sukumwit_dev.sql` | dev only |
| SQL test | `rls_cancellation_policies_test.sql` extended | |
| Documents | `CHECKIN-NOSHOW-POLICY-DRAFT.md`, the slice 5 change record | |

## Verified by actual runs (2026-12-17)
- `bash scripts/check.sh` exit 0 (see the final run recorded below), migrations 0001 to 0014, 11 SQL test files.
- `go test -race -p 1 -v ./...` with the same environment as `check.sh`: 187 top-level tests passed, 0 failed, 0 skipped. New in this slice: 19 (cancellation 3, payment 16: 14 lifecycle tests, two of them with sub-cases, and 2 end-to-end tests).
- Negative control: with the row lock removed from `booking.LockForUpdate`, `TestCheckIn_RacingCancelOneWins` failed (24 failed runs out of 25; both transitions raced and one hit the database guard instead of the service check); with the lock restored all 25 runs passed. `TestCheckIn_ParallelOneTransition` did **not** fail without the lock in 25 runs, so it does not by itself prove the lock; the database's transition guard serialises that case.
- Window edges: check-in exactly at open and at close allowed, one second outside refused; no-show exactly at close refused, one second after allowed; completion one second before the end refused.
- A no-show creates no refund and no ledger entry; the funds stay in `booking_funds_held`.

## Not built, not verified
- *Update 2026-12-18: audit events for the actions of this slice were added in slice 6 (`PHASE_1_SLICE_6_HANDOFF.md`); the audit-related items below are therefore no longer entirely open, but the actor is still unchecked (DR-04).*
- No HTTP, identity, authorization, audit events, notifications, OpenAPI. No worker: nothing marks no-show or completes a booking by itself.
- Not built: money rule for a no-show (forfeit, partial refund, settlement), staff override of the window, QR check-in, coach package session deduction (TJ-R8), disputes, cancelling a checked-in booking (the transition table forbids it).
- Not run: load tests, vulnerability scan beyond `npm audit`, SAST, frontend lint. No fresh-context code review has been done on this slice.
- The window values are placeholders (OD-3 has none).

## Rulings made while building (proposals for the reviewer)
1. The window lives in the versioned cancellation policy and the booking's snapshot, like the reschedule values. A booking made before this slice, or under a policy without a window, can be neither checked in nor marked no-show by the system (`ErrCheckInNotConfigured`). A later policy never changes an existing booking.
2. Check-in is allowed from `start - opens` to `start + closes`, both ends included. No-show needs `now` strictly after `start + closes`. Completion needs `now >= end`.
3. Completion needs a `checked_in` booking (the transition table has no `confirmed -> completed`) and no window configuration.
4. A repeat of an action whose target state is already reached is a no-op and is decided before the time rule, so a retry after the window has passed still succeeds quietly and writes nothing.
5. The reason text in the event log is fixed for check-in ("checked in") and completion ("completed"); only no-show takes the caller's reason, and it is required.
6. A no-show does nothing to the money. This is a placeholder for an undecided rule, not a decision that no-shows forfeit or keep the funds.
7. Cancelling a `checked_in` booking is refused by the existing transition table (`ErrInvalidTransition`, no refund); check-in racing a cancellation ends in exactly one outcome.
8. Event payloads carry the booking, court, interval and new status; dedupe key `<event type>:<booking id>`.
9. Tests for this slice live in the `payment` package because its confirmed-booking helpers are there.
10. Migration 0014 was applied once and not edited afterwards. A local database that already has the placeholder policy row keeps the old row (published policies are immutable and the seed uses `ON CONFLICT DO NOTHING`).

## Decisions that can force rework
OD-3 (window values and whether they are per venue), DR-04 (who may check in, complete or mark no-show), "approved automation" for no-show (BR-007), the money rule for a no-show (DR-17, DR-25), DR-24 (audit events), DR-53 (disputed exits), TJ-R8 (check-in as the trigger for session deduction).
