# Review of T1-REQ-013 Scheduling & Court Allocation (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the Tournament Product Owner and the product owner approve it and the names are recorded. No requirement text was changed in this review. REQ-013 is P1 and outside the Phase 1 gate. Rest intervals, weather policy and event constraints come from the rule profile (ADR-008, still open); this review does not invent any.
**Reviewed against:** `T1-REQ-013-SCHEDULING-ALLOCATION.md`, BR-012, BR-010, BR-007, BR-015, BR-016, `ADR-0013-TENANT-ISOLATION-RLS.md`, `ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-11), `DECISION_REGISTER.md` (DR-35, DR-38, DR-55), and the reviews of REQ-003, 005, 010, 012 and 017.
**Method:** read every section and AC and compared them with BR-012, ADR-013 and ADR-014 (the court occupancy and cross-tenant grant points) and the REQ-003 and REQ-005 findings. I did not read REQ-014, so scoring points are cross-references only.

## 1. Mapping check
The matrix maps ACs 042–044 to BR-012. Proposed in §10.1: 167, 170, 171, 172 → BR-012; 168 → BR-012 and BR-016; 169 → BR-012 and BR-007. Changes to propose:
- **BR-007 is the wrong rule for notifications.** BR-007 covers cancellation, reschedule and no-show policy for bookings. The header cites "BR-007 (notification of changes)" and the proposal links AC-169 to it. Notification of schedule changes (AC-044, 171) belongs to BR-015. Replace BR-007 with BR-015 in the header and the proposal, or say which part of BR-007 applies.
- **AC-167** (all occupancy rows or none): add ADR-014 as the source; it is also a BR-004-style atomicity rule, but BR-012 is the closest.
- **AC-169** (reschedule recorded): add BR-017.
ADR-008 is `Open`. ADR-013 and ADR-014 are accepted, but the ADR-013 point about the RLS policy for `tournament_block` rows (DR-55) is still open.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **A court grant does not reserve time.** REQ-010 grants an organizer permission to use courts. Occupancy rows are written only when the schedule is published (§5). Between the grant and publication, consumers can book the same slots, and the schedule can become infeasible (AC-170 then marks it stale). The requirement does not say whether the event may hold the court windows earlier. | §5, §6, AC-170, REQ-010 AC-152, ADR-014 item 7 | Product + Architecture |
| C2 | **Revoked or expired grant after publication.** §6 says affected matches are unscheduled and flagged. That cancels a published schedule that players already received. Notice, who decides, and how the venue's right to revoke is balanced against the organizer's commitment are not stated. The RLS policy for these cross-tenant rows is also open (ADR-013, DR-55). | §6, ADR-013 | Product + Architecture (DR-55) |
| C3 | **Reproducibility versus a time limit.** AC-172 says a proposal is identical, "or differences are explained by a recorded seed". §6 returns a partial best result when the solver time limit is reached, which depends on timing and is not reproducible. §7 records the input hash and solver version but not a seed. REQ-012 requires fully deterministic draws; REQ-013 is weaker. | AC-172, §6, §7 | Architecture (OD-1) |
| C4 | **Draw revisions after scheduling.** A draw revision after publication (REQ-012 AC-163) changes the matches. How it invalidates or updates a published schedule is not stated. | §4 vs REQ-012 AC-163 | Tournament Product Owner |
| C5 | **Rescheduling and the occupancy rows.** §5 says reschedule is validated against all constraints. It does not say the court occupancy rows move atomically, or what happens if the new slot is already booked by a consumer. §6 mentions only a collision with another match. | §5, §6 | Architecture |
| C6 | **Constraints that are not collected.** The hard constraints include official availability and, "if collected", player availability. OD-3 and OD-4 ask whether these are collected at all. Without them the scheduler can only check overlaps, rest and courts. | §5, OD-3, OD-4 | Tournament Product Owner (DR-38) |
| C7 | **Weather and delay authority.** AC-171 reschedules by the rule profile. Who declares a delay, whether it can be backdated, and whether suspended matches resume or restart are rule-profile parameters not yet defined (OD-5). | AC-171, OD-5 | Tournament Product Owner |
| C8 | **Court-use charges.** OD-6 asks about charges between organizer and venue (payments). Nothing in the requirement or REQ-007 covers them, and no AC does. | OD-6 | Product + Finance |
| C9 | **Decisions cited.** ADR-008 is `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Constraints beyond overlap.** BR-012 lists court availability, surface, capacity, maintenance and lighting. AC-042 covers overlaps only. No AC checks surface, lighting, capacity or blackout constraints.
2. **Rest interval.** AC-043 mentions rest. No AC states the boundary (exactly the minimum rest) or that the value comes from the rule profile.
3. **Partial result.** §6 says a partial result is labelled and never presented as complete. No AC, and it must not be publishable.
4. **Write access.** §8 says only the scheduling service writes `tournament_block` rows. No AC says a venue, consumer or direct API call cannot, or that every insert checks the court grant (ADR-014 item 7).
5. **Race with consumers.** REQ-003 AC-087 covers a blackout versus a hold. No AC covers a tournament block versus a consumer hold for the same interval, where exactly one must win.
6. **Reschedule.** AC-169 records old and new values. No AC says the occupancy moves atomically, that unauthorized users cannot reschedule, that concurrent reschedules give a version conflict (§6), or that a collision with a consumer booking is rejected (C5).
7. **Officials.** §6 says an unavailable official is reassigned or flagged. No AC.
8. **Draw revision interplay (C4).** No AC.
9. **Isolation.** An organizer manages only their own event, and venue managers see only blocks on their own courts (§8). No AC.
10. **Audit.** Publication, reschedule and delay are not on REQ-021's audited list (REQ-021 C5). AC-169 records the change but does not require an audit event.
11. **Delays.** AC-171 covers rescheduling and notification. Who may declare a delay, and that it is audited, have no AC.
12. **Performance.** §12 lists large-event solver performance and time-limit behaviour. No target or AC (OD-1, DR-52).

I did not write these ACs. Gaps 1, 2, 3, 4, 5, 6, 9, 10 can be drafted now. Gaps 7 and 11 wait for DR-38, and gap 8 for the answer to C4. Gap 12 waits for the solver spike and DR-52.

## 4. Smaller points
- **Phase.** The solver spike (OD-1) should come before any build. DR-55 and ADR-013's open RLS point block the cross-tenant write path.
- **Telemetry.** Fine. Add the count of schedules blocked by missing grants.
- **AI.** AC-168 keeps AI proposals as drafts. As in REQ-010 and REQ-012, an AI tool should not be able to call publish or reschedule.

## 4a. Step 1 applied (2026-12-02)
- Wording: header replaces BR-007 by BR-015 for notifications and adds BR-017.
- Gaps 1, 2, 3, 4, 5, 6, 9, 10: added proposed T1-AC-317 to 324 (constraints beyond overlap, rest boundary, partial result, write access to `tournament_block`, race with consumers, reschedule, isolation, audit). AC-322 does not cover a collision with a consumer booking (C5).
- Not done: gaps 7, 8, 11, 12 (DR-38, C4, DR-52) and C1 to C8 decisions.

## 5. Recommendation
Do not approve REQ-013 yet.
1. **Now (wording):** replace BR-007 by BR-015 for notifications, mark ADR-008 as Open, and correct the BR links in §1.
2. **Decisions:** C1, C2 (Product and Architecture, DR-55), C3, C5 (Architecture), C4, C6, C7 (DR-38), C8 (Product and Finance).
3. **Draft ACs now:** gaps 1 to 6, 9, 10; the rest after the decisions.
