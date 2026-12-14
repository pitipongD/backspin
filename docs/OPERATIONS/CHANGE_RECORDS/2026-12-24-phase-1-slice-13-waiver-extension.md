# Change record: Extend the Phase 1 entry-gate waiver to slice 13 (one lock order for clearing expired holds)

- **Date:** 2026-12-24
- **Decision or change ID:** ADR-014 item 8 (expiry), T1-AC-016; follows the deadlock found in slice 11 between the sweeper and a slip verification; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 12 extension records; design `docs/superpowers/specs/2026-12-24-phase1-slice13-hold-lock-order-design.md`; plan `docs/superpowers/plans/2026-12-24-phase1-slice13-hold-lock-order.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-24: asked for the next slice, chose to close the lock-order gap in `booking.Create`, approved the written design and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
`occupancy.CreateHold` (used by `booking.Create` and `booking.Reschedule`) and `occupancy.ApplyBlackout` now clear expired holds through one helper, `clearExpiredHolds`, that locks the owning bookings first (id order, `SKIP LOCKED`) and only then deletes their occupancy rows. A booking that another transaction holds, for example a slip verification in progress, is skipped: its row stays and the new hold is refused with `ErrSlotUnavailable` (a blackout reports it as a conflict) instead of waiting or deadlocking. Orphan rows with no booking and rows of other source types are cleared as before.

Waives the unmet entry gates only for this scope. Not changed: `occupancy.ExpireDue`, the transition table, hold TTL, the late-slip re-claim rules, any API.

## Why
Slice 11 reproduced a deadlock between the sweeper and a slip verification and fixed the sweeper. The same order (delete the row, then lock the booking) remained in `CreateHold` and `ApplyBlackout`; a test reproduced the deadlock between `booking.Create` and `VerifySlip` in the first three runs before this change.

## Impact
Behaviour change a reviewer should know: a customer booking a slot whose old hold lapsed while staff are verifying that hold's slip now gets "slot unavailable" at once, and a retry succeeds if the slot is really free. No migration, no new dependency, no new privilege, no API change.

## Risks and rollback
`occupancy` now reads the `bookings` table by name in one SQL statement (a layering shortcut; occupancy rows already carry `source_type = 'booking'`). Rollback: revert the slice branch.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Any future code that clears expired holds must use the same helper.
- Multi-process behaviour is tested only with goroutines.
- **Extension 14 (2026-12-24):** this record.
