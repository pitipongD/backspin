# Reschedule: interim policy draft (BR-007, TJ-R3, REQ-005 OD-6)

**Status:** Draft written 2026-12-16. Decides nothing. REQ-005 OD-6 deferred reschedule to a later release; this draft is what the Troops-only slice 4 implements. Every value is **[CONFIRM WITH VENUE]**; the Journey PDF's figures (once per booking, 24 hours' notice) are used only as test values.

## Policy values (part of the versioned cancellation policy)
| Item | Meaning |
|---|---|
| Reschedule limit | How many times one booking may be moved. 0 or not set: reschedule is not available |
| Minimum notice | Whole hours between the request and the booking's current start. Exactly the notice is allowed |

A booking uses the values stored in its own snapshot; bookings made before the values existed cannot be rescheduled.

## Rules
1. Only a `confirmed` booking can move. Before payment the customer cancels and rebooks.
2. The new slot must be free and valid like a new hold (horizon, slot alignment, opening hours, buffer). It may be on another court of the same venue.
3. The price must stay the same: the new interval priced by the venue's current rules must equal the booking's stored total. A different price is refused; no money moves.
4. The old slot is released only if the new slot is secured, in one transaction. If the new slot is taken, nothing changes.
5. Payment, ledger and booking identity stay unchanged. The old and new time, court, reason and actor are recorded, and a `booking.rescheduled` event is queued.
6. Repeating the same request changes nothing.

## Not yet written
Staff override of limit or notice (needs permission, reason and audit), extra charge or refund for a different price, reschedule of unpaid, coach, package and tournament bookings, the per-customer cancellation count, notifying affected participants.
