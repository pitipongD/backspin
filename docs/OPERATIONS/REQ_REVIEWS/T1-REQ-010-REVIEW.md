# Review of T1-REQ-010 Tournament Setup (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the Tournament Product Owner and the product owner approve it and the names are recorded. No requirement text was changed in this review. REQ-010 is P1 and outside the Phase 1 gate. It contains no tournament rules (they come from a rule profile under ADR-008, still open), and this review does not invent any; sanctioning, official-event claims and refunds on cancellation need legal and operations input (DR-23, DR-36).
**Reviewed against:** `T1-REQ-010-TOURNAMENT-SETUP.md`, BR-010, BR-013, BR-016, BR-018, `AUTHORIZATION_MATRIX.md` (§5 and the role list), `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-09), `DECISION_REGISTER.md` (DR-35, DR-36, DR-37, DR-38), `ADR-0002-OPEN-DECISIONS.md`, and the REQ-002, 005, 017, 021 and 022 reviews.
**Method:** read every section and AC and compared them with BR-010 and the matrix. I did not read REQ-011 to REQ-014, so entry, draw, schedule and result points are cross-references only.

## 1. Mapping check
The matrix maps ACs 033–035 to BR-010. Proposed in §10.1: 149, 150 → BR-010; 151, 152 → BR-010 and BR-001; 153 → BR-010 and BR-006; 154 → BR-016. Changes to propose:
- **AC-150** (participants notified of a frozen-config change) and **AC-153** (cancellation notifies participants): add BR-015.
- **AC-153** (refund of paid entries): BR-006 is right; the refund terms themselves are open (C2).
- The header lists BR-013 (rule profile determines scoring), but no REQ-010 AC tests scoring. That belongs to REQ-014; drop BR-013 from this header or add an AC that a rule profile selection carries its scoring settings.
ADR-008 is `Open`; ADR-013 and ADR-014 are accepted.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **When the configuration freezes.** BR-010 says frozen "at publication or registration opening". §5 says publish, then registration opens, then freeze. The proposed states separate `published` and `registration_open`. AC-035 and AC-150 say "after registration opens". Edits between publish and registration open are therefore unspecified. | BR-010, §5, §5 states, AC-035, AC-150 | Tournament Product Owner (DR-36) |
| C2 | **What is frozen.** AC-150 says "any frozen configuration". The set is not defined. A typo in the description and a change of format, fee, category or court are different. A fee change after entries are paid also needs a rule for the people who already paid. | AC-150, §5 | Tournament Product Owner |
| C3 | **Approval of amendments.** AC-035 requires approval; AC-150 says a change creates a new version and notifies, and does not mention approval. OD-5 asks who approves (organizer alone or a second person). Until OD-5, "approval" has no actor. | AC-035, AC-150, OD-5 | Tournament Product Owner + Operations (DR-36) |
| C4 | **Event cancellation refunds.** AC-153 sends every paid entry to "the approved refund path". No such path exists for event cancellation: REQ-011 sets refunds by withdrawal timing (DR-37), OD-6 limits what organizers may set, and who bears the provider fee is not said. | AC-153, OD-6, DR-37 | Product + Finance + Legal ⚖ |
| C5 | **Event timezone versus venue timezone.** AC-034 shows the venue timezone; §7 says the event timezone is authoritative for local schedules. A multi-venue event (OD-3) may have venues in different zones. | AC-034, §7, OD-3 | Product |
| C6 | **Who is an organizer at creation.** §4 requires an event-scoped role before an event exists. REQ-001 says event roles are granted by the organizer of that event. The first grant, and who may create an event, is not described. The authorization matrix has no tournament section (see gap 1). | §4, REQ-001 §8 | Security + Product |
| C7 | **Single or multi-venue.** `tournaments.venue_id` is single-venue; §7 proposes `tournament_venues`. OD-3 asks whether multi-venue is in launch. Scheduling (REQ-013) shares the question (DR-38). | §7, OD-3 | Architecture + Tournament Product Owner |
| C8 | **"Official" and "sanctioned" are not defined.** AC-151 and §6 use both words. The requirement does not say who sanctions, whether the platform can mark an event official itself, or what verification (OD-4, DR-23) proves. | AC-151, §6, OD-4 | Tournament Product Owner + Legal ⚖ |
| C9 | **Fees and the quote engine.** `tournament_fees` stores amounts, but REQ-006's quote and snapshot rules cover bookings. It is not said which module prices an entry, shows platform fees before entry (BR-018), or snapshots the fee and cancellation terms for an entry. | §7, AC-034 vs REQ-006 | Architecture |
| C10 | **Draft versus published edits.** The requirement does not say who sees a `draft`, only that players read published events. | §8 | Requirement editor |

## 3. Gaps in acceptance criteria
1. **Authorization matrix.** It has no tournament rows: create, edit, publish, amend, cancel, review rule profiles, verify organizers. §8 cannot be tested without them.
2. **State transitions.** No AC says an unlisted transition is rejected (the state list is open, OD-2).
3. **Rule profile selection.** §6 says a missing or unapproved profile version blocks publication. AC-149 covers unsupported formats only. Also missing: an event is pinned to one profile version and later profile changes do not alter it.
4. **Categories.** Categories carry event type, gender or category, age band, skill band and capacity. No AC for validation (overlaps, ranges, capacity above zero).
5. **Publication completeness.** §5 says "all required content" and AC-034 lists visible fields. The required list is not defined, so a test cannot check it.
6. **Court grants.** AC-152 covers a missing grant. Missing: what happens to matches already scheduled when a grant is revoked or expires mid-event (§12 tests it; DR-55 and REQ-013).
7. **Event cancellation.** AC-153 covers refunds and notices. No AC says the event's court occupancy is released and that cancellation is limited to authorized roles and states.
8. **Ownership.** No AC says an organizer can edit only their own event and that other tenants' events are not reachable (REQ-001 AC-003 is general).
9. **Concurrent edits.** §6 and §12 describe a version conflict. No AC.
10. **Audit.** Publish, amendment, cancellation and verification of an organizer are not on REQ-021's audited list (REQ-021 C5) and no AC requires them.
11. **AI limit.** AC-154 says an AI draft stays a draft. No AC says the AI tool cannot call publish, amend or cancel, even with the organizer's session (BR-016, REQ-020).
12. **Money.** Fees must be integer minor units with a currency; free events and zero fees are not addressed.

I did not write these ACs. Gaps 2, 3, 4, 8, 9, 10, 11, 12 can be drafted after C1 and C6 are answered. Gaps 1, 5, 6 and 7 need DR-36, DR-37 and DR-38.

## 4. Smaller points
- **Prize pools and gambling** are excluded (Master Spec §7), but nothing in the requirement stops an event from carrying a prize or wager field. Decide whether to say "no field exists" or to reject such content.
- **Telemetry** is fine; "event setup time" matches Master Spec §12.
- **Priority.** DR-35 (engine scope for the first release) should be decided before building any of REQ-010 to REQ-014.

## 4a. Step 1 applied (2026-12-02)
- Wording: header says BR-013 means only that a rule profile carries scoring settings, adds BR-015, and marks ADR-008 Open and the DR-55 point.
- Gaps 2, 3, 4, 8, 9, 10, 11, 12: added proposed T1-AC-299 to 306 (state transitions, rule profile pinning, category validation, ownership, version conflict, audit, AI limit, money).
- Not done: gaps 1, 5, 6, 7 (DR-36, DR-37, DR-38) and C1 to C10 decisions.

## 5. Recommendation
Do not approve REQ-010 yet.
1. **Now (wording):** correct the header (ADR-008 Open, BR-013) and the BR links in §1; align C5 and C10 once Product answers.
2. **Decisions:** C1, C2, C3, C8 (DR-36), C4 (DR-37 and Legal), C5, C7 (DR-38), C6 (Security + Product), C9 (Architecture).
3. **After those:** draft the ACs in gaps 2, 3, 4, 8, 9, 10, 11, 12, then gaps 1, 5, 6, 7.
