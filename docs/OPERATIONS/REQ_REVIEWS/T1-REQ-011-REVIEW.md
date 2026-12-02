# Review of T1-REQ-011 Registration & Eligibility (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the Tournament Product Owner and the product owner approve it and the names are recorded. No requirement text was changed in this review. REQ-011 is P1 and outside the Phase 1 gate. Eligibility criteria come from the event's rule profile (ADR-008, still open); this review does not invent any. Refunds on withdrawal, rating use and minors' entry involve legal and finance questions (DR-37, DR-34) and this review gives no advice on them.
**Reviewed against:** `T1-REQ-011-REGISTRATION-ELIGIBILITY.md`, BR-009, BR-010, BR-011, BR-006, `AUTHORIZATION_MATRIX.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-10), `DECISION_REGISTER.md` (DR-37, DR-40), `ADR-0002-OPEN-DECISIONS.md`, and the reviews of REQ-005, 007, 008, 010 and 017.
**Method:** read every section and AC and compared them with BR-011, the booking and payment patterns of REQ-005 and REQ-007, and the REQ-008 and REQ-010 findings. I did not read REQ-012 to REQ-014.

## 1. Mapping check
The matrix maps ACs 036–038 to BR-011. Proposed in §10.1: 155, 156, 158, 160 → BR-011; 157 → BR-011 and BR-017; 159 → BR-011 and BR-006. Changes to propose:
- **AC-156** (waitlist promotion) and **AC-157** (entrant notified): add BR-015.
- **AC-159** (withdrawal outcome follows the rule profile): add BR-010.
- **AC-158** (idempotent entry): REQ-only; there is no BR for entry idempotency. The pattern is BR-004's "confirmation is idempotent" applied to entries.
- The header cites **BR-001**, but no AC tests tenant or event isolation (gap 8).
ADR-008, ADR-009 and ADR-011 are all `Open`.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **When capacity is taken.** §5 says an entry is `pending`, then payment, then "confirmed or waitlisted if capacity is full". That order would take payment before knowing whether the player gets a slot. §5 Capacity says the last slot is allocated in one transaction, but not at which step (entry creation, payment, confirmation). Bookings use a timed hold for this; entries have none. | §5, AC-036, AC-160 | Tournament Product Owner + Architecture |
| C2 | **Status list is incomplete.** §6 says an entry may return to "pending/expired". The status list has no `expired`, and a doubles entry waiting for the partner has no status of its own. | §5, §6 | Requirement editor |
| C3 | **What capacity counts in doubles.** Capacity is per category. Whether it counts entries (pairs) or players is not stated. | §5, BR-011 | Tournament Product Owner |
| C4 | **Who pays for a doubles entry.** Split payment is out of launch scope for bookings (DR-10). For entries, the requirement does not say whether the captain pays the whole fee, each player pays a share, or the partner's payment is optional. | §3, §5, DR-10 | Product + Finance |
| C5 | **Eligibility from self-declared ratings.** BR-009 requires ratings to be labelled self-declared, platform-estimated or externally verified. Eligibility by skill band can use only declared data at launch, which is easy to understate. OD-6 asks about platform-estimated ratings; it does not ask whether a self-declared one may decide eligibility. | OD-1, OD-6, BR-009 | Tournament Product Owner (DR-37) |
| C6 | **Age and category inputs have no source.** §4 assumes the profile holds the data the rule profile needs. REQ-008 has no date of birth or category yet (REQ-008 C3 and OD-3). | §4, REQ-008 | Product + Legal |
| C7 | **Exceptions.** AC-037 says an out-of-eligibility entry is "rejected or routed" to an exception process. Whether the rule profile decides which, who may approve (the organizer alone?), and whether the organizer may approve an entry of their own or a related person is not stated. | AC-037, §8 | Tournament Product Owner (DR-36) |
| C8 | **Public entry lists versus profile visibility.** §8 applies profile visibility to public entry lists (AC-147). Published draws and results name players (REQ-008 C4). | §8 vs REQ-008 | Product + Legal |
| C9 | **Terms snapshot for entries.** AC-159 uses "the event's cancellation terms". If the organizer amends the terms after freeze (REQ-010 C2, C9), the entrant's terms are not stated, and no snapshot is stored as bookings do (REQ-006). | AC-159, REQ-010 | Architecture + Tournament Product Owner |
| C10 | **Event names.** REQ-017's catalogue has `entry.confirmed|waitlisted|promoted`; REQ-011 also emits `entry.created`, `entry.withdrawn` and `eligibility.decided`. Withdrawal and eligibility decisions have no notification entry. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |

## 3. Gaps in acceptance criteria
1. **Payment failure and expiry.** §6 says the slot is released per policy. No AC for release, for the status, or for a payment arriving after the slot was released (the entry equivalent of REQ-005 AC-092 and REQ-007 AC-137, which cover bookings only).
2. **Promotion race.** AC-036 covers the last slot under concurrent entries. No AC covers a new entrant racing a waitlist promotion for the same freed slot.
3. **Withdrawal.** AC-159 follows the rule profile. No AC says a withdrawal frees the slot, triggers promotion, and after the draw notifies REQ-012.
4. **Missing eligibility data.** §6 says the entry goes under review and is never auto-approved. No AC. Also missing: eligibility is evaluated server-side from stored data and never from client claims.
5. **Conflicting categories.** §6 says blocked where the rule profile forbids. AC-038 covers doubles duplicates only.
6. **Exceptions.** No AC requires a reason, an audit event, and that the decider is not the entrant.
7. **Idempotency with a changed payload.** AC-158 covers a repeated request. A repeated key with a different payload is not covered (compare REQ-005 AC-093).
8. **Ownership and isolation.** §8 says players act only on their own entries and organizers only on their own event. No AC.
9. **Partner invitation.** No AC for the invitation token (single use, expiry, no account enumeration) or for the partner's consent to share profile data. This overlaps REQ-001 gap 2 and REQ-002 gap 4.
10. **Age gate.** REQ-008 AC-148 blocks public profile and matching for under-age users. Nothing blocks tournament entry (ADR-011). Decide whether entry is gated.
11. **Audit.** AC-157 covers eligibility changes after acceptance. Other eligibility decisions, exceptions and withdrawals are not on REQ-021's audited list (REQ-021 C5) and have no AC.

I did not write these ACs. Gaps 2, 4, 5, 6, 7, 8, 11 can be drafted after C1 and C7 are answered. Gaps 1 and 3 need C1 and DR-37. Gaps 9 and 10 need DR-04 and DR-34.

## 4. Smaller points
- **Telemetry** is fine; keep names out of it.
- **Priority.** Decide DR-37 together with DR-36 and DR-35 before building REQ-010 to REQ-014.

## 4a. Step 1 applied (2026-12-02)
- Wording: header adds BR-015 and marks ADR-008, 009 and 011 Open; §5 status list now has `expired` and `awaiting_partner` (C2, proposed).
- Gaps 4, 7, 8, 11: added proposed T1-AC-307 to 310 (missing eligibility data, idempotency with a changed payload, ownership, audit).
- Not done: gaps 1, 2, 3, 5, 6, 9, 10 (wait for C1, C7, DR-37, DR-04, DR-34) and C1, C3 to C10 decisions.

## 5. Recommendation
Do not approve REQ-011 yet.
1. **Now (wording):** add `expired` and an incomplete state (C2), correct the header (ADR status) and the BR links in §1.
2. **Decisions:** C1 (Architecture), C3, C5, C7 (DR-37, DR-36), C4 (Finance), C6 (Legal), C8, C9, C10.
3. **After those:** draft the ACs in gaps 1 to 8 and 11, then gaps 9 and 10.
