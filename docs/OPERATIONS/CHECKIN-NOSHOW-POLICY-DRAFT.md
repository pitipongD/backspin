# Check-in, completion and no-show: interim policy draft (BR-004, BR-007, REQ-005 OD-3)

**Status:** Draft written 2026-12-17. Decides nothing. Every value is **[CONFIRM WITH VENUE]**; the figures in tests and the dev seed are placeholders.

## Policy values (part of the versioned cancellation policy, copied into the booking's snapshot)
| Item | Meaning |
|---|---|
| Check-in opens | Minutes before the booked start when check-in becomes possible |
| Check-in closes | Minutes after the booked start when check-in stops being possible |

Both set or both empty. A booking whose snapshot has no window cannot be checked in or marked no-show by the system.

## Rules
1. **Check-in:** only a `confirmed` booking, from `start - opens` to `start + closes`, both ends included. The court stays held.
2. **Completion:** only a `checked_in` booking, at or after the booked end. The court is released.
3. **No-show:** only a `confirmed` booking, strictly after `start + closes`, with a reason. The court is released. A checked-in booking cannot become a no-show.
4. Repeating an action that already happened changes nothing and queues no second event.
5. A checked-in booking cannot be cancelled; a no-show or completed booking cannot be checked in.
6. Each action records the actor and time in the booking's event log and queues `booking.checked_in`, `booking.completed` or `booking.no_show`.

## Not yet written
Who may act (identity and permissions, DR-04), automatic no-show or completion, what a no-show does to the money (forfeit, partial refund, settlement; the funds stay in the held account), staff override of the window, QR check-in, session deduction for coach packages, disputes.
