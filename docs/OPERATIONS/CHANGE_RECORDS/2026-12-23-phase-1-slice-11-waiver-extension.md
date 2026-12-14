# Change record: Extend the Phase 1 entry-gate waiver to slice 11 (late-slip re-claim) and propose a guarded `expired -> confirmed`

- **Date:** 2026-12-23
- **Decision or change ID:** DR-09 (decided 2026-11-30), DR-55 part B option 1 (draft proposal), T1-AC-092, T1-AC-137, TJ-AC-3; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 10 extension records; design `docs/superpowers/specs/2026-12-23-phase1-slice11-late-payment-reclaim-design.md`; plan `docs/superpowers/plans/2026-12-23-phase1-slice11-late-payment-reclaim.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-23: asked for the next slice, chose the late-payment re-claim, set the cut-off (a late slip may confirm until the booking starts, if the slot is still free, with no maximum lateness), chose the trigger-guard approach (A), approved the written design and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
1. `payment.VerifySlip`: a slip verified after the hold ran out is re-validated. If the booking has not started and its slot is still free (court active, venue published, operating hours, no overlapping hold, booking or blackout, turnover buffer included) the booking is confirmed at the price already paid and the outcome is `confirmed_late`; the `late_payment` exception, if one was opened, is resolved as `reclaimed`; one `booking.confirmed` event with `late: true` is queued. Otherwise nothing changes: the receipt is ledgered once and the exception stays open for the refund path (`late_receipt`).
2. Migration `0017_reclaim_guard`: the `bookings_guard` trigger allows `expired -> confirmed` only when the booking has a succeeded payment and an open `late_payment` exception. `booking_transition_allowed` and the Go transition table are unchanged, so `expired` is still terminal everywhere else.
3. New functions `occupancy.Reclaim` and `booking.Reclaim` (savepoint, re-validation).
4. `booking.ExpireDue` (the sweeper) now locks the bookings first, in id order, with `SKIP LOCKED`, then removes their occupancy rows. The old order deadlocked with a slip verification (reproduced by a test before the fix).

## Proposal that needs approval (not approved here)
- **T1-REQ-005 section 5 (transition table) and BR-004 wording:** `expired` is terminal except for the guarded re-claim above. Until approved this is an implementation proposal; it implements DR-55 part B option 1 for the manual slip path only. If the owner rejects a non-terminal `expired`, option 2 (a new booking for the paid intent) is the fallback and this slice is reverted.

Waives the unmet entry gates (approved requirements, DR-04) **only** for this scope. Not waived and not started: customer notification (T1-REQ-017), automatic refunds, a per-venue cut-off, a provider-webhook path, HTTP, re-pricing, the same lock-order change inside `booking.Create`.

## Why
Troops verifies slips by hand, which easily takes longer than the hold. After slice 9 the slot is freed on time, so a customer who paid correctly was refunded although the court was still free, contradicting DR-09.

## Impact
One migration (replaces one trigger function; same body as 0013 plus one condition), changes in four Go packages, one new outcome in the draft contract, documentation. No new dependency, no new privilege, no change to roles.

## Risks and rollback
A refund cannot start before the re-claim: the `late_payment` exception is created in the same transaction as the verification, and a refund needs an open exception (`RefundForException`). A reclaimed booking resolves its exception, so it can no longer be refunded through that path. Rollback: revert the slice branch and replace the trigger function with the 0013 definition.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Approve or reject the REQ-005 / BR-004 change; confirm the cut-off and the paid-price rule with Finance (DR-16 untouched).
- Apply the lock-order change to `booking.Create`'s own cleanup.
- Customer notice of the outcome (REQ-017, OD-1).
