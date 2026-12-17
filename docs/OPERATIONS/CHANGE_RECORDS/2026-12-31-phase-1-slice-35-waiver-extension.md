# Change record: Extend the Phase 1 entry-gate waiver to slice 35 (slip-rejected notice)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirements T1-REQ-007 (manual slip verification) and T1-REQ-017 (notifications); design `docs/superpowers/specs/2026-12-31-phase1-slice35-slip-rejected-notice-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice35-slip-rejected-notice.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_35_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 35"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": stacked on the slice 34 branch with one migration (0026) that only widens the notification kind check; the notification carries identifiers, amount and hold deadline but not the staff's reason; the player read route as specified) and told me to execute the plan ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `payment.RejectSlip` writes an outbox event `payment.rejected` in the deciding transaction (dedupe key per payment).
- **Migration 0026** widens the `notifications.kind` check with `payment_slip_rejected`. No new table, role or grant.
- A notification consumer writes that kind from an allow-list (`booking_id, payment_id, amount_minor, currency, hold_expires_at`); the staff's free-text reason is never stored there.
- `GET /api/v1/bookings/{id}/payments`: the booking's own player reads their payment intents, newest first, at most 50, `rejection_reason` on failed ones only, no slip reference or hash. Any other caller gets the same plain 404. Uses the customer role's existing column grants. Contract updated.

## Why
A rejected slip left the player waiting until the hold ran out; they could not learn that a slip was rejected, or why.

## Impact and risk
The reason (free text) is readable by the booking's player on request, not copied into the immutable notification table. A notification can reach a player after the hold has already lapsed (the deadline is in the payload).

## Follow-up
Enter approver name and end date; email, LINE or push delivery; whether the player should see the reason at all if staff may type personal data; the pull request is stacked on slice 34 (pull request 39, on 38, 37, 36, 34).
