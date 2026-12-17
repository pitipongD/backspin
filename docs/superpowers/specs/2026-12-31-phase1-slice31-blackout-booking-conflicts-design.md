# Phase 1 slice 31: bookings inside a court closure are cancelled with a full refund, on request (design)

Status: awaiting approval, 2026-12-31. The owner chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 31"). **No migration planned**; if one turns out to be needed I stop and ask. No new role, dependency, toolchain change or external service.

## Intent and why
Slice 29 lets staff close a court. If a booking already sits inside the closure, the court is not really closed for that player: the service only lists the booking ids and leaves it (T1-AC-010, "DR-17 is open"). Staff must then cancel each booking by hand (slice 23). There is a second, quieter hole: a blackout writes its blocking rows only for the free parts of the interval, so when a conflicting booking is cancelled afterwards its slot becomes free **inside the closure** and a player can hold it again.

DR-17 is a product and legal decision. Its recorded default is "venue-initiated cancellations default to full refund with player notice; exact notice and compensation to be set by product". This slice implements that default only. It does not close DR-17.

## What I found
- `payment.CancelBooking` with initiator `venue` already cancels a held, awaiting-payment or confirmed booking. For a confirmed one it requests a refund by the policy snapshot; a venue-initiated cancel is a full refund (slice 23 tests). The refund is only `requested`: a second person must approve it (requester cannot decide their own request).
- `occupancy.ApplyBlackout` (slice 29: also takes the acting user and audits) locks the court row, reports conflicting booking ids, and writes blackout occupancy only over the free sub-ranges.
- A booking that has started is not cancellable (`booking.CancellableAt`).
- There is no notification sender. Players will not be told by the system.
- Slice 29 is open in pull request 34, not merged.

## Goals
1. `POST /api/v1/courts/{id}/blackouts` accepts an optional `cancel_conflicting_bookings` (boolean, default false). False keeps today's behaviour exactly.
2. When true, in the same transaction as the blackout: each conflicting booking that has not started is cancelled as the venue (`payment.CancelBooking`, initiator `venue`, reason `court closed: <blackout reason>`), then the freed time is covered by blackout occupancy rows, so the whole interval is blocked when the call returns.
3. Bookings that have already started are not touched and are reported.
4. All or nothing: if any cancellation fails, nothing is written (no blackout, no cancel, no refund).
5. The 201 body adds `cancelled_bookings` (booking id, refund id or empty, refund amount) and `skipped_bookings` (booking id, reason `started`); `conflicts` keeps listing every conflicting booking id.
6. Audit: the existing events (`court.blackout`, each booking cancel, each refund request) are written in the same transaction; the blackout event records that cancellation was requested and how many bookings it cancelled.
7. Contract, error table and tests as in earlier slices; tests first and seen red; negative controls; `scripts/check.sh` exit 0.

## Non-goals
Notifying players (needs a channel; its own slice); compensation or fees beyond the full refund; approving the refunds (venue staff do that by the existing routes, with a second person); cancelling bookings of a blackout that already exists (lift and create again, or cancel one by one); moving bookings to another court (reschedule is slice 23); tournament blocks; a DR-17 threshold on amount (DR-16).

## Anti-goals
A blackout that cancels bookings unless staff asked for it; a cancelled booking whose slot can be held again during the closure; a booking cancelled without a refund request when one is owed; a half-done closure; cancelling another venue's or organization's bookings; a refund approved by the person who closed the court.

## Approaches
**B1 (chosen): an opt-in flag on blackout creation, one transaction.** One action for staff, atomic, and the closure covers the freed time because the blackout and the cancels are one unit. Default false changes nothing for existing callers.
**B2: a second endpoint on an existing blackout that cancels what is still inside.** Lets staff decide after seeing the list, but two calls leave a window where a booking was listed and then changed, and the freed-time hole needs its own repair step. More surface.
**B3: always cancel.** Simplest, but a mistyped interval would cancel real bookings; rejected on the "no cancel unless asked" anti-goal.

## Decisions I made (you can change any)
1. **Reason on the bookings** is `court closed: ` plus the blackout reason (blackout reason is already 1 to 200 characters; the booking reason cap is checked against it, and an over-long combination is cut by the route, not refused).
2. **Order of locks:** court row first (as `ApplyBlackout` does), then each booking in id order. A player cancelling the same booking at the same time must end with one cancel and one refund; a parallel test pins that and I will report if the lock order needs a different design.
3. **Held bookings** (not yet paid) are released with no refund, as `CancelBooking` does today.
4. **Limit:** at most 50 conflicting bookings per call; more than 50 answers 422 `TOO_MANY_CONFLICTS` and nothing is written (a closure that large should be split into days).
5. **Who may ask:** the same function as the blackout, `blackouts.manage`, plus `bookings.manage` for the cancel flag, because it cancels bookings. A holder of only `blackouts.manage` who sets the flag gets 403.
6. **The freed-time cover** reuses the blackout's id as source, so lifting the blackout (slice 29) frees all of it, including the cancelled bookings' time. A lift does not restore the bookings.

## Questions for you
1. **Base:** this slice edits the blackout create code that is only in slice 29 (pull request 34, not merged). Stack slice 31 on the slice 29 branch and open its pull request against that branch, or wait until 34 is merged? I propose stacking now and rebasing after merge.
2. **Rule:** is "opt-in flag, full refund, refund still needs a second person's approval, player not notified by the system" the rule you want as the interim DR-17 behaviour? In particular a venue with one manager cannot approve the refunds of a closure they made.
3. **Started bookings:** skip them and report (my proposal, the closure still goes through), or refuse the whole closure when any booking has already started?
