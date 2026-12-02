# Runbook: incident response (general)

- **Owner (role):** Operations lead (proposed; no named owner). Incident commander is a role assigned per incident.
- **Last rehearsed (date, environment, result):** **Never.** Written as a draft on 2026-12-02. There is no production, no staging, no on-call rota and no alerting yet, so none of it has been followed. Do not treat it as trusted (`RUNBOOKS/README.md`).
- **Related alerts, requirements and ADRs:** REQ-024 (alerting and on-call, T1-AC-074, T1-AC-141), REQ-021 (audit), REQ-022 (suspension, feature flags, support access), REQ-020 (AI kill switch, T1-AC-217), `docs/SECURITY/SECURITY_AND_PRIVACY.md`, `docs/SECURITY/THREAT_MODEL.md`, `docs/OPERATIONS/PRODUCTION_READINESS.md`, `docs/OPERATIONS/INCIDENTS/README.md`, DR-22 (severity and on-call), DR-21 (privacy and breach handling), `database-restore-drill.md`.

**Status of everything below.** Severity levels, on-call, contact channels and the breach-notification process are **not decided** (DR-22, DR-21; REQ-021 puts breach-notification content out of scope pending legal review). Items marked **[PROPOSED]** are drafting suggestions. Tools named as available (kill switch, suspension, feature flags, alerts) are **specified in requirements but not built**; confirm each exists before relying on it. This runbook contains no secrets and no personal data and must stay that way, including in incident records.

## When to use this
Any event that threatens availability, correctness of money or bookings, tenant isolation, data confidentiality or integrity, or the safety of users, including: an alert with a runbook reference fires and persists; a report from a venue, player or staff member; a provider or security researcher notification; a suspected credential or key exposure; unexpected AI assistant actions.

## Impact and severity
**[PROPOSED] severity until DR-22 decides** (classify by the worst applicable row; when unsure, pick the higher):
| Level | Typical examples | Target to start response (proposed, not approved) |
|---|---|---|
| SEV1 | Possible exposure of one tenant's data to another or to the public; payment taken but bookings or ledger wrong at scale; double booking of confirmed slots; account takeover at scale; core booking or payment unavailable | Immediately, any hour |
| SEV2 | Partial outage of booking or payment; webhook or outbox backlog growing; single-tenant data defect; provider outage with safe degradation | Same business day, sooner if growing |
| SEV3 | Degraded non-core feature; isolated error spike with workaround | Next business day |
Severity can be raised or lowered by the incident commander with the reason recorded.

## Diagnosis
First 15 minutes, in this order. Use identifiers, counts and correlation IDs only; never copy personal data into chat or tickets.
1. Confirm the event is real: one alert or report is not yet an incident. Check `/readyz`, error rate and latency dashboards, queue and webhook lag, reconciliation mismatch (REQ-024 telemetry catalogue) **[available only once built]**.
2. Scope it: which tenants, venues, endpoints and time window. Use the correlation ID across API, outbox, worker and provider logs (T1-AC-138).
3. Classify by type (see the playbooks below) and assign a provisional severity.
4. Start the incident timeline immediately (time, who, what was seen, what was done), in a private channel or document, **in UTC and local time**.

## Roles
- **Incident commander (IC):** decides, assigns, keeps the timeline, controls communication; does not investigate in depth. Someone else operates if the IC is the only person present: say so explicitly.
- **Operations/technical lead:** diagnosis and mitigation.
- **Communications:** internal and user messaging (may be the IC for SEV3).
- **Scribe:** timeline and decisions.
- **Security and privacy lead, Legal, Finance:** brought in by trigger below, not by habit.
Named people and a rota do not exist yet; define them before launch (DR-22).

## Mitigation steps
Safe-first. **[approval]** marks a step that needs a named human decision recorded in the timeline; **[destructive]** marks one that cannot be undone.
1. **Stabilise before fixing.** Prefer the least invasive control: pause a feature flag (REQ-022) **[when built]**, stop new holds, let readiness fail so the load balancer sheds traffic, or engage the AI kill switch (T1-AC-217) **[when built]**. Do not restart components or deploy changes before saving the evidence in step 2 unless users are being harmed.
2. **Preserve evidence.** Record the time, take log and trace exports and database snapshot references (identifiers, not row dumps). Do not delete logs, rotate away relevant files or "clean up". Legal hold applies to audit and financial records (REQ-021).
3. **Contain by type** (playbooks below). Suspension of a user, organization or venue follows REQ-022 and its approval rules **[approval]**.
4. **Communicate** on the cadence in "Escalation and communication".
5. **Fix forward or roll back** using the documented rollback of the last change; a rollback of a database migration is **[destructive]** and **[approval]**: migrations are forward-only (ADR-015), so use a new corrective migration reviewed by a human.
6. **Do not improvise money movements.** Manual refunds, payouts and ledger corrections go through the REQ-007 approval flow and compensating entries; never edit ledger or audit rows directly **[approval]**.

### Playbooks by type (starting points, to be refined by rehearsal)
| Type | Contain | Notes |
|---|---|---|
| Suspected cross-tenant exposure | Disable the affected endpoint or feature; revoke affected sessions; preserve evidence; treat as SEV1 and a potential personal-data breach | Bring in Security and Legal at once. Verify with a tenant-escape test, not by assumption (ADR-013). Do not write the affected data into the ticket |
| Credential, key or secret exposure | Rotate the secret; revoke sessions or tokens it protected; scan history and logs for use of it; confirm the rotation reached every environment | Rotation procedure and secret store are not yet defined (ADR-004, ADR-015) |
| Account takeover wave | Raise rate limits and lockout (T1-AC-075), force step-up for privileged roles (T1-AC-076), revoke sessions of affected accounts, notify users | Support elevation must be time-boxed and audited (REQ-022) |
| Double booking or occupancy defect | Stop new holds for the affected venue or globally; reconcile `court_occupancy` against bookings; compensate affected players through the refund path | Check the consistency job from ADR-014 once it exists |
| Payment, webhook or ledger anomaly | Keep webhooks received but pause automatic effects if confirmations are wrong; reconcile with the provider; compensating ledger entries only | Finance joins immediately. Duplicate webhooks must already be idempotent (T1-AC-023); confirm rather than assume |
| Provider outage (payment, notification) | Rely on documented degradation: queue and retry, show server-confirmed status, no blind retries | Never tell users a payment failed or succeeded without the server state (REQ-023 T1-AC-190) |
| Outbox or queue backlog | Check worker health and lease fencing, dead events and their ordering effect (DR-54); scale workers only if the cause is capacity | Do not purge events |
| Database failure or data loss | Fail readiness, stop writes, follow `database-restore-drill.md` for restore commands; never restore over the live database without **[approval]** and **[destructive]** acknowledgement | RPO/RTO targets are proposed only (DR-22) |
| AI assistant misbehaviour | Engage the kill switch; review tool-call logs and approval records (T1-AC-216); no tool executes without an approval reference | Prompt-injection corpus tests should gain a case from the incident (REQ-020) |

## Rollback or recovery
Recovery is complete only when the system is healthy by the checks below, **and** every affected booking, payment and ledger line has been reconciled or compensated. Reverse temporary controls (re-enable feature flags, lift holds block, remove traffic shedding) one at a time, watching error rate and lag after each; record each reversal in the timeline.

## Verification
- Readiness green and error rate, latency, queue and webhook lag back within normal range for a sustained period (not a single sample).
- Reconciliation shows no unexplained mismatch; ledger balances; no overlapping blocking occupancy.
- The reporting party or affected users have a confirmed outcome.
- For security incidents: the entry point is closed, the rotation is complete and monitoring for recurrence is in place.

## Escalation and communication
- **Internal:** the IC posts a status line at the start, then every 30 minutes for SEV1 and every 2 hours for SEV2 **[PROPOSED]**, even if the line is "no change".
- **Users, venues, organizers:** Product approves wording; state what is affected, what users should do and when the next update comes. Do not speculate about cause and do not include personal data.
- **Legal and regulators:** if personal data may have been affected, bring in Legal immediately. Thai PDPA obligations (including a notification deadline to the regulator and, in some cases, to data subjects) and any card-scheme or provider duties **must be confirmed by qualified counsel; this runbook does not state them** (DR-21, REQ-021 OD list). Record the time of first awareness in the timeline, because deadlines normally run from it.
- **Providers:** inform the payment or notification provider where their data or credentials are involved, through the contact channel in their agreement (not yet known).
- **Press or public statements:** only the designated spokesperson, with Legal review.

## After the event
1. Write the incident record in `docs/OPERATIONS/INCIDENTS/YYYY-MM-DD-<short-title>.md` per its README: impact, timeline, root cause, contributing factors, fix, prevention, tests, owner. No secrets, minimal personal data.
2. Hold a blameless review within a few working days **[PROPOSED]**; create tracked prevention tasks with owners and dates.
3. Add or fix an alert, a test (tagged with the relevant T1-AC IDs) and update this runbook and any playbook that was wrong or missing.
4. Add a row to the rehearsal log below for any real use or exercise.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First exercise should be a table-top walk-through of one SEV1 scenario (cross-tenant exposure) and one SEV2 scenario (webhook backlog) with named people, once roles exist |

## Open points
- DR-22: severity definitions, response targets, on-call model, alert thresholds.
- DR-21 and Legal: breach-notification process and deadlines, retention of incident evidence, what may be told to users.
- DR-16 and REQ-022 OD-2 to OD-4: who may suspend, elevate access and approve manual financial actions during an incident.
- DR-24: audit integrity, which matters for evidence.
- Communication channels (status page, email, LINE) depend on DR-18.
- Which controls (kill switch, suspension, feature flags, alerts, consistency job) actually exist: this runbook assumes the requirement text, not working code.
