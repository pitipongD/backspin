# Review of T1-REQ-007 Payments & Ledger (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner and Finance approve it and the names are recorded. No requirement text was changed in this review. This document does not give legal or accounting advice; merchant model, funds handling and tax are for qualified Thai legal and finance review (DR-13, DR-14).
**Reviewed against:** `T1-REQ-007-PAYMENTS-LEDGER.md`, BR-004, BR-006, BR-007, BR-016, BR-017, BR-018, `AUTHORIZATION_MATRIX.md` §8, `TRACEABILITY_MATRIX.md` (§2, §3, §4), `DECISION_REGISTER.md` (DR-07, 09, 13, 14, 16, 21, 30), `ADR-0002-OPEN-DECISIONS.md`, and the REQ-005 and REQ-006 reviews.
**Method:** read every section and AC and compared them with the cited rules and decisions. I did not read `DATABASE_DESIGN.md`, REQ-021, REQ-022 or REQ-024, so audit coverage and fee configuration are only cross-referenced.

## 1. Mapping check
All of ACs 023–026 and 129–137 map to BR-006. Proposed link additions: AC-137 also to BR-004 (a payment for a booking that cannot confirm), AC-136 to BR-018 (already there), AC-134 to BR-016 (AI cannot approve). The header lists BR-005 and BR-007 but no REQ-007 AC tests either: price comes from the accepted quote (BR-005) and the refund amount comes from the policy snapshot (BR-007). Gaps 2 and 3 below would close that.
The header correctly says ADR-002 and ADR-010 are open and that development uses a mock adapter only.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Late-payment refund versus approval threshold.** DR-09 says the refund after a late payment is "pre-approved by policy". AC-134 says a refund above the threshold stays pending until another authorized person approves. A late-payment refund above the threshold fits both rules. DR-09 itself says the pre-approval is "to be confirmed against DR-16". The matrix also notes that who executes a refund at or below the threshold is undefined. | AC-134, AC-137, DR-09, AUTHORIZATION_MATRIX §8 | Finance + Product (DR-16) |
| C2 | **Payment state list mixes payment and refund states.** `succeeded` is followed by `refund_pending`, `refunded`, `refund_failed`, `partially_refunded` and `disputed`. It is not clear how one payment with two partial refunds, or a refund in flight on a disputed payment, is represented. `disputed` also exists as a booking state (BR-004). | §5 states, OD-1, DR-30 | Architecture + Finance (DR-30) |
| C3 | **`orders` versus bookings.** §7 proposes `orders` so tournament entries, memberships and lessons share one checkout. §4 and REQ-005 §5 create the payment intent directly for a booking hold. It is not said whether a booking has an order, or whether `payment_intents` refer to a booking or an order. | §4, §7 vs REQ-005 §5 | Architecture |
| C4 | **Payout and chargeback in scope but undecided.** §3 puts chargeback recording in scope and payout execution out. §5 settlement ends with "payout record created", and the matrix gives payout approval to dual control. Chargeback freeze (§6) has no owner (OD-5). | §3, §5, §6, OD-3, OD-5 | Finance + Legal (DR-13, DR-16) |
| C5 | **Ledger accounts not defined.** AC-136 requires the statement's net to equal "the corresponding ledger balances". No chart of accounts is given (player funds, venue payable, platform fee, provider fee, refunds, chargebacks, rounding). Without it AC-136 and AC-131 cannot be tested beyond balance. | AC-131, AC-136, §7 | Finance (with DR-07, DR-13, DR-14) |
| C6 | **Rounding testability.** Fee rounding property tests are listed, but the mode and remainder owner are not decided (DR-07). | §12, OD-8 | Finance (DR-07) |

## 3. Gaps in acceptance criteria
1. **Payment state rules.** No AC says an invalid payment state transition is rejected, or that payment state is stored separately from booking state (BR-006, first bullet). AC-024 covers only the redirect.
2. **Server-side amount.** No AC says the intent amount equals the booking's accepted quote total, that a client cannot change amount or currency, and that only THB is accepted (multi-currency is out of scope).
3. **Refund amount and limit.** No AC says the refund amount is calculated from the policy snapshot (BR-007), or that cumulative refunds never exceed the captured amount. §6 says an ambiguous provider response triggers a provider query before a retry; AC-133 covers retry with the same key only.
4. **More than one intent per order.** A user can start two payment sessions for one order. Both may succeed, which is a double charge. AC-133 covers retries with the same key only. A rule is needed: at most one active intent per order, and a second successful payment is routed to refund.
5. **Intent expiry and hold.** BR-004 says the hold must outlive the provider payment window. No AC says an intent cannot expire after the hold or that a payment intent is rejected once the hold has expired (depends on the DR-25 values).
6. **Webhook inbox durability.** §12 says to acknowledge a webhook only after durable persistence and tests crash recovery. No AC. A concurrent identical delivery across workers is also listed in the tests but AC-023 says only "repeatedly".
7. **Webhook replay.** AGENTS.md requires callbacks to be replay-safe. AC-023 covers duplicates by event ID. Whether a very old validly signed event is accepted depends on the provider's timestamp scheme and is not stated.
8. **Provider outage.** §6 says the booking stays `awaiting_payment` until expiry with no phantom confirmation and no duplicate charge. No AC. This also closes gap 10 in the REQ-005 review (REQ-007 does not carry it).
9. **Reconciliation workflow.** AC-026 requires reporting. There is no AC that an exception is queued, owned, aged and resolved only by compensating entries.
10. **Audit.** Refund approval, payout approval, reconciliation resolution and ledger postings are privileged or financial actions (BR-017). AC-134 requires an approver but not that the approval, requester and reason are recorded.
11. **Ownership and tenancy.** §8 says players see only their own payments, venue finance staff see their own organization's settlements, and cross-tenant access is denied and audited. §12 tests cross-tenant settlement access, but no AC states it.
12. **Dual control for payouts.** The matrix requires two-person approval to approve or create a payout. No AC. Waits for DR-16.
13. **Chargeback.** Known gap G-05. No AC. Waits for DR-13 and DR-16.
14. **Provider fee on late-payment refund.** DR-09 says the platform bears the fee. No AC says how it is ledgered. Needs the chart of accounts (C5).

I did not write these ACs. Gaps 1, 2, 3, 4, 6, 8, 9, 10, 11 can be drafted now. Gap 5 needs DR-25 values, gap 7 needs the provider (ADR-002), gaps 12 to 14 need DR-13, DR-16 and Finance.

## 4. Smaller points
- **Card data.** Telemetry says "no card data", but nothing states that card data never reaches the platform (provider-hosted pages only). Whether this puts the platform in PCI DSS scope depends on the provider flow (ADR-002). Add an explicit statement once decided.
- **Raw webhook bodies (OD-7).** §7 proposes storing raw bodies, with a retention period still open (DR-21). Do not store bodies that failed signature verification in the same table as verified ones without deciding what is kept.
- **Mock adapter.** The preconditions say production use waits for ADR-002. Add a rule that the mock adapter cannot be enabled in production (a configuration check), so that item 9 of Phase 1 cannot be shipped by accident.
- **Phase 1 impact.** Phase 1 exit criterion "duplicate and replayed webhooks do not double-confirm or double-ledger" is covered by AC-023 and AC-135; gap 6 and gap 4 make the criterion stronger.

## 4a. Step 1 applied (2026-12-02)
- Wording: added the mock-adapter production guard to §4 as proposed. BR links: AC-092 added to the BR-006 row; AC-137 and AC-134 are already linked.
- Gaps 1, 2, 3, 4, 6, 8, 9, 10, 11: added proposed T1-AC-258 to 266 (payment state rules, amount and currency, refund limits, one active intent, webhook durability, provider outage, reconciliation workflow, audit, ownership).
- Not done: C1 to C6 (DR-16, DR-30, DR-13, DR-14, DR-07, Architecture), gaps 5, 7, 12, 13, 14 and OD-1 to OD-7.

## 5. Recommendation
Do not approve REQ-007 yet.
1. **Now (wording):** fix the BR links in §1 and add the mock-adapter production guard.
2. **Draft ACs now:** gaps 1, 2, 3, 4, 6, 8, 9, 10, 11.
3. **Decisions:** C1 (DR-16, DR-09), C2 (DR-30), C3 (Architecture), C5 and C6 (Finance, DR-07, DR-13, DR-14).
4. **After DR-13, DR-16, DR-25 and the provider is known:** gaps 5, 7, 12, 13, 14 and OD-2 to OD-7.
