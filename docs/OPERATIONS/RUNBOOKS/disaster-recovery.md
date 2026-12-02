# Runbook: disaster recovery (loss of the production environment or site)

- **Owner (role):** Disaster recovery lead (DevOps) with the incident commander during an event; Finance, Legal and Product as named below (proposed; no named people)
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no production, no hosting (DR-15, ADR-005), no second site or region, no backup system beyond the local developer database, no infrastructure as code and no deployment pipeline. The architecture document lists the deployment and disaster-recovery design as **not yet written**. Nothing here has been followed or tested; the only recovery step ever exercised is a local logical restore (`database-restore-drill.md`).
- **Related alerts, requirements and ADRs:** REQ-024 (backup and restore with measured RPO and RTO, T1-AC-073, T1-AC-139; alerts T1-AC-141; OD-1 final RPO and RTO), DR-22 (reliability targets), DR-15 and ADR-005 (hosting, region, data residency, PITR), DR-21 (retention and cross-border limits), `SYSTEM_ARCHITECTURE.md` §11 (environments, restore drills, rollback plan; DR design section pending), `PRODUCTION_READINESS.md`, `database-restore-drill.md`, `incident-response.md`, `release-rollback.md`, `secret-rotation.md`, `provider-outage.md`, `payments-webhook-backlog.md`, `tenant-data-exposure.md`, `capacity-planning.md`, `on-call-handover.md`.

**Status.** This runbook defines **the order of recovery and the decisions that must be made**, not infrastructure that does not exist. The working targets in REQ-024 are **RPO 15 minutes and RTO 4 hours, proposed and not approved** (OD-1), and they depend on what the chosen hosting can deliver. Everything marked **[when built]** needs systems, backups, a recovery environment or tooling that has not been decided. A disaster declaration, a failover to another site and any restore over live data need a **named human decision**; an AI agent never performs them on its own. This file contains no secrets or personal data and must stay that way.

## What counts as a disaster
Use `incident-response.md` for ordinary incidents. Use this runbook when the loss is **larger than a component** and the normal rollback or restart cannot recover service within the target, for example:
- loss or prolonged unavailability of the hosting site or region, or of the account or project that holds the environment (including lockout, deletion or a billing suspension)
- loss or corruption of the primary database and its replicas, or of the backups' primary location
- destructive change by mistake or malice (mass deletion, ransomware, destructive migration) that the application-level controls cannot undo
- compromise that requires rebuilding the environment from clean sources
- loss of a critical dependency with no substitute (identity, secret manager, DNS, the CI that deploys)
The incident commander (or the DR lead if none) **declares** the disaster, records the time, the reason and the approver. **[approval]**

## Impact and severity
SEV1 by default (proposed severity, DR-22). Players may be unable to book or pay, in-flight payments may be uncertain, organisers and venues lose their tools, and **committed data since the last recoverable point may be lost**. The recovery priority is **correctness over speed**: no double booking, no phantom confirmation, no duplicate charge, no resurrected deleted data, no tenant isolation weakened.

## Principles
1. **Safety before speed.** A recovered system that is wrong (stale holds that look free, missing payments, restored data that should have been erased) is worse than a slower, correct recovery.
2. **Recover to a clean, isolated environment first.** Do not restore over a damaged environment that may still be compromised or may hold evidence; preserve it and build beside it.
3. **Provider truth reconciles our state.** After any recovery, payment and notification states are compared with the providers' records; our system never assumes that nothing happened in the lost window.
4. **Declared targets drive the plan.** Choose between partial service (read-only, bookings paused) and full service on purpose, and say which to users.
5. **Everything recovered is rebuilt from sources of record,** never from copies on a laptop or in chat; secrets are re-issued rather than moved around.
6. **Evidence is preserved** (logs, snapshots, the failed environment) before cleanup.

## Preconditions that must exist before this runbook works (checked in advance, not during the event)
1. **Backups are taken, encrypted, monitored, stored separately from the primary** (different account or failure domain) and tested by a restore drill with measured RPO and RTO (REQ-024 T1-AC-073, 139). Backup access is restricted and audited. **[when built]**
2. **A recovery site or procedure exists:** a documented way to build the environment from scratch (infrastructure as code, pinned images by digest, pinned versions, the deployment pipeline) in a second location or account. **[when built]**
3. **Secrets can be re-issued without the primary:** the secret manager has a recovery path; the owner's recovery access, break-glass accounts and the people who hold them are known and tested (`secret-rotation.md`, `access-review.md`). **[when built]**
4. **Contact and dependency list:** providers' support contacts, DNS and registrar access, certificate issuers, hosting support, and the legal and finance contacts; stored outside the primary environment and kept current.
5. **Roles and communication channels work without the primary systems** (a channel that does not depend on the platform that is down).
6. **Decisions made in peacetime:** RPO and RTO, which services come back first, whether degraded modes exist, who may declare a disaster, who may authorise a restore, and the data-residency rules for the recovery location (DR-15, DR-21).

## Recovery order (dependency order)
Skip a step only if it is not affected; verify each before the next. **[approval]** = named approver; **[destructive]** = irreversible.
1. **Declare and assemble.** Open the incident, assign the DR lead, IC, scribe, a communications owner and a finance contact; start the timeline in UTC and local time; freeze deployments, migrations and configuration changes. **[approval]**
2. **Contain and preserve.** If compromise or destructive action is possible, stop further damage (revoke credentials, disable pipelines) and snapshot or export what remains for evidence before recovering. See `incident-response.md` and `tenant-data-exposure.md`.
3. **Assess the loss.** Identify what exists: the last good backup, the latest recoverable point (including any log or WAL archive), replicas, and the time of the last confirmed good state. Compute the likely data-loss window against the RPO target; record it. **[when built]**
4. **Choose the recovery strategy** with the DR lead and Product: restore in place (only if the platform is safe and intact), rebuild in the recovery site, or run degraded. Decide the user-facing mode (read-only, bookings paused, full) and record it. **[approval]**
5. **Foundations:** accounts and access to the recovery environment, network, DNS control, certificates, and the secret manager with re-issued or recovered secrets. New secrets are generated rather than copied from the compromised environment.
6. **Data stores:**
   - **PostgreSQL:** restore from the chosen backup to a new instance using the procedure in `database-restore-drill.md` (roles without password hashes, schema and row-level security checks, migrations check). Verify before exposing: migration list and checksums, RLS flags and policies, roles and grants, row counts against the last known good, ledger balance and constraints. Do not point applications at it until verification passes.
   - **Redis:** treat as disposable; start empty and accept degraded cache and rate-limit state (booking correctness must not depend on it).
   - **Object storage and documents:** restore or re-link, scan uploads again if integrity is in doubt, keep access private.
7. **Application tier:** deploy the last known good pinned release of API and worker (`release-rollback.md` rules on schema compatibility); do **not** deploy a new feature. Start with the **worker paused** until reconciliation rules below are applied, to avoid replaying or double-processing events in the lost window.
8. **Edge:** point DNS or the load balancer at the recovery environment only after readiness passes and a controlled smoke test (search, hold, mock payment in a non-live mode, confirmation) succeeds.
9. **Providers:** re-point webhook endpoints and allow lists, rotate webhook secrets and API keys as needed, and confirm each provider's status (`provider-outage.md`). Payment provider settings must not be changed without Finance.
10. **Reconcile the lost window** before returning to full service (see next section).
11. **Resume in stages:** read-only first, then holds and bookings, then payments and refunds, then notifications, tournaments and the rest, watching error rate and invariants after each stage. Tell users at each stage.
12. **Stand down** only when verification passes and the incident commander closes the event.

## Reconcile the lost window (critical)
The recovered database may be older than the real world. For the period between the last recovered point and the moment of the disaster:
1. **Payments:** obtain the provider's records (settled payments, refunds, chargebacks, webhooks) for the window and compare with the ledger. Every provider-confirmed payment missing from our records must be processed through the normal, idempotent path (inbox, validation, ledger) and not inserted by hand. Payments for holds that no longer exist follow the late-payment rule (re-validate, otherwise automatic refund, DR-09). **[approval]** for any manual correction; ledger corrections are compensating entries only.
2. **Bookings and holds:** bookings confirmed in the lost window may be unknown to us; players hold confirmations or receipts. Use provider and notification records and user reports to rebuild them, checking occupancy before confirming so that no overlap is created (ADR-014). Where a slot was sold twice, apply the venue-initiated cancellation and refund path with approved wording (DR-17).
3. **Notifications and messages:** do not resend old notifications blindly; deduplicate against provider delivery records.
4. **Erasures and holds:** re-apply deletions and DSR outcomes that occurred after the restored point, and re-apply legal holds, so that restored data does not resurrect what must stay erased (`data-retention.md`). A log of erasures kept outside the primary is needed for this. **[when built]**
5. **Audit and security events** in the lost window are gone from the restored log; reconstruct from logs, providers and the external copy if one exists, and record that a gap exists (`audit-log-review.md`).
6. **Venue and organiser data:** tenants may have made changes in the lost window; tell them what may be missing and how to re-enter or verify, with approved wording.
Record counts and outcomes (not personal data) for every category.

## Verification
- Readiness green and core journeys pass in a controlled test; error rate, latency and queue lag normal for a sustained period.
- Database checks pass (migrations, RLS, roles, ledger balances, constraints); no overlapping blocking occupancy.
- Provider reconciliation shows no unexplained payment, refund or chargeback difference; every payment is confirmed, expired or refunded.
- No credential from the failed environment is in use; rotated secrets are in effect; access review of the recovery environment done.
- The lost-window reconciliation is complete, with owners for the remaining items.
- Achieved RPO and RTO are measured and recorded against the targets (REQ-024 T1-AC-139).

## Escalation and communication
- **Internal:** status at the start and at a regular cadence (proposed, as in `incident-response.md`), through a channel that does not depend on the lost platform.
- **Users, venues, organisers:** one approved message at declaration, one at the first service restoration, one on completion; say what is affected, what is paused, what the person should do (for example check their booking status, do not pay twice) and when the next update comes. Do not promise recovery of data until the lost window is known.
- **Legal:** if personal data may have been lost, exposed or restored in a way that breaches retention, Legal decides notifications and deadlines; this runbook does not state them (DR-21).
- **Finance:** for payment reconciliation, reserves and provider liaison.
- **Providers and regulators:** through Legal and the contract channels.

## After the event
1. Write the incident record in `docs/OPERATIONS/INCIDENTS/` with timeline, cause, data-loss window, users and money affected (counts), achieved RPO and RTO, and decisions made.
2. Hold a blameless review; fix what slowed recovery or lost data (backup frequency, missing external logs, access, documentation).
3. Re-test: run a restore drill and a rehearsal of this runbook in staging; update targets, runbooks and the preconditions list.
4. Evaluate failback: whether and when to move back to the primary or to keep the recovery site as primary, with its own plan and approval.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. Rehearsals to plan once hosting exists: (1) a table-top declaring a regional loss with all roles; (2) a full rebuild in an isolated account from sources and a backup, measuring RTO; (3) a lost-window exercise with the mock payment adapter and a restore to a point earlier than the last payment; (4) loss of the secret manager and of DNS control |

## Open points
- **Hosting, region, a second site or account, backup mechanism and PITR** (DR-15, ADR-005): all concrete steps depend on them; a single-region design cannot survive a regional loss, which needs an explicit risk acceptance if chosen.
- **Final RPO and RTO and their cost** (DR-22, REQ-024 OD-1); whether the platform can afford a standby environment or accepts a rebuild.
- **Infrastructure as code, pinned images, a deployment pipeline** that can run without the primary environment.
- **Erasure log outside the primary** so restores do not resurrect deleted data (REQ-021 OD-3, DR-21).
- **External copy of audit and security logs** kept apart from the primary (DR-24).
- **Provider recovery rights:** whether payment, notification and identity providers can re-point to a new environment quickly, and whether data-residency rules allow the recovery location.
- **Who may declare a disaster and authorise a restore at night,** and whether the single-person on-call risk is accepted (`on-call-handover.md`).
- **Insurance, contractual and regulatory obligations** after a disaster (Legal, Finance).
