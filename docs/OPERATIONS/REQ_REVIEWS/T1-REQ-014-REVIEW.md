# Review of T1-REQ-014 Scoring & Results (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the Tournament Product Owner and the product owner approve it and the names are recorded. No requirement text was changed in this review. REQ-014 is P1 and outside the Phase 1 gate. Scoring formats, non-standard endings and dispute windows come from the rule profile (ADR-008, still open); this review does not invent tennis scoring rules or take the ITF rulebook as final (BR-013 says to verify it per sanctioned event).
**Reviewed against:** `T1-REQ-014-SCORING-RESULTS.md`, BR-013, BR-014, BR-010, BR-017, BR-015, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-12, G-17, G-19), `DECISION_REGISTER.md` (DR-35, DR-36, DR-39, DR-52), `AUTHORIZATION_MATRIX.md`, and the REQ-017, 018, 021 and 013 reviews.
**Method:** read every section and AC and compared them with BR-013, the REQ-018 scope and the earlier tournament reviews. I did not read REQ-015 or later, so those points are cross-references only.

## 1. Mapping check
The matrix maps ACs 045–048 to BR-013. Proposed in §10.1: 173, 174, 175, 176, 177, 179 → BR-013; 178 → BR-014. Changes to propose:
- **BR-014 is the wrong home for tournament disputes.** BR-014 covers reviews, moderation and disputes of the platform, and REQ-018 lists "tournament result disputes (REQ-014)" as out of its scope. The header cites "BR-014 (disputes)" and §14 lists "REQ-018 (disputes)" as a dependency. Neither requirement owns the tournament dispute workflow. Either state which part of BR-014 applies and have REQ-018 take it, or add a tournament-dispute rule to BR-013.
- **AC-047** (correction by authorized users, history retained): add BR-017 and BR-015 (participants notified, §5).
- **AC-176** (downstream updates repeatable): add BR-010 (bracket advancement). It is also an idempotency rule that has no BR of its own.
- **AC-178** (dispute decision recorded): add BR-017.
- **AC-173 and AC-174**: REQ-only. Idempotency and ordering of score events have no BR.
- The header does not cite BR-015 for notifications or BR-001 for tenant and event isolation (gap 8).
ADR-008 is `Open`. The header does not cite ADR-013 although event-scoped roles for scorers depend on it.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Who owns tournament disputes.** REQ-014 depends on REQ-018 for disputes; REQ-018 excludes them. No requirement has the evidence rules, the adjudicator's independence, or the notification path for a tournament dispute. | §14, REQ-018 §3 | Requirement editor + Tournament Product Owner (DR-36) |
| C2 | **Two scorers versus the sequence rule.** AC-174 rejects out-of-order events by expected sequence, while §6 allows a conflict between two scorers (OD-2). With two active scorers the sequence number alone cannot decide which submission wins. | §6, AC-174, OD-2 | Architecture + Tournament Product Owner (DR-39) |
| C3 | **Server wins versus offline entry.** §6 says server state wins on offline conflict and nothing is "silently overwritten"; AC-177 says conflicts are "listed for resolution". Who resolves, and whether points entered offline can be discarded after the scorer saw them accepted, is not stated. A live court may then show a different score from the one the players watched. | §6, AC-177 | Product + Tournament Product Owner |
| C4 | **Offline clock and ordering.** Events keep "original timestamps" but ordering uses the sequence number. A device clock can be wrong. The requirement does not say which one is authoritative, or whether timestamps are display data only. | §6, §7 | Architecture |
| C5 | **Public result before verification.** §5 says verify, then publish. §5 live score shows "final" state; AC-179 says an unverified result is never shown as final. A completed match that is not yet verified is neither live nor final, and the public wording for it is not defined. | §5, AC-179 | Product |
| C6 | **Published means immutable, yet corrected.** BR-013 says published results are immutable to ordinary users. §5 creates a new version on correction. Which version downstream standings and brackets read, and what happens to results already used (next-round draw already played), is covered only by "impact analysis shown" (§6). No rule decides whether a later round is reset. | §5, §6, AC-047, AC-176 | Tournament Product Owner (DR-36) |
| C7 | **Dispute versus correction.** A dispute marks the match `disputed` (AC-178) and a correction is a separate flow (AC-047). Whether a dispute can lead to a correction, who may decide both (OD-3, OD-4), and whether one person may decide a dispute about their own decision is not stated. | §5, OD-3, OD-4 | Tournament Product Owner (DR-36) |
| C8 | **Postponed is a result type.** BR-013 lists `postponed` among result statuses. §3 lists it too. Postponement is a schedule change (REQ-013 AC-171), and a postponed match has no result to publish or immutable-lock. | BR-013, §3 vs REQ-013 | Requirement editor + Tournament Product Owner |
| C9 | **Standings have no owner.** §3 puts standings out of scope; OD-6 asks who owns them; AC-176 says standings updates are driven by published events. Rankings or tie-breaks affect round-robin advancement (REQ-012) and no requirement owns the calculation (G-19). | §3, OD-6, G-19 | Tournament Product Owner (DR-39) |
| C10 | **Unverified live score and minors.** Live public scores name players. REQ-008 and REQ-011 C8 raise profile visibility and age questions; OD-5 asks about public visibility rules but does not link to them. | §5, OD-5, REQ-008 | Product + Legal ⚖ |
| C11 | **Event names.** REQ-017's catalogue lists `result.published|corrected|disputed`. REQ-014 also emits `score.recorded` and `match.completed`, which are not in the catalogue and have no recipients. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C12 | **Decisions cited.** ADR-008 is `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Scoring variants (G-12).** AC-045 says "validates transitions" without listing which profiles. No AC covers no-ad, standard tie-break, match tie-break or configured set formats, and AC-175 only blocks a missing profile. They depend on DR-35 and the rule profile.
2. **Match completion.** §5 says the engine marks completion when the profile's conditions are met. No AC says a result is drafted only then, and that further points after completion are rejected.
3. **Boundary and property tests.** §12 asks for property-based tests per profile. No AC states the properties (a score never decreases, a game is won by a rule-profile margin, state rebuilds from the event log to the same value).
4. **Rebuild.** §7 says score state can be rebuilt from the log. No AC says a rebuild gives the same state.
5. **Scorer assignment.** §6 says a single active scorer is assigned. No AC says a non-assigned scorer is denied (§12 lists it as a test) or that a revoked scorer cannot submit.
6. **Verification and publication.** No AC says verification and publication need an authorized official, that publication is atomic, and that a result is not published before verification.
7. **Immutability.** AC-047 covers correction. No AC says an ordinary user's direct edit of a published result is rejected.
8. **Correction approval.** No AC for approval (OD-4), for the impact analysis in §6, or that a correction notifies affected participants.
9. **Non-standard endings.** AC-048 is generic. No AC for the combinations (retirement mid-set, walkover before start) or that each requires a reason and an authorized recorder.
10. **Dispute rules.** AC-178 covers a dispute inside the window. No AC for a dispute outside it, for who may raise one (§5 says player or captain), or for resolution by the party involved.
11. **Isolation.** Players act only on their own match and organizers only on their own event (§8). No AC.
12. **Audit.** Verify, publish, correct and dispute resolution are partly on REQ-021's list (only "published-result corrections"); verification, dispute decisions and score-event entry by an official are not. AC-047 retains history but does not require an audit event.
13. **Live feed.** AC-179 covers display. No AC for reconnect, for a client that falls behind, or that the API is the source of truth when the feed and API disagree (§10).
14. **Offline.** AC-177 is the only AC. No AC for a rejected event with a stale expected sequence after reconnect, or for duplicate event IDs from two devices.
15. **Performance and lag.** Telemetry lists entry latency and live-feed lag but no target (DR-52).
16. **AI.** No AC says an AI tool cannot enter, verify, publish or correct scores (BR-016, REQ-020).

I did not write these ACs. Gaps 2, 3, 4, 5, 6, 7, 11, 12 and 16 can be drafted now. Gaps 1 and 9 wait for DR-35. Gaps 8, 10 and 13 wait for DR-36 and DR-39, and gap 14 for C3 and C4. Gap 15 waits for DR-52.

## 4. Smaller points
- **Phase.** Decide DR-39 (one scorer or arbitration, live feed mechanism, standings owner) together with DR-35 before building REQ-014. Standings ownership (C9) also affects REQ-012 round robin.
- **Telemetry.** Fine. Keep player names out of the live-feed lag and conflict metrics.
- **Match integrity.** The scope excludes video and line-calling. Betting and match-fixing risk is not mentioned (Master Spec §7 excludes gambling, but a live public score feed is a possible input to it). Decide whether Security wants a note.

## 4a. Step 1 applied (2026-12-02)
- Wording: header replaces BR-014 by BR-015 and explains that BR-014 does not define tournament disputes; §14 says REQ-018 has no tournament dispute tooling; header marks ADR-008 Open and adds ADR-013.
- Gaps 2, 3, 4, 5, 6, 7, 11, 12 (partly), 16: added proposed T1-AC-325 to 333 (completion, rebuild, properties, scorer assignment, verify and publish, immutability, isolation, audit, AI limit).
- Not done: gaps 1, 8, 9, 10, 13, 14, 15 (DR-35, DR-36, DR-39, DR-52) and C1 to C11 decisions.

## 5. Recommendation
Do not approve REQ-014 yet.
1. **Now (wording):** fix the BR-014 and REQ-018 references (C1), add BR-015, BR-017, ADR-013 and mark ADR-008 as Open (C12), and correct the BR links in §1.
2. **Decisions:** C1, C6, C7 (DR-36), C2, C3, C4 (Architecture and DR-39), C8, C9 (Tournament Product Owner), C5, C10 (Product and Legal), C11 (owners).
3. **Draft ACs now:** gaps 2 to 7, 11, 12 and 16; the rest after the decisions.
