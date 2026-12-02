# Review of T1-REQ-019 Analytics & Reporting (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner, Finance and Security approve it and the names are recorded. No requirement text was changed in this review. REQ-019 is P1 and outside the Phase 1 gate. Metric definitions, freshness targets and tax or accounting treatment of reports belong to Product and Finance (DR-41, DR-14); this review does not invent any.
**Reviewed against:** `T1-REQ-019-ANALYTICS-REPORTING.md`, BR-018, BR-017, BR-001, BR-006, BR-015, `AUTHORIZATION_MATRIX.md` (reports row and `reports.view`/`finance.view`), `DATA_CLASSIFICATION.md`, `SYSTEM_ARCHITECTURE.md` and `DATABASE_DESIGN.md` (read models), `TRACEABILITY_MATRIX.md` (§2, §3, §10.1), `DECISION_REGISTER.md` (DR-14, DR-41, DR-52), and the reviews of REQ-005, 007, 021 and 022.
**Method:** read every section and AC and compared them with BR-018, the ledger and settlement design in REQ-007 and the read-model rules in the architecture documents. I did not read REQ-020 or later.

## 1. Mapping check
The matrix maps ACs 058–060 to no BR in §2 (BR-018 covers payout statements). Proposed in §10.1: 58, 180 → BR-018; 181, 183 → REQ-only; 182 → BR-017; 184 → BR-001. Changes to propose:
- **AC-059 and AC-060**: AC-059 (tenant scope) → BR-001; AC-060 (export audit) → BR-017. Neither is mapped in §2.
- **AC-058** (revenue report): BR-018 lists "gross, discounts, fees, refunds, chargebacks and net payable" for payout statements, not for a revenue report; the report is broader. BR-006 (ledger) is the source rule. Say which part of BR-018 applies.
- **AC-180** (reconcile with settlement and ledger): add BR-006. REQ-007 owns the reconciliation run; REQ-019 should cite it instead of defining a second variance rule.
- **AC-182** (export link expiry and access): add BR-001.
- **AC-183** (read-model rebuild equality) and **AC-181** (definition version and time): REQ-only; they follow the architecture rule that read models are rebuildable.
- Header cites ADR-005 (data region) and ADR-013. ADR-005 is `Open`; no AC uses it. Say which AC depends on region (for example where exports are stored).

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **A report versus the books.** §5 says financial totals are compared with ledger and settlement and the variance "surfaced". AC-180 says totals reconcile "exactly or the variance is displayed and reported". Who receives the report of a variance, what threshold raises an alert, and whether a venue is shown an internal variance are not stated. REQ-007 has its own reconciliation exceptions. | §5, AC-180, REQ-007 | Finance + Architecture |
| C2 | **Two sources for the same number.** A venue revenue report (AC-058) and a payout statement (BR-018, AC-180) both show net amounts. The statement is a settlement artefact (REQ-007); the report is a read model. If they differ for an unsettled period, which is authoritative, and does the report label the period as settled or provisional? | §3, AC-058, AC-180 | Finance |
| C3 | **Class C2 versus finance data.** §7 says reports for non-finance roles contain no data above C2, finance exports are C3. Revenue, refunds and chargebacks are financial (C3 by DATA_CLASSIFICATION). A venue manager with only `reports.view` therefore sees which figures? Which report fields are C2 is not defined. | §7, §8, DATA_CLASSIFICATION | Security + Product |
| C4 | **Permission names.** The matrix marks `reports.view` and `finance.view` as `[PROPOSED from REQ-019]` and gives the same cell for both. Whether a report that shows revenue needs `finance.view`, and whether `reports.view` alone shows utilisation only, is not decided. Export permission is "explicit" but has no name. | §8, AUTHORIZATION_MATRIX | Security |
| C5 | **Platform access by elevation.** §8 says platform staff reach tenant-level data only through elevation. REQ-022 owns elevation; the report path must carry the elevation record, and whether an elevated run is visible to the venue is not stated. | §8, REQ-022 | Security + Operations |
| C6 | **Individual-level data.** §3 excludes "individual-level behavioural profiling", but the booking funnel, retention and returning-player metrics (OD-1) need per-user sequences. Whether they use pseudonymous ids and for how long is not stated; consent for product analytics is "where required" (DATA_CLASSIFICATION). | §3, OD-1, DATA_CLASSIFICATION | Product + Legal ⚖ |
| C7 | **Small counts.** §6 says counts under a threshold are suppressed or aggregated for platform analytics. Venue-level reports can also identify a person (a court with one booking per day) and are not covered. OD-3 asks only about platform analytics. | §6, OD-3 | Product + Legal |
| C8 | **Freshness versus consistency.** OD-2 asks near-real-time or daily. §6 says never show stale data as current, but AC-181 only states a data-as-of time. A dashboard tile refreshed every few minutes and a daily report can show different totals for the same day; which is correct is not said. | §5, §6, AC-181, OD-2 | Product + Architecture |
| C9 | **Metric versions.** §6 keeps the definition with which a historical report was generated. A rebuilt read model (AC-183) uses the current definition unless the old one is kept. Whether old report runs are regenerated, or only the stored output is shown, is not stated. | §6, AC-181, AC-183 | Architecture |
| C10 | **Timezone for platform reports.** BR-018 and §9 use the venue's timezone for venue-facing periods. A platform report across venues needs one timezone, and an organization with venues in different zones needs a rule. | §9, §5 | Product |
| C11 | **Retention of exports and report runs.** BR-017 says retention applies to report artefacts, OD-4 leaves it open. `report_runs` store filters and actor (audit-like). Whether they are append-only is not stated, and exports are C2 or C3 files with an expiring link. | §7, OD-4, BR-017 | Legal + Security |
| C12 | **A separate analytics store.** OD-5 defers it. §7 assumes read models inside PostgreSQL; the architecture lists `analytics` as its own module. Heavy reports can compete with booking writes (DR-52 performance targets). | §7, OD-5 | Architecture |
| C13 | **Event names.** `report.generated` and `export.created|expired` are not in REQ-017's catalogue and have no recipient, since reports are not user-facing notifications. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C14 | **Decisions cited.** ADR-005 is `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Each report's content.** AC-058 covers the revenue report. Utilisation, cancellation and no-show rates, funnel and payout statements (listed in §3) have no AC for their fields or their definitions.
2. **Period boundaries.** §12 lists timezone-boundary periods. No AC for a booking at midnight, a DST-like shift, or a period that crosses venue timezones.
3. **Money.** No AC says amounts are integer minor units with a currency, and rounding and refunds use the REQ-006 and REQ-007 rules.
4. **Refunds and chargebacks after the period.** No AC says how a refund in a later month appears in an earlier closed period (prior-period adjustment).
5. **Incomplete data.** §6 says a report with missing source data is flagged. No AC.
6. **Read-model lag.** §6 says warn on lag or failure. No AC for the warning, the threshold, or for a failure returning an error instead of an empty report.
7. **Export limits.** §6 says large exports queue or are rejected. No AC for size, concurrency, or a duplicate export request.
8. **Export access.** AC-182 covers expiry and denial. No AC for who may create an export, that the file has no data above the requester's class, or that revoking a role invalidates open links.
9. **Isolation.** AC-184 covers the query. No AC for platform roles (elevation), for a staff member with a narrower function (§8), or for an organizer's event reports across tenants.
10. **Audit.** AC-060 records filters, generation time and actor of exports. No AC records the same for on-screen reports of C3 data, or for elevated runs (REQ-021 C5).
11. **Suppression (OD-3).** §6 describes small counts. No AC.
12. **Reconciliation.** AC-180 covers a settled period. No AC for an unsettled period, for a threshold alert, or for a variance caused by a refund in flight.
13. **Definition catalogue.** `GET /reports/definitions` exists. No AC says every tile links to its definition (§5) or that a changed definition creates a new version (§6).
14. **Performance.** Telemetry lists report latency. No target or AC (DR-52, G-15).
15. **Accessibility.** No AC for charts, exports in a screen-reader-friendly form, or for a non-colour-only encoding (G-14).
16. **AI.** No AC says an AI tool querying reports sees only what the user could and exports nothing without the export permission (BR-016, REQ-020).

I did not write these ACs. Gaps 2 to 10, 12, 13 and 16 can be drafted now. Gap 1 waits for OD-1 (the catalogue), gap 11 for OD-3, gap 14 for DR-52 and gap 15 for the UX decision.

## 4. Smaller points
- **Phase.** The venue revenue report needs the ledger and settlement from Phase 1 item 9; the platform KPI reports can wait. Decide OD-1 and DR-41 only after the booking and payment states are frozen.
- **Telemetry.** Fine. Do not let telemetry carry report content or filters that identify a player.
- **Region.** Exports stored with a signed link depend on ADR-005; decide before enabling production exports.

## 4a. Step 1 applied (2026-12-02)
- Wording: header adds BR-006 and marks ADR-005 Open.
- Gaps 2 to 10, 13, 16: added proposed T1-AC-334 to 344 (period boundaries, money, prior-period adjustments, incomplete data, read-model lag, export limits and access, isolation, audit, definitions, AI limit).
- Not done: gaps 1, 11, 12, 14, 15 (OD-1, OD-3, C2, DR-52, UX) and C1 to C12 decisions, including the export permission name.

## 5. Recommendation
Do not approve REQ-019 yet.
1. **Now (wording):** add BR-001, BR-006 and BR-017 to the mapped ACs in §1, state which part of BR-018 AC-058 uses, mark ADR-005 as Open, and name the permission for exports.
2. **Decisions:** C1, C2, C9 (Finance and Architecture), C3, C4, C5, C11 (Security), C6, C7 (Product and Legal), C8, C10, C12 (Product and Architecture), C13 (owners).
3. **Draft ACs now:** gaps 2 to 10, 12, 13 and 16; the rest after the decisions.
