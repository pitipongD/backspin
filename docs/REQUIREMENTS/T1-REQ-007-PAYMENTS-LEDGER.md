# T1-REQ-007-PAYMENTS-LEDGER

**Domain:** Payments & Ledger  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Real-provider integration is blocked until ADR-002 is accepted; development proceeds against a mock adapter only.  
**Business rules:** BR-004, BR-005, BR-006, BR-007, BR-018  
**Decisions:** ADR-002 (provider and merchant/settlement model), ADR-010 (tax/accounting), ADR-007 (queue/outbox)  
**Legal note:** the merchant model, handling of marketplace funds and any licensing implications require qualified Thai legal and finance review. This document does not decide them.

## 1. Purpose
Charge players correctly, confirm payment only from verified provider events, keep an immutable double-entry-style ledger, process approved refunds, reconcile against provider settlement, and prepare venue payouts, without duplicate charges or phantom confirmations.

## 2. Actors
Player (pays, receives refunds); venue owner (views settlements); finance approver and platform operations (REQ-022); system (webhook inbox, ledger, reconciliation workers); payment provider.

## 3. Scope
**In:** payment intents; provider adapter interface (mock first); webhook inbox, verification, deduplication; payment state machine; ledger postings; refunds (full/partial) with approval; reconciliation against provider settlement files/APIs; settlement statements and payout preparation; fee/commission postings; chargeback recording.  
**Out until decided:** payout execution method and beneficiary KYC (ADR-002); tax invoices and receipts (ADR-010); wallets/stored value; multi-currency.

## 4. Preconditions
A valid booking hold/order exists with a server-calculated amount from an accepted quote (REQ-006). Provider credentials and webhook secrets are in the secret manager. For production: ADR-002 accepted and provider capabilities (PromptPay/Thai QR, cards, refunds, split settlement, webhooks, reconciliation data) confirmed in writing. **[PROPOSED]** The mock adapter cannot be enabled in production (a configuration check, not a setting one person can change).

## 5. Main flows
**Charge:** checkout request with idempotency key → create payment intent (amount, currency, reference, expiry) → provider payment session → user pays off-platform or on the provider page → provider webhook → inbox → verify signature (raw body), deduplicate event ID, validate amount/currency/reference → transaction: update payment, post ledger entries, emit outbox event → booking confirmation proceeds (REQ-005).  
**Redirect return:** informational only; UI polls server state (T1-AC-024).  
**Refund:** request (policy-calculated per BR-007) → approval based on amount/risk threshold (REQ-022) → provider refund call with idempotency → webhook/result → ledger compensating entries → notification.  
**Reconciliation:** import provider settlement data → match to payments/refunds/fees → report unmatched, duplicated and amount-mismatched items (T1-AC-026) → exceptions queue.  
**Settlement:** period close computes gross, discounts, fees/commission, refunds, chargebacks and net per organization (BR-018) → finance approves → payout record created (execution per ADR-002).

**[PROPOSED] payment states:** `created → pending → succeeded | failed | expired | cancelled`; `refund_pending → refunded | refund_failed`; `partially_refunded`; `disputed`. Separate from booking state (BR-006). Final list **[OD-1]**.

## 6. Alternate and failure flows
- Invalid signature: reject, security event, no state change.
- Duplicate webhook: no second transition or ledger posting (T1-AC-023).
- Out-of-order events (for example, refund before payment confirmation): hold in inbox, process by provider sequence/time rules, or park for retry.
- Amount/currency/reference mismatch: do not confirm; mark exception; alert.
- Provider timeout creating an intent: retry with the same idempotency key; never create a second charge.
- Payment succeeds after hold expiry: handled per REQ-005 OD-2; ledger records the receipt regardless of booking outcome.
- Provider outage: booking stays `awaiting_payment` until expiry; no phantom confirmation.
- Refund retry after ambiguous provider response: query provider before retrying.
- Chargeback received: record, link to payment, freeze related settlement amount **[OD-5]**.

## 7. Data entities
Existing: `payment_intents`, `payment_webhook_events`, `ledger_accounts`, `ledger_entries`, `refunds`, `settlements`, `payouts`.  
**[PROPOSED]** `orders` (so tournament entries, memberships and lessons share one checkout path), `ledger_transactions` (balanced group of entries, posted_at, reference), `provider_settlement_lines`, `reconciliation_runs` and `reconciliation_exceptions`, `chargebacks`, `fee_postings` referencing the commission version (T1-AC-068), raw webhook body storage with retention policy (the current table keeps only a hash).  
Rules: money is integer satang plus ISO currency; entries are immutable; corrections use compensating entries; each ledger transaction must balance (sum of debits equals credits per currency), enforced by a constraint or deferred check. Rounding follows REQ-006 OD-2.

## 8. Permissions
Players see only their own payments and refunds. Venue staff with finance function see their organization's settlements. Finance approver approves refunds/payouts above threshold. No role can edit or delete ledger entries. Provider webhook endpoint is unauthenticated at session level but authenticated by signature/secret. Cross-tenant financial access is denied and audited.

## 9. Business rules
BR-006 in full (separate payment state, verified/deduplicated/idempotent webhooks, never mark paid from redirect, immutable ledger with compensating entries, policy-driven approved refunds, reconciliation, outage safety, payout prerequisites, provider capability confirmation); BR-005 (server price); BR-007 (refund calculation from snapshot); BR-018 (payout statement content); AGENTS.md (no hard deletion of financial records, signature-verified replay-safe callbacks).

## 10. API and events
`POST /payment-intents`, `GET /payments/{id}`, `POST /payments/{id}/refunds`, `POST /webhooks/{provider}`, `GET /organizations/{id}/settlements`, admin reconciliation and approval endpoints (REQ-022).  
Events: `payment.created|succeeded|failed|expired`, `refund.requested|approved|completed|failed`, `ledger.posted`, `reconciliation.exception`, `settlement.closed`, `chargeback.received`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-023
Given a provider webhook has a valid signature, when the same event is delivered repeatedly, then the payment transition and ledger posting occur once.

### T1-AC-024
Given a browser returns from a payment page, when no verified provider event exists, then the booking is not marked paid.

### T1-AC-025
Given a refund is requested, when approval and provider response complete, then original payment, refund and ledger entries remain linked and immutable.

### T1-AC-026
Given settlement data is imported, when reconciliation runs, then unmatched, duplicated and amount-mismatched transactions are reported.

New:

### T1-AC-129
Given a webhook arrives with an invalid or missing signature, when processed, then it is rejected before parsing business content, no state changes, and a security event is recorded.

### T1-AC-130
Given a webhook's amount, currency or reference differs from the stored payment intent, when processed, then the payment is not confirmed and a reconciliation exception is created.

### T1-AC-131
Given every ledger transaction is posted, when totals are checked per currency, then debits equal credits; an unbalanced transaction cannot be committed.

### T1-AC-132
Given ledger entries exist, when the application role attempts UPDATE or DELETE, then it is denied; corrections appear only as new compensating entries.

### T1-AC-133
Given a provider times out on intent creation or refund, when the request is retried with the same idempotency key, then at most one charge or refund results.

### T1-AC-134
Given a refund amount exceeds the configured approval threshold, when requested, then it remains pending until an authorized approver other than the requester approves; AI cannot approve it (BR-016).

### T1-AC-135
Given webhook events arrive out of order, when processed, then final payment state is consistent with provider truth and no ledger entry is posted twice.

### T1-AC-136
Given a settlement period closes, when the statement is produced, then gross, discounts, fees, refunds, chargebacks and net payable are itemised and the net equals the corresponding ledger balances.

### T1-AC-137
Given a payment is received for a booking that cannot be confirmed, when processed, then the receipt is ledgered and routed to the approved refund path; no overlapping booking is created.

### T1-AC-258
Given a payment state change is requested, when the pair of states is not an allowed transition, then it is rejected and the state is unchanged; payment state is stored separately from booking state (BR-006). **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-259
Given a payment intent is created, when its amount and currency are set, then they equal the booking's accepted quote total in THB; a client-supplied amount or currency is ignored and any other currency is rejected. **[PROPOSED]**

### T1-AC-260
Given a refund is requested, when its amount is calculated, then it comes from the booking's policy snapshot, total refunds for a payment never exceed the amount captured, and after an ambiguous provider response the provider is queried before any retry. **[PROPOSED]**

### T1-AC-261
Given an order already has an active payment intent, when another is requested, then no second active intent is created; and if a second payment for the same order succeeds, it is routed to the refund path and ledgered once. **[PROPOSED]**

### T1-AC-262
Given a webhook is received, when it is acknowledged to the provider, then it has first been durably persisted; and identical events delivered concurrently to several workers produce one transition and one ledger posting. **[PROPOSED]**

### T1-AC-263
Given the payment provider is unavailable or times out, when a customer is in checkout, then the booking stays `awaiting_payment` until expiry, no booking is confirmed without a verified event, and no second charge is created. **[PROPOSED]**

### T1-AC-264
Given a reconciliation exception is created, when it is handled, then it is queued with an owner and age, and it is resolved only by a recorded decision and compensating entries, never by editing ledger entries. **[PROPOSED]**

### T1-AC-265
Given a refund or payout is approved, or a reconciliation exception is resolved, when it commits, then requester, approver, amount, reason and time are recorded in the audit log. **[PROPOSED]**

### T1-AC-266
Given a player or venue finance user requests payment data that is not theirs (a player's own payments only; a venue's own organization settlements only), when processed, then access is denied and audited. **[PROPOSED]**

## 12. Test cases
From `docs/QA/TEST_STRATEGY.md` payment suite: invalid signature, duplicate/out-of-order webhook, mismatches, provider timeout/retry, redirect without webhook, partial/full refund, refund retry, reconciliation mismatch, ledger balancing and immutable correction. Plus: concurrent identical webhooks across workers; webhook inbox crash recovery (acknowledge only after durable persistence); chargeback flow; settlement statement vs ledger equality; fee rounding property tests; late-payment path; cross-tenant settlement access; mock provider contract tests reusable against the real adapter.

## 13. Telemetry
Payment success/failure rate, webhook lag and failure count, inbox/dead-letter depth, refund turnaround, reconciliation exception count and age, settlement variance, ledger imbalance attempts (alert on any), provider latency. No card data, tokens or secrets in telemetry.

## 14. Dependencies
REQ-005, REQ-006, REQ-017, REQ-021, REQ-022, REQ-024; ADR-002, ADR-010, ADR-007; provider contract and settlement documentation.

## 15. Open decisions
- OD-1 Final payment/refund state lists.
- OD-2 Merchant model and who holds funds (finance and legal).
- OD-3 Settlement timing, reserves, payout method, beneficiary verification.
- OD-4 Refund approval thresholds and risk rules.
- OD-5 Chargeback ownership and venue liability.
- OD-6 Tax lines and receipt/tax invoice flow (ADR-010).
- OD-7 Raw webhook payload retention period and PII handling.
- OD-8 Currency rounding mode and remainder treatment (shared with REQ-006). Per-line rounding decided 2026-11-30 (DR-07); mode and remainder owner deferred to finance.
