# T1-REQ-019-ANALYTICS-REPORTING

**Domain:** Analytics & Reporting  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-018 (payout statement), BR-017 (exports, retention), BR-001  
**Decisions:** ADR-005 (data region), ADR-013; data classes in `docs/SECURITY/DATA_CLASSIFICATION.md`

## 1. Purpose
Give venue owners and platform staff accurate, tenant-scoped operational and financial reports and dashboards, derived from authoritative data, with exports that are controlled and audited.

## 2. Actors
Venue owner, manager and staff with `reports.view` or `finance.view`; organizer (event reports); platform operations and finance (marketplace reports); system (read-model builders).

## 3. Scope
**In:** venue revenue report (gross, discounts, fees, refunds, chargebacks, net); utilisation by venue, court and daypart; cancellation and no-show rates; booking funnel; payout/settlement statements (data source REQ-007); platform KPIs from Master Spec §12; scheduled and on-demand exports; data freshness display.  
**Out:** ad hoc BI tooling, machine-learning forecasting, individual-level behavioural profiling.

## 4. Preconditions
Source data from authoritative modules (bookings, ledger, settlement). Metric definitions approved and versioned. Reports use read models rebuildable from source tables (architecture §9).

## 5. Main flows
**Generate report:** user selects report, period and filters (timezone explicit) → server authorises scope → query runs against a tenant-scoped read model → result returned with generation time and data-as-of time (T1-AC-058).  
**Export:** request → async job (size limits) → file created with signed, expiring link → filters, actor and generation time recorded (T1-AC-060).  
**Dashboards:** owner overview and platform KPIs refresh on a defined cadence; each tile links to its definition.  
**Reconciliation:** financial totals are compared with ledger and settlement balances; differences are surfaced as a variance metric, not hidden.

## 6. Alternate and failure flows
- Read model lag or failure: show data-as-of time and warning; never present stale data as current.
- Request outside tenant scope: denied (T1-AC-059).
- Very large export: queued or rejected with limit message.
- Metric definition changes: new version; historical reports keep the definition they were generated with.
- Missing source data for a period: report flagged incomplete.
- Small groups in platform-level analytics: counts below a threshold are suppressed or aggregated **[OD-3]**.

## 7. Data entities
Read models derived from `bookings`, `ledger_*`, `settlements`, `refunds`, `court_occupancy`: **[PROPOSED]** `report_definitions` (key, version, SQL/spec, owner), `report_runs` (actor, filters, generated_at, data_as_of), `report_exports` (asset, expires_at), `daily_venue_metrics`, `daily_platform_metrics`. Reports contain no data above class C2 for non-finance roles; finance exports are C3 and role-restricted.

## 8. Permissions
Owners and managers: reports for their organization. Staff: only reports their functions allow. Platform finance and operations: platform reports; tenant-level access only through elevation. Exports require explicit permission and are audited. Cross-tenant reads denied at the query layer and by RLS (ADR-013).

## 9. Business rules
BR-018: venue payout statements explain gross amount, discounts, fees, refunds, chargebacks and net payable. BR-017: exports and access are audited; retention applies to report artefacts. Reports use venue timezone for venue-facing periods and state it.

## 10. API and events
`GET /organizations/{id}/reports/{key}`, `POST /organizations/{id}/exports`, `GET /exports/{id}`, `GET /admin/reports/{key}`, `GET /reports/definitions`.  
Events: `report.generated`, `export.created|expired`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-058
Given a venue owner requests a revenue report, when the report is generated, then it includes gross, discounts, fees, refunds, chargebacks and net figures with clear period/timezone.

### T1-AC-059
Given a user requests analytics, when tenant scope is evaluated, then only authorized data is included.

### T1-AC-060
Given report data is exported, when export completes, then filters, generation time and requesting actor are recorded.

New:

### T1-AC-180
Given a revenue report covers a settled period, when its net total is compared with the settlement statement and ledger balances, then the totals reconcile exactly or the variance is displayed and reported.

### T1-AC-181
Given a report is displayed, when it is shown, then it states the metric definition version, the period and timezone, and the data-as-of time.

### T1-AC-182
Given an export link is created, when it is used after expiry or by a user without access, then the download is denied.

### T1-AC-183
Given a read model is rebuilt from source tables, when the same period is queried, then the figures equal those before the rebuild.

### T1-AC-184
Given a report or dashboard query runs for a user, when it executes, then tenant scoping is applied in the query itself (and checked by RLS), not by filtering results afterwards.

## 12. Test cases
Revenue report vs ledger fixtures with refunds, chargebacks and discounts; timezone boundary periods; tenant-scope tests across every report; export audit and expiry; read-model rebuild equivalence; metric-version retention; large-export limits; small-cohort suppression.

## 13. Telemetry
Report latency, export volume and failures, read-model lag, reconciliation variance (alert on mismatch), most-used reports.

## 14. Dependencies
REQ-005, REQ-007, REQ-021, REQ-022; ADR-013; Master Spec §12 metric list.

## 15. Open decisions
- OD-1 Final metric catalogue and definitions (conversion, utilisation, retention).
- OD-2 Report freshness targets (near-real-time vs daily).
- OD-3 Small-count suppression threshold for platform analytics.
- OD-4 Export formats and retention of generated files.
- OD-5 Whether a separate analytics store is needed after launch (measure first).
