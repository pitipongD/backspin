# Review of T1-REQ-006 Pricing & Policy (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review.
**Reviewed against:** `T1-REQ-006-PRICING-POLICY.md`, BR-004, BR-005, BR-007, BR-008, BR-018, `AUTHORIZATION_MATRIX.md` §6, `TRACEABILITY_MATRIX.md` (§2, §3, §4), `DECISION_REGISTER.md` (DR-07, 08, 14, 17, 28), `ADR-0002-OPEN-DECISIONS.md`, and the REQ-003 and REQ-005 reviews.
**Method:** read every section and AC and compared them with the cited rules and the decisions recorded on 2026-11-30. I did not read REQ-007 or REQ-022, so gaps about fee and commission configuration are only cross-referenced.

## 1. Mapping check
The matrix maps REQ-006 to BR-005 (ACs 020–022, 098–103), BR-007 (099, 100 — see below) and BR-018 (102). Corrections to propose, all link changes:
- **BR-007 row lists AC-099 and AC-100.** AC-099 is price determinism (BR-005), not a cancellation rule. AC-100 (snapshot immutability) fits BR-007 and BR-004. Propose moving AC-099 to BR-005 only.
- **BR-004:** add AC-100 and AC-103 (snapshot stored with the booking; expired quote cannot create a hold).
- **BR-008:** add AC-098 (member benefits in stacking). The BR-008 row lists only 049 and 050.
The header lists BR-018 and ADR-010 and ADR-002; see C6.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Stale text about quote validity.** §6 still presents "BR-005 vs T1-AC-022" as an open conflict with a [PROPOSED] reconciliation that "needs approval". DR-08 decided this and OD-1 is resolved, and AC-022 already states the decision. | §6 last paragraph, OD-1, DR-08 | Requirement editor (wording) |
| C2 | **Stale text about precedence.** §5 and AC-101 reject overlapping rules "without explicit precedence". DR-28 decided that the most specific rule wins and only equal-specificity overlaps are rejected at publish. As written, AC-101 would reject overlaps the decision allows. | §5, AC-101 vs OD-3, DR-28, BR-005 | Requirement editor (wording) |
| C3 | **Quote lifetime versus hold.** BR-005 binds the quote lifetime to the hold duration and says it is never longer. The requirement does not say what happens when the quote expires after the hold exists but before payment is confirmed. AC-022 and AC-103 test "checkout" and "hold creation", and "checkout" is used for both the hold and the payment step. | BR-005, AC-022, AC-103, §5 | Product |
| C4 | **Reschedule in policy scope.** §3 includes reschedule policy and the matrix lists reschedule limits, but reschedule is deferred past launch (REQ-005 OD-6, DR-25). | §3, REQ-005 OD-6 | Product |
| C5 | **Rounding testability.** AC-099 requires identical results "including rounding", but the rounding mode and remainder owner are not decided (DR-07). The AC can only assert determinism, not amounts. | AC-099, OD-2 | Finance (DR-07) |
| C6 | **Decisions cited as made.** ADR-010 (tax) and ADR-002 (merchant model) are `Open`. AC-102 mentions "taxes (once defined)" and "commission-derived charges", and it is not stated whether commission (a venue-side charge) is shown to the player. | Header, AC-102, OD-5 | Finance + Legal (DR-14, ADR-002) |
| C7 | **"Explicit configured order" for stacking.** AC-098 refers to an order that is "configured", but no section says who configures it (platform or venue) or where. BR-005 says stacking rules are explicit. | AC-098, BR-005 | Product |

## 3. Gaps in acceptance criteria
1. **No applicable rule.** §6 says no quote and the slot is not bookable. No AC. This is also what makes REQ-003's proposed AC-230 (activation needs a published rule) testable, and "published" must be defined here (effective on the date of the interval).
2. **Peak and off-peak pricing.** §12 tests boundaries at exact transition instants in venue-local time, but no AC says it, and nothing says how a booking that crosses a peak boundary is priced (by slot, by minute, by the start time). This needs a product rule before the rule schema is written (DR-28 schema is still to be written).
3. **Server-side verification of inputs.** A client may supply member context and promo code. AC-021 covers the total only. No AC says member status and promo eligibility are verified server-side and never taken from the client (AGENTS.md).
4. **Promo handling.** §6 says an invalid, expired or ineligible promo is omitted with a reason and never partly applied. No AC.
5. **Rule and policy versioning.** §6 says editing a published version creates a new version and the old one stays. No AC says a published version is immutable or that versions are selected by effective date (listed in §12).
6. **Cancellation policy.** §3 and §5 define a policy and a cancellation preview. ACs cover only the snapshot (AC-100) and display (AC-102). Missing: policy publishing validation, refund tier boundaries at the exact cutoff instant in venue-local time, and that the preview is deterministic and explains each amount (BR-007). REQ-005 AC-019 checks the displayed refund against the snapshot.
7. **Ownership and tenancy.** §8 says players read only their own quotes and cross-tenant rule access is denied. No AC for either; the test list names only a cross-tenant rule write.
8. **Audit.** Publishing a price rule or policy changes money outcomes. No AC requires actor, scope, version and timestamp (BR-017), unlike REQ-003's proposed AC-232.
9. **Quote lifetime bound.** BR-005 and DR-08 say it is never longer than the hold duration. No AC.
10. **Platform limits (OD-7).** §8 says venues configure "within platform limits". No limits exist, so no AC can be written yet.

I did not write these ACs. Gaps 1, 3, 4, 5, 7, 8, 9 can be drafted now. Gap 2 needs a product rule, gap 6 needs DR-17 for refund tiers beyond the generic checks, and gap 10 needs DR-17 limits.

## 4. Smaller points
- **AC-020.** Lists "expiry and policy version" only. §5 also returns price-rule version and fee version; the AC should name them so they are tested.
- **Fee configuration.** Fees and commission come from REQ-022 (AC-068) with two-person approval in the matrix. Nothing to change here; check that REQ-022 AC-068 covers fee version in the quote.
- **Promotions scope.** §3 excludes campaign management but §7 lists a `promotions` table. Decide what a promotion is at launch (a rule type only?).
- **Telemetry.** Fine. Add rejected-quote reasons if gap 1 is accepted.

## 4a. Step 1 applied (2026-12-02)
- Wording: C1 (§6 now states the DR-08 decision), C2 (§5 and AC-101 follow DR-28), AC-020 names the price-rule, fee and policy versions, header marks ADR-010 and ADR-002 as Open (C6).
- BR links: AC-099 removed from BR-007; AC-100, 103 added to BR-004; AC-098 added to BR-008 (matrix §2).
- Gaps 1, 3, 4, 5, 7, 8, 9: added proposed T1-AC-251 to 257 (no applicable rule, server-side verification, promo handling, versioning, ownership, audit, quote lifetime).
- Not done: C3, C4, C5, C7, gap 2 (peak boundary rule), gap 6 and gap 10 (DR-17), DR-07, DR-14.

## 5. Recommendation
Do not approve REQ-006 yet.
1. **Now (wording):** fix C1 and C2, update AC-020 to name the versions, correct the header (C6) and the BR links in §1.
2. **Draft ACs now:** gaps 1, 3, 4, 5, 7, 8, 9.
3. **Decisions:** C3 (Product, with REQ-005 C1), C4 (with REQ-005 C2), C7, gap 2 (peak boundary rule), DR-07 (C5), DR-14 and ADR-002 (C6).
4. **After DR-17:** gaps 6 and 10.
