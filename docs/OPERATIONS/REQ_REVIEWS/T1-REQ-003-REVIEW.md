# Review of T1-REQ-003 Court Inventory (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review.
**Reviewed against:** `T1-REQ-003-COURT-INVENTORY.md`, BR-002, BR-003, BR-004 (blocking states), BR-007, `ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`, `AUTHORIZATION_MATRIX.md` §5 and §6, `TRACEABILITY_MATRIX.md`, `DECISION_REGISTER.md` (DR-02, DR-17, DR-26, DR-27).
**Method:** read every section and AC and compared them with the cited rules and ADR-014. I did not check §7 against `DATABASE_DESIGN.md` or read the whole of ADR-014 beyond its blackout, hold and conflict points.

## 1. Mapping check
ACs 009–011 and 086–090 are mapped to BR-002 (BR-003 rows list other REQ-003 links by requirement only). The header also cites BR-007 (venue-cancellation path) but no REQ-003 AC tests it, and the path itself is undefined (OD-1, DR-17). Either keep BR-007 and accept that it has no test until DR-17, or move that clause to REQ-005 / REQ-006. Nothing to fix in the matrix now.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Blocking states.** The maintenance flow checks overlap with `held`, `awaiting_payment` and `confirmed`. BR-004 lists four blocking states, including `checked_in`. A booking in progress would be missed by the conflict check. AC-010 also says only "confirmed bookings". | §5, AC-010, AC-088 vs BR-004 | Requirement editor (wording) |
| C2 | **Maintenance as status or interval.** AC-010 says "a court enters maintenance for an interval", which mixes the court status `maintenance` (no interval) with a blackout interval (`court_blackouts`). The requirement does not say whether the status blocks all time, or what the status adds over a blackout. | AC-010, §5 status list, §7 | Product |
| C3 | **Who sets `suspended`.** The status list has `suspended` and the transitions allow `active → suspended`, but §2 gives the platform reviewer read-only access and the authorization matrix has no "suspend court" row. | §2, §5 vs AUTHORIZATION_MATRIX §5 | Product (can fold into the REQ-002 C1 decision) |
| C4 | **Untestable ACs.** AC-010 and AC-088 point to "the approved resolution workflow", which does not exist (OD-1, OD-2, DR-17). They can only be tested up to "the booking is flagged and not modified". | AC-010, AC-088 | Product + Legal (DR-17) |
| C5 | **"Future active bookings".** AC-089 says "active"; BR-004 has no state called active. It should use the blocking states, or say which states block archival. | AC-089 vs BR-004 | Requirement editor (wording) |
| C6 | **ADR-014 is decided.** §7 says whether blackouts and bookings share one structure "is decided in ADR-014"; the ADR is Accepted (DR-02) and says they do (one occupancy structure). The text can state the decision. | §7 vs ADR-014 | Requirement editor (wording) |

## 3. Gaps in acceptance criteria
1. **Hours effective dates.** §5 and §12 describe effective-from/to and "future availability only". No AC tests that a change applies to future availability only, or that effective-date boundaries work in venue-local time.
2. **DST and invalid local times.** AC-086 says "invalid local times". It does not say whether a nonexistent time at a daylight-saving change counts. Thailand has no DST, but the rule is generic (venue timezones are IANA, REQ-002 OD-6). Decide whether to keep the generic rule or state the launch scope.
3. **Activation preconditions.** §4 and §6 require operating hours and published price rules before a court is `active`. AC-009 covers incomplete attributes only. This is the known gap G-01.
4. **Status transitions.** §12 lists a status-transition table test. No AC says that an unlisted transition is rejected. (Same pattern as REQ-002 gap 2.)
5. **Audit coverage.** AC-090 covers status and hours changes. Blackout creation, change and removal are not covered, and BR-017 requires audit for privileged venue actions.
6. **Blackout changes.** There is no flow for shortening, deleting or extending a blackout, and no AC. Deleting must free only intervals nothing else occupies (ADR-014 sub-range model).
7. **Function-level permissions.** §8 says staff may only use granted functions (for example `blackouts.manage`, `hours.manage`). AC-008 in REQ-002 covers visibility only. No AC tests that staff without the function cannot create a blackout or change hours, or that only owner and manager can archive.
8. **Venue suspended.** §6 says all courts are unbookable when the venue is suspended. REQ-002 AC-081 and the proposed AC-226 cover holds; no change needed here, but cite them.

I did not write these ACs. Gaps 1, 3, 4, 5, 6, 7 can be drafted now. Gap 2 needs a scope decision (DR-26).

## 4. Smaller points
- **Overnight windows (OD-3, DR-26).** Hours validation (AC-086) rejects "inverted" windows. If overnight windows are allowed later, that rule changes. Decide before the schema is built.
- **Shared courts (OD-5, DR-27).** The assumption "no" for launch is reasonable but is not in the requirement as a rule. Add a line to Out of scope when DR-27 is decided.
- **Catalogue values (OD-4, DR-27).** AC-009 needs a list of valid surfaces and lighting values to be testable.
- **Telemetry.** Fine. Add blackout removals if gap 6 is accepted.

## 4a. Step 1 applied (2026-12-02)
- C1: the maintenance flow and AC-010, 088 now use the blocking states of BR-004 (including `checked_in`). C5: AC-089 uses blocking states. C6: §7 states the ADR-014 decision. AC-010 also says that until the workflow is approved, affected bookings are flagged and not modified (partial answer to C4).
- Gaps 1, 3, 4, 5, 6, 7: added proposed T1-AC-229 (hours effective dates), 230 (activation preconditions), 231 (invalid transitions), 232 (blackout audit), 233 (blackout shortening or removal), 234 (function-level permissions). The matrix lists them (234 ACs in total).
- Not done: C2, C3, gap 2 (DR-26), DR-27, C4 and OD-1, OD-2 (DR-17).

## 5. Recommendation
Do not approve REQ-003 yet.
1. **Now (wording):** fix C1, C5, C6.
2. **Draft ACs now:** gaps 1, 3, 4, 5, 6, 7.
3. **Product decisions:** C2, C3, DR-26 (gap 2 and OD-3), DR-27.
4. **After DR-17:** C4, OD-1, OD-2, and then tests for the resolution workflow.
