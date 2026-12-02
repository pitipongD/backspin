# Runbook: capacity review and pre-event capacity check

- **Owner (role):** Platform engineering lead with DevOps; Product supplies demand forecasts (proposed; no named owners)
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no production, no staging, no metrics or dashboards, no expected-volume figures and no load-test results; the only endpoints that exist are `/healthz` and `/readyz`. Nothing here has been followed, and the repository contains **no capacity measurements of any kind**.
- **Related alerts, requirements and ADRs:** REQ-024 (OD-2 alert thresholds set after a baseline load test; OD-3 expected venue count, concurrency and campaign peaks; proposed SLIs), DR-22 (reliability targets, load model inputs, error budgets), `TEST_STRATEGY.md` (performance and load test design), `TRACEABILITY_MATRIX.md` G-15 (performance targets have no testable AC), `PRODUCTION_READINESS.md` (capacity model and cost monitoring, provider spend limits for SMS and payments), `DR-52-K6-LOAD-TEST-DRAFT.md`, ADR-007 and DR-54 (outbox polling interval and batch size to be set from load tests), ADR-014 (occupancy), DR-15 (hosting), `provider-outage.md`, `release-rollback.md`.

**Status.** This runbook gives a **method and the checks to make**, not capacity numbers. Every threshold, headroom percentage, instance count and growth figure is **left to be set from measurements and by the decider (DR-22)**; none is proposed here, because there is no data to propose them from. Targets such as booking write p95 500 ms and search p95 800 ms are **proposed in REQ-024, not approved**. Items marked **[when built]** need systems that do not exist yet. This file contains no secrets or personal data and must stay that way.

## When to use this
- **Scheduled review** (period to be set by DR-22; proposed: before launch, then regularly).
- **Before a known peak:** a campaign, a tournament registration opening or draw publication, a holiday or school break, a provider contract change, or a large venue onboarding.
- **After a signal:** saturation, rising latency, queue lag, a near-miss incident, a bill or provider quota warning, or a release that changed the load profile.
- **After a platform or architecture change:** new hosting, pooler, instance types, a new heavy query or feature.

## Impact and severity
Under-capacity shows up as slow search, failed holds, delayed payment confirmation and queue backlog, and can become correctness incidents (late payments after hold expiry, DR-09). Over-provisioning wastes money. A capacity problem causing user-visible failure is handled as an incident (`incident-response.md`); this runbook is the planned, preventive work.

## Inputs (what must exist before numbers can be trusted)
1. **A load model** from Product and Operations: expected venues, courts, active players, bookings per hour, search rate, and **peak shape** (evening and weekend bursts, campaign spikes, tournament opens), as in `TEST_STRATEGY.md`. Not available yet (REQ-024 OD-3). Do not substitute guesses; record assumptions explicitly with an owner and a review date.
2. **Targets** from DR-22: SLOs, latency percentiles, error budget, availability. Proposed only until decided.
3. **Baseline measurements** from a load test run on a production-like environment with synthetic data, recording p50, p95 and p99, error rate, database saturation, queue lag and provider latency (`DR-52-K6-LOAD-TEST-DRAFT.md`). A laptop result is not a capacity figure.
4. **Production telemetry** **[when built]**: request rate, latency, saturation of each component, queue and webhook lag, storage growth, provider usage and spend.

## Resource checklist (what to examine)
For each, record current use, the limit, the headroom and the trend, with units, date and source; do not rely on memory.
| Resource | What to look at | Why it matters here |
|---|---|---|
| API and worker instances | CPU, memory, request concurrency, restarts, graceful-shutdown time | The API and worker are separate deployables of one modular monolith; they scale differently |
| PostgreSQL | CPU, IO, memory and cache hit, connection count against the server limit, lock waits, slow queries, replication or backup load, storage and WAL growth | PostgreSQL is authoritative for bookings and money; the exclusion-constraint occupancy writes (ADR-014) and RLS on every query add cost that must be measured, not assumed |
| Connection budget | Sum of pool sizes across all API and worker instances, plus migrations, admin and monitoring, against the server's maximum, and the pooler mode (ADR-013, DR-54) | Scaling out instances multiplies connections; exceeding the limit causes outright failure rather than slowness. The pool is set in the application's database package |
| Outbox and workers | Queue age, pending and `dead` counts, attempts, claim rate versus insert rate, polling interval and batch size, lease duration | A backlog is a capacity signal; the defaults are proposals pending load tests (ADR-007, DR-54) |
| Redis | Memory, connections, evictions, latency, fail-open behaviour | Cache and rate limiting degrade by design; booking correctness must not depend on it |
| Search and read models | Query latency at expected filter and radius mix, index size, rebuild time (DR-19) | Rebuilds must finish well within the freshness bound |
| Storage | Documents, evidence, exports, logs, traces, backups: size, growth, retention effect (DR-21) | Retention and backup lifetime determine steady-state size |
| Network and edge | Bandwidth, TLS, WAF limits, rate-limit thresholds | A campaign can look like an attack; limits must distinguish them |
| Observability stack | Ingest volume, cardinality, retention cost | Telemetry can itself become the largest cost; never block requests on it (REQ-024) |
| Providers | Quotas, rate limits, per-message and per-transaction cost, spend limits, contractual caps (payments, SMS, push, maps) | Provider limits are capacity too; sudden demand can exhaust quota or budget (DR-13, DR-18, DR-19) |
| People | On-call coverage, support capacity, finance reconciliation effort | Operational capacity fails before servers do |

## Procedure
1. **Collect inputs and state assumptions.** Obtain the current load model, targets and telemetry. Write the assumptions list with owners; mark any input that is a guess.
2. **Measure.** Review production telemetry for a representative period including a peak, or run a load test in a production-like environment with synthetic data and the mock payment adapter only. Never load-test a real provider or production data. **[approval]** for any test touching shared or production-adjacent environments.
3. **Find the first bottleneck.** Increase load stepwise until a target is missed or a resource saturates; record which one fails first and how (graceful degradation, errors, data-integrity risk). Check that overload fails safe: no double booking, no phantom confirmation, no duplicate charge (REQ-024 invariants).
4. **Compute headroom** against the forecast for the planning horizon: required capacity = forecast peak × the safety margin set by DR-22. The margin and horizon are decisions, not defaults.
5. **Decide actions:** scale out or up, tune (queries, indexes, pool, polling, batch size), add caching, shed or limit non-critical work, change limits with providers, schedule load-intensive jobs away from peaks, or accept the risk. Each action gets an owner, a date and a cost estimate.
6. **Pre-event check** (for a known peak): confirm the forecast with Product, run a targeted test of the exact hot path (for example registration open or a popular evening slot), confirm provider quotas and spend limits with margin, confirm on-call coverage and the rollback plan (`release-rollback.md`), freeze risky releases around the event, prepare a status message and brief support.
7. **Record the result** in the capacity log below with date, environment, versions, load model version, results and decisions.

## Triggers to act between reviews
Proposed signals; thresholds to be set from measurement and DR-22: sustained high utilisation of any resource in the checklist, p95 above target for a sustained period, connection count approaching its limit, queue age rising across several runs, storage growth that would exhaust capacity within the planning horizon, provider spend or quota nearing its cap, a forecast change from Product.

## Rollback or recovery
Capacity changes are reversible by design where possible: record the previous setting before each change, change one thing at a time, and watch the target metrics and the invariants afterwards. For a release-related change follow `release-rollback.md`. Scaling that causes harm (for example more connections than the database allows) is reverted first, then investigated.

## Verification
- After a change, repeat the measurement that exposed the bottleneck and confirm the target is met with the agreed headroom, and that failure under overload remains safe.
- Capacity log updated; assumptions list reviewed; actions have owners and dates.
- For an event: the targeted test passed, quotas and spend limits confirmed, coverage confirmed, and metrics were watched during the event with a post-event comparison of forecast and actual.

## Escalation and communication
Escalate to the engineering lead when a target cannot be met with the current design, when a decision costs money beyond a pre-approved budget (owner and Finance decide), or when provider limits cannot be raised in time. Tell Product and Support about expected degradation windows and their wording. Tell venues and organisers about registration or event-day limits only with Product's approval.

## After the event
1. Compare forecast with actual load and update the load model; record the error in the forecast.
2. Update targets, thresholds and alerts with the new evidence (DR-22, T1-AC-141); add or fix tests (load, concurrency) and tag them with the relevant T1-AC IDs where they verify an acceptance criterion.
3. Record decisions for the cost review, and update this runbook; add a row below.

## Capacity log
| Date | Environment | Load model and versions | Result and decisions |
|---|---|---|---|
| (none) | | | No measurements exist. First entry should be the baseline from the load test once endpoints beyond `/healthz` and `/readyz` exist and DR-22 has supplied the load model |

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal: a table-top for a tournament-registration peak using the hold and booking path in a production-like environment with the mock payment adapter |

## Open points
- DR-22 and REQ-024 OD-3: expected venue count, concurrency, campaign peaks, SLOs, error budget and the safety margin.
- DR-15 and ADR-005: hosting determines scaling options, instance types, database sizing, autoscaling and cost.
- DR-54 and ADR-007: polling interval, batch size, lease duration and the effect of the pooler on connection budget.
- G-15: performance targets have no acceptance criterion with a test condition; capacity checks cannot gate a release until they do.
- Provider quotas and spend limits (DR-13, DR-18, DR-19): unknown until providers are chosen.
- Cost model and budget owner: not defined.
