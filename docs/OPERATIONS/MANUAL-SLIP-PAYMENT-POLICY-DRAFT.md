# Manual bank-transfer slip payment: interim policy draft (DR-10 / REQ-005 OD-8, slip case only)

**Status:** Draft written 2026-12-14. Decides nothing. It is the policy text that slice 2 implements (TJ-R1 in `TROOPS-JOURNEY-ADAPTATION.md`). Every value is **[CONFIRM WITH VENUE]**. Cash, pay-later and comped bookings are **not** covered and stay blocked from confirming (BR-004).

## Flow
1. A customer holds a slot (`held`), then asks to pay: the system creates one payment intent for the booking's server-calculated total and moves the booking to `awaiting_payment`. The hold is not extended.
2. The customer transfers money outside the platform and submits a slip reference and its SHA-256. The intent becomes `pending`. Submitting a slip is not payment.
3. Authorised venue staff verify the slip: the received amount must equal the intent amount exactly. Staff may verify or reject with a reason.
4. Verification posts one balanced ledger transaction and, in the same database transaction, confirms the booking and queues a `booking.confirmed` event. Repeating the verification changes nothing.

## Rules
| Rule | Value or behaviour |
|---|---|
| Who may verify | A venue function (name set with the authorization matrix); enforced only when identity exists (DR-04). Until then the verifier ID is recorded, not checked |
| Amount | Must equal the quote total exactly; any difference is refused and opens an `amount_mismatch` exception |
| Duplicate slip | The same SHA-256 cannot be used for two payments in one organization unless the first was rejected |
| One active intent | A booking has at most one intent in `created` or `pending` |
| Hold length | The venue's hold duration must exceed the staff review window. The seed value (900 s) is a placeholder and is too short for manual review **[CONFIRM WITH VENUE]** |
| Verification after expiry or after the slot was taken | The receipt is ledgered once, the booking stays `expired`, an open `late_payment` exception is created for the approved refund path. It never confirms (REQ-005 T1-AC-092, REQ-007 T1-AC-137); the DR-55 part B re-claim is not implemented |
| Rejection | Staff give a reason; the intent becomes `failed` and a new slip may be submitted while the hold lives |

## Not yet written
Who may enter or comp bookings, cash and pay-later handling, the refund path and its approval thresholds (DR-16), the ledger account structure (DR-13/14), audit events (DR-24), slip file storage and retention (DR-21).
