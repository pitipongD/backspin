# Cancellation and manual refund: interim policy draft (BR-007, T1-REQ-006, TJ-R3, slip method)

**Status:** Draft written 2026-12-15. Decides nothing. It is the policy text that slice 3 implements. Every value is **[CONFIRM WITH VENUE]**; no Troops value is stated because the venue has not given any.

## Policy shape (one versioned policy per venue)
| Item | Meaning |
|---|---|
| Customer tiers | A list of `(minimum whole hours before start, refund percent)`, highest hours first. The first tier whose hours are at most the hours remaining applies. If none applies the refund is 0 |
| Venue cancellation | One refund percent applied when the venue cancels (BR-007 keeps this path separate) |
| Versions | A published version is never edited; a change is a new version. A booking keeps the version published when it was created |
| No policy | A booking made while the venue had no published policy stores `not_defined`; cancelling it after payment is refused until a person decides the refund outside the system |

## Flow
1. Cancel before payment (`held`, `awaiting_payment`): the slot is released, any open payment intent is cancelled, no refund.
2. Cancel after payment (`confirmed`): the slot is released and a refund is requested for `paid x percent` (half up, DR-07 provisional) with the tier and hours remaining written down.
3. A person other than the requester approves or rejects it. Every refund needs this until DR-16 sets a threshold.
4. Staff transfer the money back and record the transfer reference; only then the ledger gets a compensating posting and the refund is completed.
5. A receipt parked as `late_payment` is refunded in full through the same steps (DR-09 background); completing the refund resolves the exception.

## Not yet written
Reschedule rules and the cancellation count limit (TJ-R3), who may request and approve (DR-04), approval thresholds (DR-16), partial refunds outside tiers, fees withheld, rain and coach cancellations, notifications, audit events (DR-24), provider refunds.
