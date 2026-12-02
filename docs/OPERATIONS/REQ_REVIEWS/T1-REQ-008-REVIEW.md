# Review of T1-REQ-008 Player Profile (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review. REQ-008 is P1: it is not in the Phase 1 gate list (REQ-001 to 007, 017, 021, 022, 024). Age thresholds, consent for minors, retention and privacy notices are legal questions (DR-34, DR-40, DR-21) and this review gives no legal advice.
**Reviewed against:** `T1-REQ-008-PLAYER-PROFILE.md`, BR-001, BR-009, BR-017, `DATA_CLASSIFICATION.md`, `AUTHORIZATION_MATRIX.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-08), `DECISION_REGISTER.md` (DR-33, DR-34, DR-40), and the P0 reviews of REQ-001, REQ-004, REQ-021 and REQ-022.
**Method:** read every section and AC and compared them with BR-009 and the classification table. I did not read REQ-009, REQ-011 or REQ-018, so the open-match, entry-list and moderation points are cross-references only.

## 1. Mapping check
The matrix maps ACs 027–029 to BR-009. Proposed in §10.1: 144, 145, 146 and 148 → BR-009; 147 → BR-009 and BR-001. Changes to propose:
- **AC-144** and **AC-147** stay with BR-009 (and BR-001 for AC-147). The header cites **BR-017**, but no AC tests export, deletion or retention (§12 mentions DSR export). Either drop BR-017 from the header until DR-21 decides, or add an AC (gap 1).
- **AC-148** is the only AC for juniors and stays gated by ADR-011 (G-08).
ADR-009 and ADR-011 are cited as decisions; both are `Open` (DR-33, DR-34).

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Default visibility.** §5 says new profiles default to the most private setting. AC-144 says that by default "only the minimum fields required for bookings are visible to others". Fully private and minimum-for-booking differ, and "others" is not defined (other players, venue staff, organizers). | §5, AC-144, OD-1 | Product + Legal (DR-40) |
| C2 | **Friends level without a friends model.** `friends` is one of three visibility levels, but the friends model (mutual follow or request and accept) is open. The level cannot be tested until it is defined. | §5, OD-4 | Product (DR-40) |
| C3 | **Age gate with no age source.** AC-148 blocks public profile and matching below an approved threshold, and ADR-011 has no threshold. OD-3 asks whether date of birth is collected at all. If it is not, AC-148 cannot be evaluated. REQ-001 registration collects no age either, so it is also not stated where an age is declared. | AC-148, §3, OD-3, REQ-001 §5 | Product + Legal (DR-34, DR-40) |
| C4 | **Visibility versus tournament and match disclosure.** AC-147 says every API, including the tournament entry list, applies the same visibility rules. Published draws, schedules and results (REQ-012 to 014) name players. The requirement does not say whether taking part in an event overrides a `private` setting, and with whose consent. | AC-147, §8 | Product + Legal |
| C5 | **Block versus existing shared activity.** BR-009 says block overrides discovery and messaging, and §5 adds open-match interaction. It is not said what happens when two blocked players already share a booking, an open match or a tournament entry. | AC-029, AC-146, BR-009 | Product |
| C6 | **Rating model.** BR-009 allows three provenance types. OD-2 asks whether launch is self-declared only. `externally_verified` needs an integration that does not exist (ADR-009 Open), and how a `platform_estimated` rating is calculated is not described. | BR-009, AC-145, OD-2 | Product + Legal (DR-33) |
| C7 | **Entities.** `user_profiles`, `player_profiles` and `player_relationships` already exist, and §7 proposes `profile_visibility`, `blocks` and new rating fields. It is not said which table owns which field or whether `blocks` replaces a relationship type. | §7 | Architecture (ERD review) |
| C8 | **Moderator access is not on the audit list.** §8 says moderators see reported content with audited access. REQ-021's list of audited actions has no entry for it (same finding as REQ-021 C5). | §8 vs REQ-021 §5 | Requirement editor |

## 3. Gaps in acceptance criteria
1. **Export, deletion and retention.** §3 sends export and deletion through REQ-021. No AC says a profile export contains profile data or that deletion is handled (OD-5, DR-21).
2. **Input handling.** §6 says invalid or abusive text goes through validation and moderation with no silent staff edit, and avatars are uploaded files. No AC covers length and character validation, file type, size and scanning for the avatar, or stripping location data from image metadata (precise location is C3 in `DATA_CLASSIFICATION.md`).
3. **Ownership and enumeration.** §8 says players edit only their own profile. No AC says another user's profile cannot be edited, or that `GET /players/{id}` does not let a caller enumerate or scrape profiles beyond what visibility allows.
4. **Visibility change takes effect.** AC-027 covers viewing after a change. No AC says the change applies on the next read everywhere, including the search read model (REQ-004 freshness bound) and caches.
5. **Rating history.** AC-145 covers creation. Missing: a rating record cannot be edited after the fact (a new record replaces it), history and effective dates are kept, and only the system or an authorized process creates `platform_estimated` or `externally_verified` records.
6. **Platform access.** §8 says platform administrators have no default profile access. No AC; ties to REQ-022 C1.
7. **Report flow.** §5 says a report creates a moderation item. No AC, and the reporter's identity protection is not stated.
8. **Unblock.** No AC says what unblocking restores.
9. **Date of birth.** §7 says only the derived age band is exposed. If DOB is collected (OD-3), an AC should say DOB is never returned by any API or shown to other users.
10. **AC-144 untestable** until OD-1 sets the default list.

I did not write these ACs. Gaps 3, 4, 5, 6, 7 can be drafted now. Gaps 1, 8, 9, 10 wait for DR-21 and DR-40, and gap 2 can be drafted after a quick check of the shared upload rules in REQ-002 AC-085.

## 4. Smaller points
- **Telemetry** says no per-person profile content. Good; also keep names out of logs (REQ-021 AC-115).
- **Phase.** Nothing here is needed for Phase 1. REQ-009 and REQ-011 both depend on it, so DR-40 should be decided before them.
- **Languages and locale** feed REQ-017 template choice (AC-107); say that the language field is the source.

## 4a. Step 1 applied (2026-12-02)
- Wording: header marks ADR-009 and ADR-011 as Open and notes that BR-017 has no AC here; §5 default now matches AC-144 (most private setting that still lets bookings work).
- Gaps 3, 4, 5, 6, 7: added proposed T1-AC-293 to 298 (profile ownership, enumeration, visibility change on next read, rating history, platform access, reports).
- Not done: gap 2 (upload rules), gaps 1, 8, 9, 10 (DR-21, DR-40), C1 to C6 decisions.

## 5. Recommendation
Do not approve REQ-008 yet.
1. **Now (wording):** correct the header (ADR-009 and ADR-011 Open, BR-017 note) and make C1 consistent once Product picks the default.
2. **Draft ACs now:** gaps 3, 4, 5, 6, 7 (and 2 after the upload check).
3. **Decisions (DR-40, DR-33, DR-34):** C1 to C6; with Legal for C3 and C4.
4. **After DR-21:** gaps 1, 8, 9, 10 and OD-5.
