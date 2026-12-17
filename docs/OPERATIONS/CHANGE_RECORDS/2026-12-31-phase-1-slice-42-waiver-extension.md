# Change record: Extend the Phase 1 entry-gate waiver to slice 42 (refuse a blackout that adds no closed time)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; REQ-003 and ADR-014 item 6 (court blackouts); T1-AC-066; design `docs/superpowers/specs/2026-12-31-phase1-slice42-blackout-overlap-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice42-blackout-overlap.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_42_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 42"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": refuse with 409 and no migration; refuse only when the whole span is already blocked by other blackouts; Extension 42 with a contract change, stacked on slice 41), and asked to proceed ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `occupancy.ApplyBlackout`: under the court row lock, if every part of the requested span is already blocked by occupancy of other blackouts, it returns the new `occupancy.ErrBlackoutNoNewTime` and writes nothing (no blackout row, no occupancy, no audit event).
- HTTP: `POST /courts/{id}/blackouts` answers 409 `BLACKOUT_ALREADY_CLOSED` in that case; error table, contract `x-domain-errors`, the route description and its documented 409 response agree.
- Unchanged: a longer span, an adjacent span, a span over bookings or holds only, a partial overlap, and the cancel-conflicting-bookings flow over booked time.
- **No migration, role, grant or dependency.**

## Why
Slice 41 found that a repeat of a blackout create after its stored answer expired made a second blackout. The cause was not the key: nothing refused a span that was already closed, so the second closure owned no occupancy. Lifting the first reopened the court while the list still showed a closure; lifting the second changed nothing.

## Impact and risk
A client that sends the same closure twice (including a late retry) now gets 409 instead of 201; the closure it wanted exists. A blackout over time held only by bookings is unaffected. Existing duplicate rows made before this change are not cleaned up.

## Follow-up
Enter approver name and end date. Not decided here: cleaning up existing ghost closures; the 24-hour replay window.
