# Review of T1-REQ-015 Membership & Packages (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner, Finance and Legal approve it and the names are recorded. No requirement text was changed in this review. REQ-015 is P2 and outside the Phase 1 gate. Recurring billing, tax and revenue recognition of prepaid hours and consumer-law terms for memberships need Finance and Legal input (DR-44, DR-14); this review gives no advice on them.
**Reviewed against:** `T1-REQ-015-MEMBERSHIP-PACKAGES.md`, BR-008, BR-004, BR-005, BR-006, BR-015, BR-017, `AUTHORIZATION_MATRIX.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-07, G-18), `DECISION_REGISTER.md` (DR-08, DR-10, DR-13, DR-14, DR-44), and the reviews of REQ-005, 006, 007, 017 and 021.
**Method:** read every section and AC and compared them with BR-008 and the booking, quote and payment findings. I did not read REQ-016 or later, so those points are cross-references only.

## 1. Mapping check
The matrix maps ACs 049, 050 and 098 to BR-008. Proposed in §10.1: 197, 199 → BR-008; 198 → BR-008 and BR-004; 200, 202 → BR-008 and BR-006; 201 → BR-008 and BR-005. Changes to propose:
- **AC-098** (a discount never makes the total negative) belongs to REQ-006 and BR-005. Keep it in BR-005 and cite it from REQ-015 instead of mapping it to BR-008; REQ-015 itself has no AC for the same rule with membership discounts.
- **AC-200** (failed renewal): add BR-015 (member notified).
- **AC-202** (cancelled booking restores hours): add BR-004 and BR-017 (compensating entry).
- **AC-199** (concurrent last hour): BR-008 and BR-004 (concurrency pattern, ADR-014 style).
- **AC-197** (version stability): REQ-only for purchased terms; BR-006 (policy snapshot) is the closest rule.
- The header lists BR-006 but §9 only quotes BR-008 and BR-005; §9 should say what BR-006 and BR-004 contribute.
- The header does not cite BR-017 or BR-001 (tenant isolation, gap 8). ADR-002 and ADR-010 are cited; both are `Open`.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Recurring billing against the launch scope.** §5 renewal is a scheduled charge. DR-10 defers recurring bookings, and OD-1 asks whether the provider supports recurring billing at all. If it does not, "renewal" becomes a manual repurchase and §5 flows, `past_due` and AC-200 do not apply as written. | §5, AC-200, OD-1, DR-10, ADR-002 | Product + Finance (DR-44, DR-13) |
| C2 | **Who is the seller.** Memberships can be platform, organization or venue scoped. The merchant model and who holds funds is open (DR-13). For a venue plan the money flow, commission (BR-018, REQ-007 fee postings) and the refund obligation are not stated, and §3 excludes cross-venue clearing. An organization-scope plan used at several venues is then a clearing problem. | §3, §5, DR-13 | Product + Finance + Legal ⚖ |
| C3 | **Platform-funded discounts.** OD-4 asks who funds platform-wide plans. Without an answer the ledger cannot say which party bears the discount, and REQ-007 settlement lines cannot be built. | OD-4, REQ-007 | Product + Finance |
| C4 | **Included hours and the booking price.** AC-198 consumes hours at confirmation. REQ-006 quotes a price per slot; an hour of one price tier (peak) may be worth more than an off-peak hour. The requirement does not say whether an "hour" is a fixed unit, usable at any slot, or only at set times, nor whether a longer or multi-court booking consumes more. | §3, §5, REQ-006 | Product |
| C5 | **Quote versus consumption.** §6 says a quote "honours the state at issue within its validity". A quote can promise "no charge, one included hour"; the hour may be consumed by another booking first (AC-199). The rule that decides is "rejected per policy" without saying which policy. | §6, AC-199, DR-08 | Product + Architecture |
| C6 | **Hold versus consumption.** AC-198 posts the entry at confirmation. A booking hold (REQ-005) does not reserve the hour; two holds can both expect it, and the second finds it gone at payment time. Whether the hour is reserved at hold, quote or confirmation is not stated. | §5, AC-198, REQ-005 | Product + Architecture |
| C7 | **Expiry of hours.** Plans have expiry (BR-008). Whether unused hours expire at the end of the period, whether expiry posts a ledger entry, and whether a refund pays out the value of unused hours are not stated (OD-3 only asks about cancellation effect). | BR-008, OD-3 | Product + Finance + Legal ⚖ |
| C8 | **Cancellation versus consumed benefits.** OD-3 leaves immediate versus end-of-period cancellation open. §6 says refunds account for benefits already used, but how the value of a used discount or hour is priced is not stated. | §6, OD-3 | Finance + Legal ⚖ |
| C9 | **Suspended and booked.** §5 moves to `past_due` then `suspended`/`expired`. Bookings already confirmed with the benefit stay confirmed? The requirement does not say whether they are cancelled, repriced or kept, nor whether the grace-period (OD-2) benefits still apply. | §5, AC-200, OD-2 | Product |
| C10 | **Plan versions versus unpublished plans.** AC-197 keeps old terms for existing members. A venue that unpublishes or is suspended (REQ-002) leaves members with benefits at a venue that cannot take bookings. Not addressed. | §6, REQ-002 | Product |
| C11 | **Manual corrections.** §5 lets "authorised staff" post compensating entries, §8 says `pricing.manage`/`finance.view` hold the scope. No role is named for adjustments, nor a limit or second approval. The authorization matrix has no membership rows (it says P0 resources only). | §5, §8, AUTHORIZATION_MATRIX | Security + Product |
| C12 | **Minors and family.** Family plans are out of scope. A minor's purchase or a guardian paying is not mentioned (ADR-011). | §3 | Product + Legal ⚖ |
| C13 | **Event names.** REQ-017's catalogue lists `membership.past_due`. REQ-015 also emits `membership.activated|renewed|expired|cancelled` and `entitlement.posted`, which have no catalogue entry or recipients. `entitlement.posted` is an internal event, not a notification. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C14 | **Decisions cited.** ADR-002 and ADR-010 are `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Purchase failure and late payment.** AC-049 grants on verified payment. No AC for a failed payment (no entitlement), a duplicate payment (single entitlement, REQ-007 AC-137 style), or a payment that arrives after the plan was unpublished.
2. **Idempotent purchase.** No AC says a repeated checkout request does not create two memberships.
3. **Ledger properties.** AC-050 says balance is reproducible. No AC says entries are immutable (no update or delete by any application role), the balance never goes below zero except by an allowed correction, or that entries reference the booking.
4. **Cancel and restore.** AC-202 covers the booking cancellation. No AC for restoration to an expired membership, or double restoration if cancellation is retried.
5. **Discounts.** No AC states that a membership discount appears as a quote line, cannot make a total negative (REQ-006 AC-098 applies, but not tied to REQ-015), and that stacking follows the explicit rule (BR-005).
6. **Priority booking window.** BR-008 lists priority booking. No AC says a member can book inside the extended window and a non-member cannot, or what happens at the boundary.
7. **Cancel flow.** §10 has `POST /memberships/{id}/cancel`. No AC for its effect (OD-3), for who may call it, or for an idempotent repeat.
8. **Manual corrections.** AC-050 covers posting. No AC says a correction needs a reason, an audit event, an authorized role, and an approval above a limit (C11).
9. **Isolation.** §8 says cross-tenant plan access is denied and buyers see their own memberships. No AC.
10. **Renewal.** AC-200 covers failure. No AC for success (validity extended once, idempotent on a retried charge), for a renewal at a changed plan version, or for a renewal after the provider cannot charge.
11. **Audit.** Plan publication and price changes, membership suspension and entitlement adjustments should be on REQ-021's list (REQ-021 C5). Only price/fee/commission changes are listed. No AC requires an audit event.
12. **Money.** Plan prices and credits must be integer minor units with a currency; free or zero-price plans and rounding of a discounted hour are not addressed (REQ-006).
13. **Refund of a membership.** §6 mentions it. No AC (needs OD-3, DR-44).
14. **Tax.** No AC for a tax invoice on purchase (G-18, ADR-010).
15. **Reporting.** Telemetry lists utilisation, but no AC says unused prepaid hours (a liability) can be reported by plan. Finance should confirm whether that is required (OD-5).

I did not write these ACs. Gaps 1, 2, 3, 4, 5, 6, 9, 10 and 12 can be drafted now. Gaps 7, 8 and 11 need C11 and OD-3. Gaps 13, 14 and 15 wait for DR-44, DR-14 and Finance.

## 4. Smaller points
- **Phase.** REQ-015 is P2. Its dependencies (provider recurring support, the quote engine, `orders`) are Phase 1 and P0 items; decide DR-44 only after DR-13 and DR-14.
- **Telemetry.** Fine. Keep user identifiers out of utilisation metrics.
- **Money-like balances.** Prepaid hours are a stored value. Whether regulation treats prepaid balances differently (for example expiry or refund rights) is a legal question for DR-44; this review does not answer it.

## 4a. Step 1 applied (2026-12-02)
- Wording: header adds BR-015, BR-017 and BR-001 and marks ADR-002 and ADR-010 Open; §9 says what BR-004, BR-006, BR-017 and BR-015 add. AC-098 stays in BR-005 and is also kept linked to BR-008 in the matrix because membership discounts use it.
- Gaps 1, 2, 3, 4, 5, 6, 9, 10, 12: added proposed T1-AC-356 to 364.
- Not done: gaps 7, 8, 11 (C11, OD-3), 13, 14, 15 (DR-44, DR-14) and C1 to C13 decisions.

## 5. Recommendation
Do not approve REQ-015 yet.
1. **Now (wording):** correct the BR links in §1 (AC-098 stays with REQ-006, add BR-015, BR-017, BR-004), mark ADR-002 and ADR-010 as Open (C14), and add the missing sentences to §9 for BR-004 and BR-006.
2. **Decisions:** C1, C2, C3, C7, C8 (DR-44, DR-13, with Finance and Legal), C4, C5, C6, C9, C10 (Product and Architecture), C11 (Security), C12 (Legal), C13 (owners).
3. **Draft ACs now:** gaps 1 to 6, 9, 10 and 12; the rest after the decisions.
