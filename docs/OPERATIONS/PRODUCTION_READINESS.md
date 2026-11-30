# Production Readiness & Operations

## Environments
- Local: synthetic data and developer credentials.
- CI: isolated ephemeral database/cache and deterministic fixtures.
- Staging: production-like configuration with test payment credentials.
- Production: restricted access, managed secrets, approved change process.

## Observability
- Structured JSON logs with timestamp, severity, service, environment, trace/correlation ID.
- Metrics: request rate, error rate, latency, saturation; booking conflicts/holds, payment states, webhook lag, queue lag, settlement variance, tournament schedule conflicts.
- Distributed tracing across API, database, worker and provider adapters.
- Alerts for elevated 5xx, latency, DB saturation, queue backlog, failed webhooks, reconciliation mismatch and backup failure.
- Alerts and metrics required by accepted ADRs and the threat model (thresholds to be set after load tests, DR-22): outbox rows in `dead` status (ADR-007, T1-AC-106, 141); discrepancies reported by the occupancy consistency job (ADR-014); hold-expiry lag; unusual SMS volume or spend (T-02); unusual hold creation per user, device or source (T-13); security events such as lockouts, cross-tenant denials and MFA failures; unusual export volume (T-39).
- Dashboards for platform health, booking funnel, payment operations and tournament operations.

## Backup and recovery
- Automated encrypted PostgreSQL backups and point-in-time recovery where supported.
- Backup Redis only for data that requires recovery; cache should be rebuildable.
- Object storage versioning/lifecycle and recovery plan.
- Quarterly restore drills initially; adjust based on risk.
- Verify measured RPO/RTO, not just backup job success.

## Release process
1. CI checks and security scans.
2. Migration compatibility review.
3. Deploy to staging.
4. Smoke/E2E tests and business-owner acceptance.
5. Production approval.
6. Progressive rollout/feature flag.
7. Monitor SLOs and business metrics.
8. Roll back application or disable feature safely if thresholds breached.

## Release gates
Per-slice gates (security, data migration, observability, acceptance, rollback) are defined in `docs/QA/TEST_STRATEGY.md`. Production approval in step 5 requires them to be met with recorded evidence.

## Runbooks
Runbooks live in `docs/OPERATIONS/RUNBOOKS/` (see the template there). Every operational feature, alert and release gate that mentions a runbook links to one.

## Incident management
Severity, incident commander, communications, timeline, evidence preservation, customer impact, rollback/mitigation, postmortem and tracked prevention tasks. Never place secrets or unnecessary personal data in incident reports.

## Open operations decisions (not defined here; need an owner)
These are referred to above without a definition. None can be fixed until the named decision is made.
- Production change process: who approves a production change, and what "restricted access" to production means in practice (roles, MFA, access review). Related: DR-16, DR-51.
- Secret rotation and key management procedure (depends on the hosting and secret-manager choice, ADR-005).
- On-call model, severity levels and communication channels (DR-22, DR-51).
- Capacity model and cost monitoring, including provider spend limits for SMS and payments (DR-22).
- Disaster-recovery design that meets the RPO/RTO target once hosting is chosen (ADR-005, DR-22).
- Feature-flag operations: who may change flags in production and how changes are reviewed (REQ-022).
