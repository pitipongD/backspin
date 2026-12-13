# T1-REQ-024-RELIABILITY-OBSERVABILITY

**Domain:** Reliability & Observability  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Targets in the Master Specification §11 are proposed objectives, not measured guarantees.  
**Business rules:** BR-006 (provider outage safety), BR-015, BR-017 (log hygiene)  
**Decisions:** ADR-005 (hosting/data region, Open), ADR-007 (queue, accepted), ADR-015 (toolchain/CI, In review)  
**Related documents:** `docs/OPERATIONS/PRODUCTION_READINESS.md`, `docs/QA/TEST_STRATEGY.md`

> *Note 2026-12-19: a partial baseline (correlation through audit, outbox and worker logs; access log; internal metrics) exists on branch `phase1-slice7-observability` (`docs/OPERATIONS/PHASE_1_SLICE_7_HANDOFF.md`); no decision in this document has changed.*

## 1. Purpose
Make the service measurable, diagnosable and recoverable: correlated telemetry across API, worker and providers; alerts tied to business-critical failures; tested backup and restore against stated RPO/RTO; and safe degradation when dependencies fail.

## 2. Actors
On-call engineer; platform operations; incident commander (role); developers; finance operations (payment and reconciliation alerts); system components.

## 3. Scope
**In:** structured logging and correlation IDs; metrics; distributed tracing (OpenTelemetry); dashboards; alerting and on-call routing; health/readiness probes; SLOs and error budgets; backup, PITR and restore drills; dependency timeouts, retries and circuit breaking; graceful degradation; capacity and load testing baseline; incident process hooks.  
**Out:** cloud account and network design (ADR-005); SIEM product choice; business analytics (REQ-019).

## 4. Preconditions
Hosting decision (ADR-005) and observability stack (Prometheus/Grafana, central logs, error tracking per architecture §5) selected. Environments isolated per `PRODUCTION_READINESS.md`. Alert routing contacts exist.

## 5. Main flows
**Request tracing:** edge assigns or accepts a correlation ID → API logs, spans and error envelope carry it (`correlation_id` in API standards) → outbox events and worker jobs propagate it → provider calls record it where supported (T1-AC-072).  
**Alerting:** metrics evaluated against thresholds → alert fires after persistence window → on-call notified → runbook link → incident record if severity warrants.  
**Backup/restore:** automated encrypted backups with PITR → scheduled restore drill into an isolated environment → measure achieved RPO/RTO → report and track gaps (T1-AC-073).  
**Degradation:** dependency fails (provider, Redis, search index, map provider) → timeouts and circuit breakers contain impact → feature-specific fallback or clear error; booking and payment invariants never relax.

**[PROPOSED] core SLIs:** booking write success and latency (p95 target 500 ms excluding provider time), search latency (p95 target 800 ms), payment webhook processing lag, queue lag, error rate by endpoint class, availability of core APIs (target 99.9% monthly after maturity). Starting alert thresholds are values to be set after load testing **[OD-2]**.

## 6. Alternate and failure flows
- Telemetry backend down: services keep serving; logs buffer or drop with a counter; never block requests.
- Redis unavailable: cache and rate-limit degradation per documented behaviour; booking correctness unaffected because PostgreSQL is authoritative.
- Database failover or saturation: readiness fails, load shed, alert; no partial writes accepted.
- Worker backlog: queue lag alert; hold-expiry correctness still holds because every write checks expiry (REQ-005).
- Alert storm: grouping and severity so on-call is not flooded **[OD-4]**.
- Restore drill fails or misses objectives: tracked as a defect with owner and date, not closed by reporting job success.

## 7. Data entities
Mostly operational artefacts rather than domain tables: log schema (timestamp, severity, service, environment, trace/correlation IDs, tenant-safe dimensions), metric catalogue, alert rules, dashboards, runbooks (`docs/OPERATIONS/`), `docs/OPERATIONS/INCIDENTS/` records, restore-drill reports. **[PROPOSED]** a version-controlled metric and alert catalogue under `infrastructure/monitoring/`.

## 8. Permissions
Production telemetry access is role-restricted; personal data in logs is prohibited (REQ-021 T1-AC-066) so access does not become a data-access backdoor. Alert configuration changes are reviewed and audited. Restore drills use synthetic or approved masked data in non-production targets.

## 9. Business rules
BR-006 (provider outages must not create duplicate charges or phantom confirmations); BR-015 (retries do not duplicate business actions); BR-017 (no secrets or unnecessary personal data in logs). AGENTS.md: structured errors, correlation IDs, no hidden fallbacks that weaken validation.

## 10. API and events
`GET /healthz` (liveness), `GET /readyz` (readiness including dependencies), metrics endpoint restricted to the internal network, error envelope with `correlation_id`. Operational events: `alert.fired|resolved`, `backup.completed|failed`, `restore_drill.completed`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-072
Given a request traverses API and worker components, when traced, then correlation/trace identifiers connect relevant logs and spans.

### T1-AC-073
Given database backup is configured, when a restore drill runs, then documented RPO/RTO objectives are measured and reported.

### T1-AC-074
Given core booking/payment error rates exceed configured thresholds, when alert conditions persist, then on-call notification is generated.

New:

### T1-AC-138
Given a booking is created that later triggers a payment webhook and a notification, when logs and traces are searched by the correlation ID, then all three steps are found across API, worker and provider-adapter components.

### T1-AC-139
Given a restore drill completes, when results are reported, then the achieved RPO and RTO are compared with targets and any shortfall creates a tracked remediation item. This extends T1-AC-073.

### T1-AC-140
Given an external dependency becomes slow or unavailable, when requests need it, then timeouts and circuit breaking bound latency and the system degrades as documented without violating booking or payment invariants.

### T1-AC-141
Given webhook processing lag, queue lag, reconciliation mismatch or backup failure exceeds its threshold, when the condition persists, then the corresponding alert fires with a runbook reference.

### T1-AC-142
Given liveness and readiness probes are called, when a critical dependency (database) is down, then readiness fails while liveness remains true, and traffic is not routed to the instance.

### T1-AC-143
Given an unexpected error occurs, when the response is returned, then it uses the standard error envelope with a correlation ID and no stack trace, secret or internal detail.

### T1-AC-285
Given backups are configured, when they are inspected, then they are encrypted, point-in-time recovery is available for the stated window, and each restore drill uses an isolated environment with synthetic or approved masked data. **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-286
Given the telemetry backend is down, when requests arrive, then requests are served normally, logs and metrics are buffered or dropped with a counter, and no request is blocked by telemetry. **[PROPOSED]**

### T1-AC-287
Given the database fails over or is saturated, when writes are attempted, then readiness fails, load is shed, and no partial write is accepted. **[PROPOSED]**

### T1-AC-288
Given Redis is unavailable, when a request needs the cache or a rate limit, then the documented fallback applies, authentication and OTP rate limits are not disabled, and booking correctness is unaffected (the mechanism is the open point C3 of the review). **[PROPOSED]**

### T1-AC-289
Given the metrics endpoint exists, when it is requested from outside the internal network, then it is not reachable. **[PROPOSED]**

### T1-AC-290
Given alert rules exist, when they change, then the change is reviewed and version-controlled, each rule has a test with a synthetic metric series, and related alerts are grouped. **[PROPOSED]**

### T1-AC-291
Given a request carries a correlation ID, when the edge receives it, then a value with an invalid format or length is replaced by a generated ID and is not written to logs as received. **[PROPOSED]**

### T1-AC-292
Given the health or readiness endpoints are called by an unauthenticated caller, when they respond, then the body contains no dependency names, versions or connection details. **[PROPOSED]**

## 12. Test cases
Trace propagation test across API → outbox → worker → provider mock; alert rule unit tests using synthetic metric series; chaos-style tests (database restart, Redis down, provider timeout, slow queries) verifying invariants; quarterly restore drill with measured times; load tests for popular-slot bursts recording p50/p95/p99, error rate, DB saturation and queue lag (`TEST_STRATEGY.md`); log scanning with canary secrets; probe behaviour under dependency failure.

## 13. Telemetry
The telemetry catalogue itself: request rate/error/latency/saturation, booking conflicts and hold counts, payment state counts, webhook lag, queue lag, settlement variance, schedule conflicts, backup age, restore drill results, alert volume and mean time to acknowledge/resolve.

## 14. Dependencies
ADR-005, ADR-007, ADR-015; all modules emit telemetry; REQ-007 and REQ-017 metrics; REQ-021 for log hygiene; infrastructure workspace.

## 15. Open decisions
- OD-1 Final RPO/RTO (15 min / 4 h proposed) versus budget and what the chosen hosting can deliver.
- OD-2 Alert thresholds and SLO error budgets (set after baseline load test).
- OD-3 Expected venue count, concurrency and campaign peaks for the load model.
- OD-4 On-call staffing, escalation, severity definitions.
- OD-5 Log, trace and metric retention periods (legal and cost).
- OD-6 Observability tooling hosting (self-managed vs managed) and data-residency implications.
