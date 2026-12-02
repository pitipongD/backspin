# Review of T1-REQ-024 Reliability & Observability (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner and engineering approve it and the names are recorded. No requirement text was changed in this review. The targets (RPO 15 min, RTO 4 h, 99.9%, p95 values) are proposed objectives, not measured guarantees, and this review does not make them guarantees.
**Reviewed against:** `T1-REQ-024-RELIABILITY-OBSERVABILITY.md`, BR-006, BR-015, BR-017, AGENTS.md, `ENTERPRISE_MASTER_SPECIFICATION.md` §11, `TRACEABILITY_MATRIX.md`, `DECISION_REGISTER.md` (DR-15, DR-22), the runbook list in `docs/OPERATIONS/RUNBOOKS/`, `PHASE_1_GATE_STATUS.md`, and the earlier reviews of REQ-001 to REQ-022.
**Method:** read every section and AC, then compared the targets with Master Spec §11 and the alerts in AC-141 with the runbooks that exist. I did not read `PRODUCTION_READINESS.md`, `TEST_STRATEGY.md` or `SYSTEM_ARCHITECTURE.md`, and I did not re-run the code.

## 1. Mapping check
Proposed in §10.1: ACs 072–074, 139, 142 and 143 are REQ-only, AC-138 maps to BR-006 and BR-015, AC-141 to BR-006, and the matrix lists AC-140 under BR-006. Corrections to propose:
- **AC-141** (alerts including webhook lag and backup failure): BR-006 and BR-015 (queue lag is a notification and outbox concern).
- **AC-143** (error envelope with no stack trace, secret or internal detail): BR-017, which the header cites for log hygiene. No REQ-024 AC tests logs; AC-066 and AC-115 in REQ-021 do.
- **AC-139** is REQ-only and overlaps AC-073 (see C2).
The header's decisions: ADR-005 is `Open`, ADR-015 is `In review`, ADR-007 is accepted.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **One correlation ID cannot span the chain in AC-138.** The AC follows a booking through a payment webhook and a notification by one correlation ID. The webhook is a separate request sent by the provider, and the notification is created later by a worker. Unless the ID is stored on the booking and payment intent and re-attached by the webhook handler and worker, the three steps have different IDs. §5 says only that provider calls "record it where supported". The requirement should state what links them (a stored ID, or a second business-level ID). | AC-138, §5 | Architecture |
| C2 | **AC-073 and AC-139 overlap.** AC-073 measures and reports RPO and RTO. AC-139 compares them with targets and creates remediation. AC-139 includes AC-073. | AC-073, AC-139 | Requirement editor (keep both, say AC-139 extends AC-073) |
| C3 | **Rate limiting when Redis is down.** §6 says cache and rate-limit degradation follows "documented behaviour". No such document exists. If rate limiting fails open, the brute-force and OTP limits in REQ-001 (AC-075) stop working. AGENTS.md says no hidden fallback that weakens security. The requirement must say which limits fail closed or move to the database. | §6, REQ-001 AC-075, AGENTS.md | Security + Architecture |
| C4 | **What readiness covers.** AC-142 names the database as the critical dependency. §6 says Redis down degrades without correctness loss, and a saturated or failing-over database makes readiness fail and sheds load. The list of dependencies that fail readiness is never given, nor is whether Redis is one. | AC-142, §6 | Architecture |
| C5 | **Targets with no baseline.** The SLIs (p95 500 ms booking, p95 800 ms search, 99.9%) come from Master Spec §11, which ties them to "normal load" and an "agreed baseline load". That load model is OD-3 and is not defined, so the targets cannot be asserted. REQ-004 repeats the 800 ms figure. | §5, Master Spec §11, OD-2, OD-3 | Product + DevOps (DR-22) |
| C6 | **Runbook reference for every alert.** AC-141 requires a runbook for queue lag, reconciliation mismatch, webhook lag and backup failure. Runbook drafts exist for webhook backlog (`payments-webhook-backlog.md`), restore drill and provider outage. I found no runbook named for queue lag or reconciliation mismatch; `PRELAUNCH_RUNBOOK_LIST.md` may cover them. | AC-141 vs RUNBOOKS directory | Operations |
| C7 | **"Tenant-safe dimensions".** §7 allows tenant-safe dimensions in logs; §13 lists metrics such as schedule conflicts and booking counts. What counts as tenant-safe, and whether tenant identifiers may be metric labels (cardinality and personal-data risk), is not stated. | §7, §13 | Security + Architecture |
| C8 | **Accepted correlation IDs.** §5 says the edge "assigns or accepts" a correlation ID. Accepting a client value allows spoofing and log injection unless it is validated. No rule says it is. | §5 | Security |

## 3. Gaps in acceptance criteria
1. **Latency and availability.** No AC asserts a p95 or availability value (DR-52, `DR-52-K6-LOAD-TEST-DRAFT.md`). Blocked by C5.
2. **Backup properties.** §5 says backups are automated, encrypted and support PITR, and §8 says restore drills use synthetic or approved masked data in an isolated environment. No AC covers encryption, PITR availability, backup age, or the isolated masked restore (AC-141 covers a backup failure alert only).
3. **Telemetry outage.** §6 says services keep serving when the telemetry backend is down, with logs buffered or dropped with a counter. No AC.
4. **Database failure.** §6 says no partial writes when the database fails over or saturates. AC-140 covers external dependencies; the database is not listed. A test is described (§12 "database restart") but there is no AC.
5. **Specific degradations.** Redis down, search index down and map provider down each have a flow in §6 or §5 but no AC. AC-140 is generic.
6. **Metrics endpoint.** §10 says the metrics endpoint is restricted to the internal network. No AC.
7. **Alert catalogue.** §7 proposes alert rules under version control. No AC says alert rules are reviewed, tested with synthetic series (§12) and audited, or that grouping prevents an alert storm (OD-4).
8. **Correlation ID validation.** See C8. No AC.
9. **Load baseline.** Scope includes a capacity and load baseline. No AC (DR-52, `capacity-planning.md`).
10. **Probe responses.** AC-142 covers readiness and liveness status. Nothing states that the probe response body exposes no dependency names, versions or connection details to an unauthenticated caller.

I did not write these ACs. Gaps 2, 3, 4, 5, 6, 7, 8, 10 can be drafted now. Gaps 1 and 9 need DR-22 and DR-52.

## 4. Smaller points
- **What exists today.** `PHASE_1_GATE_STATUS.md` says the API skeleton has `/healthz`, `/readyz` with a database check, the error envelope, correlation ID, panic containment and graceful shutdown, with unit tests and a real run (`/readyz` returned 503 with the database stopped and 200 after restart). AC-142 and AC-143 and part of AC-072 are therefore the first criteria that can carry test tags. I did not re-run these tests in this review.
- **Retention (OD-5)** of logs, traces and metrics depends on DR-21 and DR-22.
- **Hosting (OD-6, DR-15).** No hosting exists, so AC-073, 139 and 141 cannot be exercised in an environment that matches production.
- **Severity and on-call (OD-4)** are open; the incident-response and on-call runbooks are drafts and have never been rehearsed.

## 4a. Step 1 applied (2026-12-02)
- Wording: C2 (AC-139 says it extends AC-073), header marks ADR-005 as Open and ADR-015 as In review. BR links: AC-141 adds BR-015, AC-143 maps to BR-017 (matrix §10.1).
- Gaps 2, 3, 4, 5, 6, 7, 8, 10: added proposed T1-AC-285 to 292 (backups, telemetry outage, database failure, Redis fallback, metrics endpoint, alert rules, correlation ID validation, probe responses). AC-288 depends on the C3 decision.
- Not done: C1, C3 to C8, gaps 1 and 9 (DR-22, DR-52), OD-1 to OD-6.

## 5. Recommendation
Do not approve REQ-024 yet.
1. **Now (wording):** fix C2, the BR links in §1, and mark ADR-005 and ADR-015 as not yet accepted in the header.
2. **Draft ACs now:** gaps 2, 3, 4, 5, 6, 7, 8, 10.
3. **Decisions:** C1 (Architecture), C3 and C8 (Security), C4 and C7 (Architecture and Security), C6 (Operations).
4. **After DR-22 and DR-52 and a baseline load model:** C5, gaps 1 and 9, and OD-1 to OD-6.
