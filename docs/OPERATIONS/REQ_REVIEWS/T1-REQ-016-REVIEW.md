# Review of T1-REQ-016 Coaching & Lessons (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner, Finance and Legal approve it and the names are recorded. No requirement text was changed in this review. REQ-016 is P2 and outside the Phase 1 gate. The coach relationship (employee, contractor, payee), tax, liability, verification claims and safeguarding of minors are legal and finance questions (DR-45, ADR-002, ADR-011); this review gives no advice on them.
**Reviewed against:** `T1-REQ-016-COACHING-LESSONS.md`, BR-004, BR-005, BR-006, BR-007, BR-009, BR-015, BR-017, BR-018, `AUTHORIZATION_MATRIX.md`, `DATA_CLASSIFICATION.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-06, G-08), `DECISION_REGISTER.md` (DR-13, DR-14, DR-44, DR-45), and the reviews of REQ-003, 005, 006, 007, 008 and 015.
**Method:** read every section and AC and compared them with the booking, hold and payment findings and the minors rules. I did not read REQ-017 onward again; those points are cross-references only.

## 1. Mapping check
The matrix maps ACs 051–052 to no business rule in §2. The matrix has no coaching BR (`BUSINESS_RULES.md` lists "Coaching and lessons rules (DR-45)" as missing), so REQ-016 reuses BR-004 to BR-009 by analogy. Proposed in §10.1 for 203–207 can be confirmed only partly. Changes to propose:
- **No BR of its own.** AC-051 and AC-203 apply BR-004 (atomic hold) and BR-002/BR-003 (court and time). AC-052 and AC-202-style outcomes apply BR-006 and BR-007. Record that coaching has no BR yet and that DR-45 will add one, instead of citing five rules as if they covered it.
- **BR-009 is the wrong rule for minors.** BR-009 is player profiles and matching. Its junior items are blocked on ADR-011; the data class for minors is in DATA_CLASSIFICATION (C3). The header says "BR-009 (minors)". Cite BR-009 and DATA_CLASSIFICATION, or move the point to the missing minors rule.
- **AC-205** (settlement shares equal split terms): add BR-006, BR-017 and BR-018 (fees); also REQ-007 AC on ledger balance.
- **AC-052** (coach payment and refund consistent): add BR-006 and BR-007; it depends on the cancellation policy snapshot (REQ-006).
- **AC-206** (no verified label without verification): REQ-only; related to REQ-002's rule for venue claims and BR-014 (no misleading content).
- **AC-207** (block minors): add BR-009 and BR-017.
- Add BR-015 for notifications of coach cancellation, and BR-001 for tenant isolation (gap 10). BR-007 is cited for "coach-initiated path"; BR-007 and G-06 cover the venue-initiated path, and the refund policy for it is open (DR-17).
ADR-002, ADR-011 are `Open`; ADR-014 is accepted but its coach-occupancy extension is only proposed.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Who is the payee.** OD-1 allows employee, contractor or both. §5 produces settlement lines for coach, venue and platform from "versioned terms", which assumes the coach is a separate payee. For an employee the venue is the only payee and AC-205 shares do not apply. The payment, tax and liability model changes with the answer. | §3, §5, OD-1, DR-13, DR-45 | Product + Finance + Legal ⚖ |
| C2 | **One booking or two.** §7 says lesson bookings "reuse the booking and order flow" and reference a court booking. It is not said whether the court booking is a normal `bookings` row (paid by the player, subject to REQ-005 states) or a derived hold of the lesson; and whether the lesson price includes the court price or adds it. The quote's lines, who is charged the court fee and cancellation per part are not stated. | §5, §7, REQ-005, REQ-006 | Architecture + Product |
| C3 | **Coach availability has two sources.** Coach windows are weekly exceptions in the coach's timezone (§5). The court uses the venue timezone (BR-003). A coach who works at two venues, or is both employee and independent, can be double-booked across `coach_occupancy` unless the constraint is per coach and not per venue. Not stated. | §5, BR-003 | Architecture |
| C4 | **`coach_occupancy` and ADR-014.** ADR-014's exclusion constraint covers courts. A coach table is an extension in the proposed state. A lesson needs two occupancy rows to be created atomically (AC-203), including when one is a tournament block or a consumer hold; the order of locking and what is returned are not stated. | §5, ADR-014 | Architecture |
| C5 | **Group lesson confirmation.** §5 says a group lesson "confirms at minimum enrolment or per policy" (OD-3). Payment is taken at enrolment, so a lesson that never reaches the minimum must refund everyone, and the court hold's lifetime is not stated. Meanwhile AC-204 covers only the capacity maximum. | §5, OD-3, AC-204 | Product |
| C6 | **Coach cancellation.** §6 refunds the player in full "unless policy states otherwise". BR-007's venue-initiated path is still open (G-06, DR-17). Replacement coach, penalty and who pays the processing fee are OD-4. | §6, OD-4, G-06 | Product + Finance |
| C7 | **Court maintenance versus lesson.** §6 refers to the REQ-003 conflict workflow. That workflow resolves court bookings; a lesson also has a coach who may be unavailable on the new slot. Which of the two the player must accept, and the refund split with the coach, is not stated. | §6, REQ-003 | Product |
| C8 | **Verification levels versus the claim.** AC-206 forbids "verified" or "certified" labels without verification. OD-2 leaves the levels open. Nothing says what a displayed profile may say (for example "ITF-certified") or who checks a certificate. | AC-206, OD-2 | Product + Legal ⚖ |
| C9 | **Minors.** AC-207 blocks lessons for minors. §2 lists a guardian as a buyer and §6 says the same block applies. A guardian booking for a child is also blocked, but the guardian flow and its roles do not exist (ADR-011, AUTHORIZATION_MATRIX). Also unclear: what "approved age threshold" means before ADR-011 and who records a participant's age. | §2, §6, AC-207, ADR-011 | Legal ⚖ + Product |
| C10 | **Coach data visibility.** §8 says the coach sees attendee names "only as needed". REQ-008 profile visibility and ADR-011 apply. Which fields a coach sees, and for how long after the lesson, are not stated. | §8, REQ-008 | Product + Legal |
| C11 | **Coach is also a user.** A coach can be a player in the same venue, or can book their own lesson slot. Not addressed. Also whether a coach can approve their own venue link (§8 says the venue manager approves). | §8 | Requirement editor |
| C12 | **Attendance and completion.** §5 records attendance. Who confirms completion (coach, venue, player), what happens when they disagree, and when settlement may be released are not stated (compare REQ-005 no-show). | §5 | Product |
| C13 | **Event names.** REQ-017's catalogue lists `lesson.cancelled`. REQ-016 also emits `lesson.held|confirmed|completed` and `coach.verified`, which are not in the catalogue and have no recipients. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C14 | **Decisions cited.** ADR-002 and ADR-011 are `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Atomicity beyond the hold.** AC-203 covers hold time. No AC for payment: a lesson is confirmed only after verified payment, a late payment after the hold expired follows the booking pattern (REQ-005 AC-092, REQ-007 AC-137), and neither resource stays held after expiry.
2. **Idempotency.** No AC says a repeated lesson booking or cancel request is idempotent (REQ-005 AC-093 pattern).
3. **Availability changes.** No AC says a coach who removes a window cannot break confirmed lessons, or what happens to them.
4. **Timezones.** §12 lists coach availability across timezones. No AC (including DST).
5. **Cancellation outcomes.** AC-052 states the principle. No AC covers each party: player cancels, coach cancels, venue cancels, no-show by either side (§6 says "per policy with audit").
6. **Split arithmetic.** AC-205 requires shares to sum. No AC for rounding and remainder owner (REQ-006 and REQ-007 rounding decision), for a partial refund, or for a chargeback after settlement.
7. **Group lessons.** AC-204 covers the maximum. No AC for minimum enrolment, cancellation for lack of takers, or a waitlist.
8. **Verification.** AC-206 covers the label. No AC for the transition (verified, expired, revoked), or for a revoked coach's future lessons.
9. **Minors.** AC-207 blocks. No AC for what is shown to the player (a clear reason), that no minor's data is stored during the failed attempt, or that no bypass exists through a guardian account.
10. **Isolation.** §8 and §12 mention cross-tenant coach data. No AC. A coach sees only their own lessons; a venue manager sees only coaches approved for their venue.
11. **Audit.** Coach approval or revocation, verification changes, settlement-term changes and lesson cancellation by staff are not on REQ-021's audited list (REQ-021 C5). No AC.
12. **Money.** Lesson prices and split terms must be integer minor units with a currency; a zero or free trial lesson is not addressed.
13. **Notifications.** No AC for notifying the player or coach of confirmation or cancellation (BR-015).
14. **Equipment.** §3 says equipment may be reserved together; no flow or AC covers it.
15. **Performance.** Telemetry lists conflict rate but no target for hold latency (DR-52).

I did not write these ACs. Gaps 1, 2, 3, 4, 8, 10, 11, 12 and 13 can be drafted now. Gaps 5, 6 and 7 wait for DR-45 and OD-3, OD-4. Gap 9 waits for ADR-011. Gaps 14 and 15 wait for a decision on equipment and DR-52.

## 4. Smaller points
- **Phase.** REQ-016 is P2. Building on `coach_occupancy` needs ADR-014 extended first; do not add coach tables before the court occupancy path is working.
- **Telemetry.** Fine. Keep coach and attendee names out of it.
- **Safeguarding.** Minors, background checks and vetting are explicitly out of scope until ADR-011; nothing in this review should be read as covering them.

## 4a. Step 1 applied (2026-12-02)
- Wording: header notes that no coaching business rule exists, rewords the BR-009 reference for minors, adds BR-015, BR-017 and BR-001, and marks ADR-002 and ADR-011 Open and coach occupancy as proposed.
- Gaps 1, 2, 3, 4, 8, 10, 11, 12, 13: added proposed T1-AC-365 to 373.
- Not done: gaps 5, 6, 7 (DR-45, OD-3, OD-4), 9 (ADR-011), 14, 15 and C1 to C13 decisions.

## 5. Recommendation
Do not approve REQ-016 yet.
1. **Now (wording):** correct the header (BR-009 for minors, ADR-002 and ADR-011 Open, note the missing coaching BR), and the BR links in §1.
2. **Decisions:** C1, C6, C8, C9 (DR-45, Finance and Legal), C2, C3, C4 (Architecture), C5, C7, C12 (Product), C10 (Product and Legal), C11 (editor), C13 (owners).
3. **Draft ACs now:** gaps 1 to 4, 8, 10 to 13; the rest after the decisions.
