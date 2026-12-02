# T1-REQ-015-MEMBERSHIP-PACKAGES

**Domain:** Membership & Packages  
**Priority:** P2  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Recurring-payment capability depends on the payment provider (ADR-002).  
**Business rules:** BR-008, BR-005, BR-006, BR-004, BR-015, BR-017, BR-001  
**Decisions:** ADR-002, ADR-010 (tax on recurring charges); both are Open

## 1. Purpose
Let venues and the platform sell memberships and prepaid packages whose benefits are applied consistently in quotes and bookings, with entitlement balances that can be reproduced from a ledger.

## 2. Actors
Player (buyer); venue owner/manager (defines plans); platform (platform-wide plans, if any); system (renewal, expiry, entitlement postings).

## 3. Scope
**In:** plan definition (scope: organization, venue or platform); benefits (priority booking window, discount, included hours, blackout dates, expiry); purchase via `orders`; package hours as ledgered entitlements; renewal, cancellation and failed-payment states; benefit application in quotes; manual corrections by authorised staff.  
**Out:** loyalty points marketplace, gift cards, cross-venue clearing between organizations (DR-13 settlement), family plans.

## 4. Preconditions
Venue plan published and approved; payment path available (REQ-007); price and quote engine can apply plan benefits (REQ-006). For recurring billing: provider support confirmed.

## 5. Main flows
**Define plan:** manager sets scope, price, duration, benefits, blackout dates, cancellation/refund terms → versioned → published.  
**Purchase:** order → payment → on verified payment, entitlement granted with scope, validity, benefits and balance (T1-AC-049).  
**Use:** when quoting or confirming a booking, benefits are evaluated server-side; discounts appear as quote lines; included hours are consumed by a ledger entry posted in the same transaction as the confirmation (T1-AC-198).  
**Correction:** authorised staff post compensating entries with reason; balance remains reproducible (T1-AC-050).  
**Renewal:** scheduled charge → success extends validity; failure moves to `past_due`, retries per policy, then `suspended`/`expired`.

**[PROPOSED] membership states:** `active`, `past_due`, `suspended`, `cancelled`, `expired`. Final list and grace rules **[OD-2]**.

## 6. Alternate and failure flows
- Concurrent bookings using the last included hour: exactly one consumes it (T1-AC-199).
- Booking cancelled: entitlement hours restored by compensating entry per policy snapshot.
- Benefit does not apply (blackout date, wrong venue): quote shows why.
- Membership expires between quote and payment: quote honours the state at issue within its validity, or re-quotes (REQ-006 DR-08).
- Plan changed after purchase: existing members keep purchased terms.
- Refund of a membership: policy-driven via REQ-007, with benefits already used accounted for.

## 7. Data entities
**[PROPOSED]** `membership_plans` (organization/venue/platform scope, version, benefits_json, price, status), `memberships` (user, plan_version, status, valid_from, valid_to), `entitlement_accounts` and `entitlement_entries` (immutable; positive/negative hour or credit postings, reason, reference booking), `membership_events` (renewal, failure, cancellation). Balances are derived from entries, never stored as the only source.

## 8. Permissions
Venue managers with `pricing.manage` define plans; buyers see their own memberships; staff see members of their venue per `bookings.view`/`finance.view`; corrections require reason and audit. Cross-tenant plan access denied.

## 9. Business rules
BR-008: benefits scoped to organization/venue or platform; priority booking, discount, included hours, blackout dates and expiry explicit; package usage ledgered, corrections auditable; renewal/cancellation and failed-payment states explicit. BR-005: discounts cannot make totals negative; stacking explicit (T1-AC-098 in REQ-006 is the floor rule). BR-004: consumption is posted atomically with confirmation and is idempotent. BR-006: payments, refunds and compensating entries are ledgered. BR-017: manual adjustments are audited. BR-015: failed renewal and suspension notices.

## 10. API and events
`GET/POST /venues/{id}/membership-plans`, `POST /memberships` (via checkout), `GET /me/memberships`, `POST /memberships/{id}/cancel`, `POST /entitlements/{id}/adjustments`.  
Events: `membership.activated|renewed|past_due|expired|cancelled`, `entitlement.posted`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-049
Given a membership plan is purchased, when entitlement is granted, then venue scope, validity, benefits and usage balance are recorded.

### T1-AC-050
Given package hours are consumed or corrected, when ledger entries are posted, then remaining balance is reproducible from the ledger.

New:

### T1-AC-197
Given a plan version is published, when it is edited later, then members who purchased earlier keep the terms of their version.

### T1-AC-198
Given a booking uses included hours, when it is confirmed, then the consumption entry is posted atomically with the confirmation and is idempotent on retry.

### T1-AC-199
Given two bookings try to use the last remaining included hour concurrently, when both confirm, then only one consumes it and the other is quoted without the benefit or rejected per policy.

### T1-AC-200
Given a renewal payment fails, when the retry policy is exhausted, then the membership moves through the defined past-due and suspended states and benefits stop at the defined point, with the member notified.

### T1-AC-201
Given a benefit has blackout dates or a venue scope, when a quote is requested outside them, then the benefit is not applied and the quote explains why.

### T1-AC-202
Given a booking that used entitlement is cancelled, when refund policy runs, then hours are restored or forfeited by compensating entry per the stored policy snapshot.

### T1-AC-356
Given a membership purchase payment fails, is paid twice, or arrives after the plan was unpublished, when it is processed, then no entitlement is granted on failure, only one is granted on a duplicate, and a late payment follows the refund path. **[PROPOSED]**

### T1-AC-357
Given a membership checkout request is repeated, when it is processed, then only one membership is created. **[PROPOSED]**

### T1-AC-358
Given entitlement entries exist, when any application role tries to update or delete one, then it is denied; the balance never goes below zero except by an authorised correction, and each consumption references its booking. **[PROPOSED]**

### T1-AC-359
Given a booking cancellation is retried or the membership has expired, when hours are restored, then they are restored at most once and an expired membership follows the stored policy snapshot. **[PROPOSED]**

### T1-AC-360
Given a membership discount applies, when a quote is built, then it appears as a quote line, cannot make the total negative (T1-AC-098), and stacking follows the explicit rule. **[PROPOSED]**

### T1-AC-361
Given a plan grants a priority booking window, when a member and a non-member book at the window boundary, then only the member can book inside the extended window and the boundary instant is stated by the plan. **[PROPOSED]**

### T1-AC-362
Given a user requests a plan or membership, when the request is processed, then buyers see only their own memberships, venue staff only their venue's members, and cross-tenant plan access is denied. **[PROPOSED]**

### T1-AC-363
Given a renewal charge succeeds or is retried, when it is processed, then validity is extended once, under the purchased plan version. **[PROPOSED]**

### T1-AC-364
Given plan prices and credits are saved, when they are validated, then they are integer minor units with a currency and a free plan is stated explicitly. **[PROPOSED]**

## 12. Test cases
Ledger-reproducible balance after sequences of purchases, uses, corrections and cancellations (property-based); concurrency on last hour; renewal success/failure paths; blackout and scope rules; version stability; refund with partial use; cross-tenant plan access; quote line rendering.

## 13. Telemetry
Active members, renewal rate, past-due rate, entitlement utilisation, benefit-driven bookings, correction count.

## 14. Dependencies
REQ-005, REQ-006, REQ-007, REQ-017, REQ-021; ADR-002, ADR-010.

## 15. Open decisions
- OD-1 Whether recurring billing is supported by the chosen provider at launch.
- OD-2 Grace period and state rules for failed renewals.
- OD-3 Cancellation effect (end of period vs immediate) and refund rules.
- OD-4 Platform-wide plans and who funds platform discounts.
- OD-5 Tax treatment of memberships and package prepayments (ADR-010) and revenue recognition ownership with finance.
