# Review of T1-REQ-002 Organization & Venue (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review.
**Reviewed against:** `T1-REQ-002-ORGANIZATION-VENUE.md`, BR-001, BR-002, BR-018, `AUTHORIZATION_MATRIX.md` §5 and §8, `TRACEABILITY_MATRIX.md`, `DECISION_REGISTER.md` (DR-12, DR-17, DR-23, DR-26, DR-56), `ADR-0002-OPEN-DECISIONS.md`.
**Method:** read every section and AC and compared them with the cited rules. I did not check §7 against `DATABASE_DESIGN.md`.

## 1. Mapping check
The matrix lists REQ-002 under BR-001 and BR-002 (ACs 006–008, 081, 082) and the proposed mapping covers 083 (BR-001), 084 (BR-001, BR-017) and 085 (REQ-only). The header also cites BR-018, but no REQ-002 AC tests fee or commission display, and the matrix BR-018 row does not list REQ-002. Either drop BR-018 from the header ("display only here") or add an AC. Recommendation: drop it from the header and keep it in REQ-004, 006, 007, 022.

## 2. Contradictions (stop condition: report, do not choose)
| # | Conflict | Sources | Needed from |
|---|---|---|---|
| C1 | Who can suspend a venue. §5 says "platform or owner suspends". §8 says only platform operations suspend and the owner may unpublish. The authorization matrix §5 gives suspend to platform roles only. | REQ-002 §5 vs §8; AUTHORIZATION_MATRIX §5 | Product |
| C2 | What AC-006 says versus the flow. AC-006 says "saved as draft/pending review". §5 and the transition table say a venue is `draft` until submitted and becomes `pending_review` only on submit. | AC-006 vs §5 table | Requirement editor (wording; pick `draft`) |
| C3 | Separation of duties. AC-083 and §8 cover only the owner approving their own venue. The authorization matrix §8 rule 2 also bars an admin linked to the organization. | AC-083, §8 vs AUTHORIZATION_MATRIX §8 | Requirement editor |
| C4 | Re-review effect. The table sends `published` to `pending_review` and only `approved` to `published`, so a re-review takes a venue off the market by default. That is the open question OD-7 (DR-56), so the table already answers it implicitly. | §5 table vs OD-7 | Product (DR-56) |

## 3. Gaps in acceptance criteria
1. **Re-review (DR-12 decided).** Changing legal name, address, timezone or ownership must trigger re-review. No AC tests it, and it is a decided rule.
2. **Transition table.** §12 lists "status-transition table (valid and invalid transitions)" but no AC states that an unlisted transition is rejected.
3. **Holds by status.** AC-081 names only `suspended` and `unpublished`. Holds must also fail for `draft`, `pending_review`, `approved`, `rejected` and `archived` (BR-002: only active, approved, published inventory is bookable).
4. **Invitation expiry and replay.** §6 and §12 describe them. AC-084 covers audit and revocation only. This overlaps REQ-001 gap 2 and depends on DR-04.
5. **Duplicate organization.** §6 says it is flagged for the reviewer and not merged. No AC.
6. **Concurrent edits.** §12 lists an ETag or version conflict test. No AC defines it.
7. **Documents.** AC-085 covers scan failure. Nothing covers retention, access control or deletion of KYC documents (they are sensitive; REQ-021, DR-21, DR-23).
8. **Zero courts.** §5 says a venue is discoverable only with at least one bookable court, and AC-007 says only active and approved inventory is discoverable. §12 tests "publish with zero active courts", but no AC says what happens (publish allowed but not discoverable, or publish blocked).

I did not write these ACs. Gaps 1, 2, 3, 5, 6 and 8 can be drafted now. Gaps 4 and 7 wait for DR-04 and DR-21/DR-23.

## 4. Smaller points
- **Cited decisions.** ADR-005 and ADR-006 are listed under Decisions, but both are `Open` in `ADR-0002`. Say "pending" in the header.
- **Create organization.** §8 says any verified user becomes owner. The gate status notes `organizations` has no INSERT path yet (DR-04). Item 2 of Phase 1 cannot be completed end to end until DR-04 is decided.
- **Archival.** The table forbids archiving a `suspended` venue. Confirm that is intended; a suspended venue that is closed for good would need an unsuspend step first.
- **Withdrawal.** There is no `pending_review` to `draft` transition, so an owner cannot withdraw a submission. Confirm.
- **OD-5 and OD-6.** Both map to DR-26 (open). AC-082 depends on OD-5.

## 4a. Step 1 applied (2026-12-02)
- C2: AC-006 reworded (`draft` until submit). C3: AC-083 now includes platform users linked to the organization. BR-018 removed from the header. ADR-005 and ADR-006 marked as still Open.
- Gaps 1, 2, 3, 5, 6: added proposed T1-AC-224 (re-review), 225 (invalid transitions), 226 (holds by status), 227 (duplicate organization), 228 (stale version). The matrix now lists them (228 ACs in total).
- Not done: C1, C4, gap 8, §4 confirmations (need Product); gaps 4 and 7, OD-2, OD-4, OD-5 (need DR-04, DR-21, DR-23, DR-17, DR-26).

## 5. Recommendation
Do not approve REQ-002 yet.
1. **Now (wording, no decision needed):** fix C2 and C3, drop BR-018 from the header, mark ADR-005 and ADR-006 as pending, and draft ACs for gaps 1, 2, 3, 5, 6.
2. **Product decisions needed:** C1, C4 (DR-56), gap 8, and the two confirmations in §4.
3. **After DR-04, DR-21, DR-23, DR-26, DR-17:** gaps 4 and 7, OD-4, OD-5 and OD-2.
