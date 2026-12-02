# Review of T1-REQ-012 Draw & Seeding (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the Tournament Product Owner and the product owner approve it and the names are recorded. No requirement text was changed in this review. REQ-012 is P1 and outside the Phase 1 gate. Seeding, bye and replacement policies come from the rule profile (ADR-008, still open); this review does not invent tournament rules.
**Reviewed against:** `T1-REQ-012-DRAW-SEEDING.md`, BR-010, BR-011, BR-016, BR-001, BR-017, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-09), `DECISION_REGISTER.md` (DR-35, DR-36), `AUTHORIZATION_MATRIX.md`, and the reviews of REQ-010, 011, 017 and 021.
**Method:** read every section and AC and compared them with BR-010 and the REQ-010 and REQ-011 findings. I did not read REQ-013 or REQ-014, so scheduling and standings points are cross-references only.

## 1. Mapping check
The matrix maps ACs 039–041 to BR-010. Proposed in §10.1: 161, 162, 164 → BR-010; 163 → BR-011; 165 → BR-016; 166 → BR-001. Changes to propose:
- **AC-163** (revision after withdrawal): BR-011 and BR-010, and BR-015 (affected participants are notified).
- **AC-166** (denied and audited): add BR-017.
- **AC-041** (retained version, reason, actor and notifications): BR-010 and BR-015.
ADR-008 is `Open`. The header does not cite ADR-009 although OD-4 asks about seeds from an external rating.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **When entries are frozen.** §4 says entries are "closed or explicitly frozen". §5 starts with the organizer closing entries. Whether a draw can be generated before registration closes is not said, and REQ-010's proposed state list has `registration_closed` but no draw state. | §4, §5, REQ-010 states | Tournament Product Owner (DR-36) |
| C2 | **Which entries enter the input set.** §5 locks "eligible confirmed entries". §6 blocks generation when "unpaid entries are included contrary to policy", which implies a policy where unpaid entries may be included. REQ-011 keeps payment independent of eligibility and does not say whether `confirmed` requires payment. | §5, §6 vs REQ-011 §5 | Tournament Product Owner |
| C3 | **Waitlist promotion versus draw replacement.** After publication, REQ-011 promotes from the waitlist when a slot frees (AC-156), and AC-163 revises the draw using the rule profile's replacement or lucky-loser rule. Both fill the same vacancy; which applies, and in which order, is not said. | AC-163 vs REQ-011 AC-156 | Tournament Product Owner (DR-37) |
| C4 | **Regeneration.** §5 lets the organizer regenerate a draft, each time with a new version. Unlimited regeneration lets an organizer re-draw until a favourable result appears, and the draft versions' visibility and audit are not stated. The seed's origin is also not stated (system-generated and recorded, or supplied). | §5, AC-161 | Tournament Product Owner + Security |
| C5 | **Eligibility changes after the freeze.** REQ-011 AC-157 allows an organizer to change eligibility of an accepted entry. If that happens after the input hash or after publication, the requirement does not say whether the draw must be revised or the change blocked. | AC-157 (REQ-011) vs §5 | Tournament Product Owner |
| C6 | **Who is told of a revision.** AC-041 says "participant notifications"; AC-163 says "affected participants". All entrants of the category or only those affected is not stated, nor what the impact analysis must contain. | AC-041, AC-163, BR-010 | Tournament Product Owner |
| C7 | **Doubles.** §12 lists "doubles identity validation", but no flow or AC says draw nodes refer to a pair, or what happens when a partner changes after the draw. | §12 | Requirement editor + Product |
| C8 | **Separation of duties.** The same organizer generates, approves and publishes. OD-5 asks who approves a post-publication re-draw only. Whether the first approval needs a second person is not asked. | §2, OD-5 | Tournament Product Owner |

## 3. Gaps in acceptance criteria
1. **Input set.** No AC says only entries allowed by C2 are in the input, and that withdrawn, ineligible and waitlisted entries are excluded.
2. **Stale input.** No AC says generation is rejected if the entry set changed after the input hash was computed.
3. **Concurrent generation.** §6 says one active draft per category version and a conflict for the second. No AC.
4. **Draft visibility.** §8 says players read published draws only. No AC says a draft draw is not readable by players.
5. **Approval before publish.** No AC says a draw cannot be published without an approval record, and that publication is atomic.
6. **Regeneration control.** Every generation, including discarded drafts, is recorded and auditable (C4). No AC.
7. **Reproducing old draws.** AC-162 checks new releases against golden files. No AC says earlier algorithm versions stay runnable so any stored draw can be reproduced after the algorithm changes.
8. **Formats beyond single elimination.** AC-162 lists sizes for the elimination draw. Round robin, group-to-knockout and consolation have a test list line but no AC (depends on DR-35 and OD-6).
9. **Isolation before publication.** AC-166 covers alteration after publication. A user without the role editing a draft, or another organizer's event, is not covered.
10. **Audit.** Generation, approval, publication and revision are not all on REQ-021's audited list (REQ-021 C5). Only "draw changes after publication" is listed.
11. **Eligibility change after freeze (C5).** No AC.

I did not write these ACs. Gaps 1, 2, 3, 4, 5, 7, 9, 10 can be drafted after C1 and C2 are answered. Gaps 6 and 11 need C4 and C5. Gap 8 needs DR-35.

## 4. Smaller points
- **Phase.** Decide DR-35 first; it names the formats of the first release (OD-2) and the PRNG (OD-3).
- **Telemetry** expects zero determinism-check failures. Make that a release gate, not only a metric.
- **AI.** AC-165 and BR-016 are consistent. As in REQ-010, an AI tool should not be able to call approve or publish.

## 4a. Step 1 applied (2026-12-02)
- Wording: header adds BR-015 and BR-017, marks ADR-008 Open and cites ADR-009 (OD-4).
- Gaps 3, 4, 5, 7, 9, 10: added proposed T1-AC-311 to 316 (concurrent generation, draft visibility, approval and atomic publish, reproducing old draws, isolation, audit).
- Not done: gaps 1, 2 (wait for C1, C2), 6, 8, 11 and C1 to C8 decisions.

## 5. Recommendation
Do not approve REQ-012 yet.
1. **Now (wording):** correct the header (ADR-008 Open, mention ADR-009) and the BR links in §1.
2. **Decisions:** C1, C2, C3, C5, C6, C8 (DR-35, DR-36, DR-37), C4 (with Security), C7 (Product).
3. **After those:** draft the ACs in gaps 1 to 5, 7, 9, 10, then 6, 8, 11.
