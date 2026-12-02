# Review of T1-REQ-004 Discovery & Search (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review.
**Reviewed against:** `T1-REQ-004-DISCOVERY-SEARCH.md`, BR-002, BR-003, BR-004, BR-005, BR-018, `ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`, `ADR-0002-OPEN-DECISIONS.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1), `DECISION_REGISTER.md` (DR-19, DR-20, DR-21), REQ-002 and REQ-003 reviews.
**Method:** read every section and AC and compared them with the cited rules. I did not check §7 against `DATABASE_DESIGN.md` or the p95 target against Master Spec §11.
**Correction:** in the previous turn I called REQ-004 a P1 requirement. It is P0 (header and the Phase 1 gate list REQ-001–007), so it belongs in the P0 review.

## 1. Mapping check
The matrix lists REQ-004 under BR-002, BR-003 and BR-018 for ACs 012–014, 125. The proposal in §10.1 maps 123 → BR-002, 124 → BR-003 and 126–128 → REQ-only. Two corrections to propose:
- **AC-124** (slot taken between result and selection) describes a failing hold. Link BR-003 (availability is advisory) **and** BR-004 (hold creation is atomic). The matrix already flags this as a reviewer question; BR-003 and BR-004 is the answer I recommend.
- **AC-125** (price basis) links BR-003 and BR-018 in the matrix; the header also lists BR-005 (indicative price). Add BR-005.
BR-018 appears in the matrix for AC-014 and 125 only, so organic ranking disclosure has no AC (gap 5 below).

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Excluded statuses.** AC-013 excludes "suspended or unpublished" venues. §3 and §4 say only `published` venues with at least one active, bookable court appear, so `draft`, `pending_review`, `approved`, `rejected` and `archived` venues must be excluded too. Same pattern as REQ-002 AC-226. | AC-013, §3, §4 | Requirement editor (wording) |
| C2 | **"Never" versus freshness bound.** AC-123 says a suspended venue disappears "within the configured freshness bound" and can "never" be returned afterwards. Inside the bound it can still be returned, so "never" applies only after the bound. The bound has no value (OD-3, DR-19). | AC-123, OD-3 | Requirement editor; Product (DR-19) for the value |
| C3 | **ADR status.** The header lists ADR-012 and ADR-006 as decisions. Both are `Open` in `ADR-0002`. The read model (§7) and the geospatial approach cannot be built until ADR-012 is decided. | Header, §7 | Architecture (DR-19) |
| C4 | **Unspecified tolerance.** AC-128 says results are stable "within the documented tolerance", but no tolerance is documented. AC-012 says "all supported filters" without a list. Neither is testable as written. | AC-012, AC-128 | Requirement editor |
| C5 | **Sponsored placement may not exist.** AC-014 says "if sponsored placement exists". DR-20 recommends launching without it. The `sponsored_placements` entity and platform operations' management right are in scope in §7 and §8. | AC-014, §7, §8, OD-5 | Product (DR-20) |

## 3. Gaps in acceptance criteria
1. **Availability correctness.** Results are "availability-aware" but no AC says availability must use all blocking occupancy (holds, bookings, blackouts, buffers; ADR-014) and treat an expired hold as free. Only the stale-slot race (AC-124) is covered.
2. **Court-level eligibility.** AC-013 covers venues. A court in `maintenance`, `suspended`, `draft` or `archived`, or without valid hours or a published price rule, must not show as bookable (BR-002). No AC.
3. **Indicative price source.** Price shown must come only from published price rules and follow the DR-28 precedence. No AC says so or says what is shown when no rule applies.
4. **Invalid filters.** §6 says field errors for past dates and inverted time windows. No AC.
5. **Organic ranking disclosure (BR-018).** The AC covers sponsored labelling only. No AC says organic ranking inputs are disclosed or that identical inputs rank deterministically (§12).
6. **Thai and English search.** §3 puts Thai and English content in scope and §12 tests Thai normalisation. No AC.
7. **No-results behaviour.** §6 says relaxed suggestions never invent availability. No AC.
8. **Response shape.** §6 says responses avoid tenant internals and §8 says no private data of other tenants. No AC.
9. **Degraded mode.** §6 allows a database fallback or an explicit error when the index is down. No AC, other than AC-123's freshness bound.
10. **Performance.** The test list gives a p95 target of 800 ms (Master Spec §11), but there is no AC and no assertable target (DR-52, `DR-52-K6-LOAD-TEST-DRAFT.md`).

I did not write these ACs. Gaps 1, 2, 3, 4, 5, 8 and 9 can be drafted now. Gap 6 needs a Thai search decision (not in the register), gap 7 is wording that can be drafted, and gap 10 waits for DR-52.

## 4. Smaller points
- **Owner diagnostics (§8).** "Owners see their own listings' diagnostics" has no flow, API or AC. Either specify it or drop it from the first release.
- **Query logging (OD-7).** The telemetry section stores query text and location precision "per privacy policy". That policy does not exist (DR-21). Until it does, store no raw query or precise location.
- **§4 precondition.** "Published and approved" is redundant; `published` follows `approved`.
- **Location privacy.** "Location permission denied" is handled; what location precision is sent to the server is not stated.

## 4a. Step 1 applied (2026-12-02)
- Wording: header marks ADR-012 and ADR-006 as Open (C3); AC-012 lists the supported filters; AC-013 covers every status other than `published` and a venue with no bookable court (C1); AC-123 says "not returned after the bound" (C2); AC-128 points to a tolerance to be documented (C4).
- BR links: AC-124 now maps to BR-003 and BR-004 (matrix §10.1).
- Gaps 1, 2, 3, 4, 5, 7, 8, 9: added proposed T1-AC-235 to 242 (availability, court eligibility, price source, invalid filters, ranking, no-results, response shape, degraded mode).
- Not done: C5 (DR-20), gap 6 (Thai search), gap 10 (DR-52), owner diagnostics scope, OD-7 (DR-21), OD-1 to OD-3 and OD-6 (DR-19).

## 5. Recommendation
Do not approve REQ-004 yet.
1. **Now (wording):** fix C1, C2, C4, update the BR links in §1, correct the header (C3).
2. **Draft ACs now:** gaps 1, 2, 3, 4, 5, 7, 8, 9.
3. **Product decisions:** C5 and DR-20, DR-19 (ADR-012, ADR-006, freshness bound, date range), Thai search approach (gap 6), owner diagnostics scope.
4. **After DR-52 and DR-21:** gap 10 and OD-7.
