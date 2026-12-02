# Review of T1-REQ-018 Reviews & Disputes (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner, Operations and Legal approve it and the names are recorded. No requirement text was changed in this review. REQ-018 is P2 and outside the Phase 1 gate. Consumer-protection, defamation, takedown and right-of-reply questions are legal (DR-46, OD-5); this review gives no advice on them.
**Reviewed against:** `T1-REQ-018-REVIEWS-DISPUTES.md`, BR-014, BR-004, BR-006, BR-007, BR-015, BR-017, BR-001, `AUTHORIZATION_MATRIX.md`, `DATA_CLASSIFICATION.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-05, G-06, G-13), `DECISION_REGISTER.md` (DR-16, DR-17, DR-46, DR-53), and the reviews of REQ-005, 007, 014, 017, 021 and 022.
**Method:** read every section and AC and compared them with BR-014, the booking `disputed` state in REQ-005 and the refund approval path in REQ-007. I did not read REQ-019 or later.

## 1. Mapping check
The matrix maps ACs 056–057 to BR-014 (and AC-032 through REQ-009). Proposed in §10.1: 208, 209, 213 → BR-014; 210 → BR-014 and BR-017; 211 → BR-014 and BR-006; 212 → BR-014 and BR-017. Changes to propose:
- **BR-014 covers two things.** It speaks of reviews and moderation; its dispute bullet is only about evidence. The dispute workflow itself (window, handler, outcome states) has no business rule, and tournament disputes (REQ-014 C1) have none either. Add a rule or say that REQ-018 is the owner of booking and payment disputes only.
- **AC-209** (staff cannot edit): the matrix closes G-13 at AC level (209, 210). Add BR-017 (denied and audited) and BR-001 (venue staff scope).
- **AC-211** (refund from a dispute): BR-006 is right; add BR-017 and cite REQ-007's approval path and DR-16 for thresholds.
- **AC-210** (moderation notice to the author): add BR-015.
- **AC-208** (one review per booking): REQ-only; there is no BR for uniqueness.
- **AC-213** (aggregate recalculation): REQ-only; BR-018 (ranking) may use the rating and should cite it.
- **AC-057**: add BR-017 for the retention of evidence.
- The header cites BR-006 and BR-001 but §9 quotes only BR-014; say what BR-006, BR-017 and BR-001 contribute.
ADR-002 is `Open`; DR-16 and DR-21 are cited in the header and §14 without an ADR for the dispute or moderation tooling.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Dispute outcome versus booking state.** REQ-005 has a `disputed` booking state and OD-7 (outcome states: return to prior state, refunded, upheld) is "owned jointly with REQ-018". REQ-018 §5 lists outcomes (no action, refund, venue notice or penalty) but not the resulting booking state, nor whether a dispute before play blocks the slot (DR-53). Neither requirement owns the answer. | §5, REQ-005 OD-7, DR-53 | Product + Architecture |
| C2 | **Tournament disputes belong to nobody.** §3 excludes them and refers to REQ-014; REQ-014 refers to REQ-018 for disputes (REQ-014 C1). | §3, REQ-014 §14 | Requirement editor + Tournament Product Owner |
| C3 | **Dispute window versus booking policy.** OD-2 leaves the window open. §6 says a late dispute is "rejected or routed to exception". Payments have a provider chargeback window; if the dispute window is longer than the provider's, a player can win a dispute the platform can no longer recover. | §6, OD-2, ADR-002, DR-13 | Product + Finance + Legal ⚖ |
| C4 | **Review eligibility timing.** AC-056 requires a completed booking. A booking can be `completed` and later `disputed` (REQ-005); a review then exists for a service in dispute. §5 does not say whether the review is held, and AC-213 only recalculates the aggregate after a dispute outcome changes it. | §4, AC-056, AC-213, REQ-005 | Product |
| C5 | **Refund through a dispute versus REQ-006 policy.** Disputes can refund "service not provided", "wrong charge" and "venue cancellation". REQ-006 snapshots cancellation terms and REQ-003 has an open venue-initiated path (G-06, DR-17). A dispute outcome may then override the snapshot; limits, who may override and how it is recorded are not stated (AC-211 only requires the normal approval). | §5, AC-211, REQ-006, DR-17 | Product + Finance |
| C6 | **Penalties.** §5 lists "venue notice or penalty per platform policy". OD-4 refers to REQ-022 (suspension). REQ-022 has no penalty ladder and no AC for penalties from disputes. Who can impose one, and whether it needs the two-person rule of platform roles, is not stated. | §5, OD-4, REQ-022 | Product + Operations (DR-46) |
| C7 | **Moderator role does not exist.** §8 says moderators and support handle cases. The authorization matrix lists Moderator as "not covered yet (REQ-018)". Without it, AC-209 and AC-212 cannot be tested. | §8, AUTHORIZATION_MATRIX | Security |
| C8 | **Anonymity and labels.** OD-1 asks whether reviews are anonymous or show a verified label. §5 and AC-056 require a booking, so the reviewer is known to the platform. Whether the venue sees the reviewer's identity, and whether the review shows a display name (REQ-008 visibility, ADR-011 minors), is not stated. | OD-1, §8, REQ-008 | Product + Legal ⚖ |
| C9 | **Venue right of reply.** §5 allows one response. §8 and BR-014 do not say whether a venue can respond after removal, whether a response is moderated, or whether it appears when a review is held. | §5, OD-5 | Product |
| C10 | **Evidence handling.** Evidence is C3 (DATA_CLASSIFICATION). §7 stores assets with `scan_status`. Retention, deletion after the case and the link with a data subject request (REQ-021 C1: retention versus append-only) are not stated; BR-014 only says "retained under approved retention schedule", which does not exist. | §7, BR-014, REQ-021 | Legal + Security |
| C11 | **Dispute opener on behalf.** A venue may open a dispute "on a booking" (no-show contest). REQ-005 also lets staff mark no-show. Whether the same staff member can open and decide, and whether the platform decision is reviewed by a second person above a threshold (DR-16), is not stated. | §2, §5, DR-16 | Product + Finance |
| C12 | **Merged disputes.** §6 merges duplicate or conflicting disputes into one case. Which parties see the merged case, and which evidence each sees, is not stated. | §6, §8 | Requirement editor |
| C13 | **Retaliation.** §6 flags suspected retaliatory reviews. No rule defines retaliation signals or how a flag differs from a report; automated pre-moderation (OD-3) could remove a legitimate review. | §6, OD-3 | Product + Operations |
| C14 | **Event names.** REQ-017's catalogue lists `review.removed` and `dispute.decided`. REQ-018 also emits `review.published`, `moderation.decided`, `dispute.opened` and `dispute.closed`, which have no catalogue entry or recipients. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C15 | **Decisions cited.** ADR-002 is `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Review window.** AC-056 and AC-208 cover eligibility and duplicates. No AC for the window boundary (first or last day), or for a booking that is cancelled, refunded or in dispute.
2. **Review content.** No AC for length, language, rating range (an integer within bounds), or rejection of content with personal data of others.
3. **Venue response.** §5 allows one response. No AC says a second response is rejected and a response cannot be edited by staff after publication outside policy.
4. **Reporting.** No AC for a report: who may report, repeated reports from one user, abuse of the report function.
5. **Moderation.** AC-210 covers removal and edit. No AC for "keep" decisions (reason, audit), for an appeal by the author or venue, or for an SLA breach.
6. **Dispute lifecycle.** AC-057 and AC-211 cover evidence and refund. No AC for opening (eligible parties, state of booking, window), for the state transitions, for closing, or for a decision made by a person who is a party.
7. **Dispute and booking state.** No AC for the booking state before and after a dispute (C1, DR-53).
8. **Evidence.** AC-212 covers scan and logging. No AC for size and type limits, deletion by the uploader, evidence added after the decision, or access after retention expires.
9. **Isolation.** §8 says players review only their own bookings and venue staff act only for their venue. §12 lists cross-tenant dispute access. No AC.
10. **Audit.** Moderation, dispute decisions, evidence access and penalties are not all on REQ-021's audited list (REQ-021 C5). AC-209 audits denials; nothing requires an audit event for a decision.
11. **Aggregation.** AC-213 recalculates. No AC for the minimum number of reviews before a rating is shown, for the weighting of old reviews, or for a venue with no reviews.
12. **Notifications.** AC-210 notifies the author. No AC for the venue (a new review, a response) or for dispute parties (opened, decided).
13. **Review manipulation.** §6 flags manipulation. No AC for a venue that buys or incentivises reviews (BR-014 says "cannot be bought"), or for a booking made only to review.
14. **Money.** Disputes refund amounts as integer minor units with a currency; partial amounts above the paid amount are not addressed.
15. **AI.** No AC says an AI tool cannot decide, remove or edit reviews or disputes (BR-016, REQ-020).

I did not write these ACs. Gaps 1, 2, 3, 4, 8, 9, 10, 12, 14 and 15 can be drafted now. Gaps 5, 6, 7, 11 and 13 wait for DR-46 and DR-53. Gap 11 may also need Product.

## 4. Smaller points
- **Phase.** REQ-018 is P2, but the booking `disputed` state exists in REQ-005 (P0). Decide DR-53 before any booking state machine code, even if REQ-018 is built later.
- **Telemetry.** Fine. Keep review text and evidence out of telemetry.
- **Legal.** Takedown on request and a venue's right of reply (OD-5) are legal questions. This review gives no view.

## 4a. Step 1 applied (2026-12-02)
- Wording: header adds BR-015, says BR-014 does not define the dispute workflow and that tournament result disputes are outside this requirement, and marks ADR-002 Open.
- Gaps 1, 2, 3, 4, 8, 9, 10, 12, 14, 15: added proposed T1-AC-374 to 383.
- Not done: gaps 5, 6, 7, 11, 13 (DR-46, DR-53) and C1 to C14 decisions.

## 5. Recommendation
Do not approve REQ-018 yet.
1. **Now (wording):** correct the BR links in §1, mark ADR-002 as Open, and state in §3 and §9 who owns tournament disputes and what BR-006, BR-017 and BR-001 add.
2. **Decisions:** C1 (DR-53), C3, C5, C6, C11 (DR-16, DR-17, DR-46, DR-13), C2 (editor and Tournament Product Owner), C7 (Security), C8, C9, C10 (Legal and Product), C4, C12, C13 (Product), C14 (owners).
3. **Draft ACs now:** gaps 1 to 4, 8, 9, 10, 12, 14 and 15; the rest after the decisions.
