# T1-REQ-006-PRICING-POLICY

**Domain:** Pricing & Policy  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-004, BR-005, BR-007, BR-008 (member discounts), BR-018  
**Decisions:** ADR-010 (tax/accounting), ADR-002 (merchant model, affects fee lines)

## 1. Purpose
Produce transparent, server-calculated, itemised quotes and attach an immutable price and cancellation-policy snapshot to every booking.

## 2. Actors
Venue manager (maintains price rules and cancellation policy); player (requests quote); platform operations (fee/commission configuration, REQ-022); system (quote and snapshot).

## 3. Scope
**In:** versioned price rules (base, duration, peak/off-peak, member discount, promotion); quote calculation and expiry; cancellation/refund/reschedule/no-show policy definition and versioning; policy snapshot at booking; display of fees/commission before payment (BR-018).  
**Out:** payment execution (REQ-007); membership entitlement balances (REQ-015); promotion campaign management beyond rule definition; tax invoice generation (ADR-010).

## 4. Preconditions
Court bookable (REQ-003) with at least one published, effective price rule and a published cancellation policy for its venue. Platform fee configuration active (REQ-022).

## 5. Main flows
**Rule publishing:** manager drafts rule → validation (no overlapping effective ranges for the same scope unless explicit precedence **[OD-3]**) → publish creates a new immutable version with effective dates.  
**Quote:** player/system supplies court, interval, optional member context, promo code → server resolves rule version, computes itemised lines → returns quote with currency, per-line amounts, total, `expires_at`, price-rule version and cancellation-policy version.  
**Checkout:** hold references a quote ID; server re-checks quote validity; client-submitted totals are ignored (T1-AC-021). Booking stores `quote_snapshot` and `policy_snapshot` immutably.  
**Cancellation preview:** policy snapshot applied to the cancellation time returns an explainable refund/fee breakdown (BR-007).

**Quote lines (BR-005):** base court price, duration, peak/off-peak, member discount, promotion, taxes/fees (ADR-010 pending), total. Money is `{amount_minor, currency}`; no floating point.

## 6. Alternate and failure flows
- No applicable rule for the interval: no quote, clear error; the slot is not bookable.
- Discounts exceeding subtotal: total floors at zero, never negative (T1-AC-098).
- Promo invalid/expired/ineligible: quote omits it with a reason; no silent partial application.
- Price rule changes after quote: see quote-validity decision below.
- Quote expired: client must request a new quote; hold creation fails with a typed error.
- Rule edit attempted on a published version: creates a new version; old stays for snapshots.

**Quote validity vs re-acceptance (BR-005 vs T1-AC-022) [OD-1]:** BR-005 requires re-acceptance when the price changes after a quote; T1-AC-022 permits honouring the old quote. **[PROPOSED] reconciliation:** an unexpired quote is honoured exactly as issued (price and policy) until `expires_at`; once expired, or if any input changes, a new quote is issued and the user must accept it explicitly before payment. Needs product-owner approval.

## 7. Data entities
Existing: `price_rules` (rule_json, version, effective dates), `bookings.quote_snapshot`, `bookings.policy_snapshot`.  
**[PROPOSED]** `quotes` (id, user, court, interval, lines, totals, rule_version, policy_version, fee_version, expires_at, status), `cancellation_policies` (venue, version, effective dates, rule_json), `promotions`. `rule_json` needs a typed, versioned schema, not free-form JSON, so rules are testable **[OD-4]**. Fee/commission versions come from REQ-022 (T1-AC-068).

## 8. Permissions
Venue manager (with function grant) publishes price rules and policies for own venue within platform limits. Players read quotes they requested. Platform operations manage fees. Cross-tenant rule access denied (REQ-001).

## 9. Business rules
BR-005 (server-calculated, itemised, versioned rules, immutable snapshot, integer minor units, no negative totals, explicit stacking, re-acceptance on change); BR-007 (policy snapshotted and shown before payment; deterministic, explainable refund calculation); BR-018 (fees versioned and shown before booking).

## 10. API and events
`POST /quotes` **[PROPOSED]**, `GET /quotes/{id}`, `POST/GET/PATCH /venues/{id}/price-rules`, `POST /venues/{id}/price-rules/{id}/publish`, `GET/POST /venues/{id}/cancellation-policies`, `GET /bookings/{id}/cancellation-preview`.  
Events: `price_rule.published`, `cancellation_policy.published`, `quote.issued`, `quote.expired`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-020
Given a booking quote is requested, when price rules apply, then the server returns an itemized quote with currency, expiry and policy version.

### T1-AC-021
Given a client alters the submitted total, when checkout is created, then the server-calculated total is authoritative.

### T1-AC-022
Given a venue changes pricing after quote creation, when an unexpired quote is checked out, then the quote is honoured exactly as issued; and given the quote has expired or an input has changed, when checkout is attempted, then a new quote is issued and the user must accept it before payment (DR-08, decided 2026-11-30).

New:

### T1-AC-098
Given discounts, promotions and member benefits apply, when the quote is computed, then stacking follows the explicit configured order and the total is never negative.

### T1-AC-099
Given a quote is issued, when its inputs are re-evaluated for the same request and rule versions, then the result is deterministic and identical, including rounding.

### T1-AC-100
Given a booking is created, when its snapshots are stored, then later changes to price rules, cancellation policy or fees do not alter the booking's price or refund outcome.

### T1-AC-101
Given a price rule is published, when it overlaps an existing effective rule for the same scope without explicit precedence, then publication is rejected.

### T1-AC-102
Given a quote is displayed, when the user views it, then all fees, commission-derived charges, taxes (once defined) and the cancellation summary are shown before payment.

### T1-AC-103
Given a quote has expired, when it is used to create a hold, then the request is rejected with a typed error and a new quote is required.

## 12. Test cases
Property-based tests on money arithmetic and rounding; peak/off-peak boundary at exact transition instants and in venue-local time; stacking order permutations; zero and negative-total guards; quote expiry boundary; rule version selection by effective date; rule edit creates new version; snapshot immutability after rule change; tampered client total; cancellation preview across policy tiers; cross-tenant rule write.

## 13. Telemetry
Quotes issued/expired/converted, quote-to-hold conversion, re-quote rate (price-change friction), rule publish events, rejected promo reasons, quote latency.

## 14. Dependencies
REQ-003, REQ-005, REQ-007, REQ-008 (member context via REQ-015), REQ-022 (fees/commission); ADR-010, ADR-002.

## 15. Open decisions
- OD-1 ~~Quote validity and re-acceptance~~ **Resolved 2026-11-30 (DR-08, option A):** unexpired quotes are honoured as issued; a new quote needs acceptance after expiry or an input change; the lifetime is bound to the hold duration and set through DR-25.
- OD-2 Rounding: **per line decided 2026-11-30 (DR-07)**; the rounding mode and who bears remainders are deferred to finance.
- OD-3 ~~Rule precedence~~ **Resolved 2026-11-30 (DR-28):** most specific wins (court rule over venue rule; explicit date range over weekly pattern); equal-specificity overlaps are rejected at publish time.
- OD-4 ~~Typed schema~~ **Resolved 2026-11-30 (DR-28):** price-rule and policy JSON use a typed, versioned schema; the schema itself is still to be written.
- OD-5 Tax treatment in quote lines (VAT inclusive/exclusive) pending ADR-010.
- OD-6 Venue-initiated and weather cancellation policy parameters (BR-007 separate path).
- OD-7 Limits on what venues may configure (minimum/maximum refund tiers) within platform policy.
