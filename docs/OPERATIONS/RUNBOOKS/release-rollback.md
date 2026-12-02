# Runbook: release rollback

- **Owner (role):** Release manager (DevOps), with the engineering lead of the affected slice; proposed, no named owners
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no deployment pipeline, no staging or production environment, no feature-flag system, no container images and no hosting (DR-15, ADR-005), so no release has ever been made. Nothing here has been followed or tested.
- **Related alerts, requirements and ADRs:** `PRODUCTION_READINESS.md` (release process steps 5 to 8), `TEST_STRATEGY.md` (per-slice rollback gate: feature flag or documented rollback tested in staging), ADR-015 (forward-only migrations; destructive ones need human approval), `DATABASE_DESIGN.md` (migrations reversible or with a documented recovery plan), ADR-007 (outbox compatibility), REQ-022 (T1-AC-122: flag and setting changes are recorded; rollback by reverting the version), REQ-024 (SLO and alert signals, T1-AC-141), AGENTS.md (production deployment and destructive operations need explicit human approval), `incident-response.md`, `database-restore-drill.md`, `provider-outage.md`, `payments-webhook-backlog.md`.

**Status.** The mechanism for deploying and for flags is undecided, so steps say *what must be true*, with **[when built]** where a tool is needed. The default policy proposed here is **roll back or disable the feature first, investigate second**. A production rollback needs an explicit named human decision and is never done by an AI agent on its own (AGENTS.md). This file contains no secrets or personal data and must stay that way.

## When to use this
- A release (or flag change) breached an agreed threshold after rollout: error rate, latency, readiness failures, booking or payment failure, webhook or queue lag, reconciliation mismatch, a security or privacy defect (`PRODUCTION_READINESS.md` step 8). Thresholds are not yet set (DR-22).
- Users or venues report new wrong behaviour starting at the release time.
- A migration failed, or a migration finished and the application misbehaves on the new schema.
- A planned rollback test in staging is due (release gate).

## Impact and severity
Use `incident-response.md` severity (proposed). Correctness of money, bookings or tenant isolation breaking after a release is **SEV1**: stop the rollout and disable the feature at once. A rollback itself is a risky operation (version skew, schema skew, in-flight payments), so do it deliberately, not in panic.

## Decision: roll back, disable, or fix forward
Choose the least risky option that stops the harm, in this order of preference:
1. **Disable the feature with a flag** (REQ-022) **[when built]**: fastest, no deploy, and keeps data consistent. Use it whenever the change was behind a flag.
2. **Stop or reverse the progressive rollout**: shift traffic back to the previous version while the new one is still partly deployed **[when built]**.
3. **Roll back the application** to the previous version (images pinned by version and digest, as in the project's compose file for local services).
4. **Fix forward** with a small, tested change when rollback is unsafe (see "When not to roll back"). This needs the same approvals as any release.
Record the decision, who made it and why in the incident timeline. **[approval]**

### When not to roll back the application
- **The schema change is not backward compatible with the previous version.** The migration runner is forward-only; it has no down migration and it refuses to run if an applied migration file was changed (`scripts/db.sh migrate` checks a checksum per file). Rolling the code back onto a schema it does not understand can be worse than the bug.
- **The new version already wrote data or events in a new shape** that the old version cannot read (outbox event types or payloads, new states, new columns that old code treats as null), or users have already done irreversible things on the new version (paid, cancelled, confirmed).
- **A security fix is in the release.** Rolling back reopens the hole; prefer a flag or a forward fix and say so.

## Diagnosis
1. **Is the release really the cause?** Compare the start of symptoms with the deploy, flag change, configuration or secret rotation times; check provider status (`provider-outage.md`). Do not roll back for a provider problem.
2. **What changed?** List the release contents: application version for API and worker, migrations applied, flag changes, configuration, dependency changes, event or API contract changes.
3. **Migration status:** which versions are applied (`schema_migrations`), whether each ran to completion (each migration runs in one transaction in the project's runner, so a failed one leaves no partial change), and whether any is destructive.
4. **Version skew:** are the API and worker on the same version? Mixed versions during a rollout are normal, so the previous version must tolerate the new schema and events (see Preconditions).
5. **In-flight work:** holds, payments and queue backlog at the time of rollback (counts only).

## Preconditions that make a rollback possible (checked at release time, not now)
A release is only allowed to go to production if all of these were shown in staging (release gate):
1. **Expand then contract.** The schema change is additive in release N (new nullable columns, new tables, new indexes created in a safe way) and the previous version N-1 runs correctly on it. Removal of old columns or tables happens in a later release, after N is stable, with human approval.
2. **Events and APIs are backward compatible:** consumers ignore unknown event types or fields, producers keep writing what N-1 consumers can read, API changes are additive, and generated clients keep working.
3. **Flags default off and are reversible** by reverting to the previous setting (REQ-022).
4. **The rollback was rehearsed in staging** with data of production-like shape, including the worker, and the evidence is attached to the release.
5. The previous release artefacts (images, configuration, migration set) remain available and pinned.

## Mitigation steps (rollback)
**[approval]** needs the named release approver and, for production, the product owner or delegate; **[destructive]** cannot be undone.
1. **Freeze.** Stop further deploys and migrations. Announce the rollback in the incident channel. Preserve logs, traces and the list of deployed versions before changing anything. Capture evidence of the failure (identifiers and counts only).
2. **Contain first if money or tenant isolation is at risk:** disable the feature or checkout path with a flag, or let readiness fail so traffic is not served by the affected instance, then continue below. **[approval]**
3. **Check compatibility** against the preconditions above for the exact versions involved. If any is unknown, do not roll back the database or the application blindly: ask the engineering lead and consider fix-forward.
4. **Roll back the application:**
   - Worker first or API first? Prefer the order that keeps producers from emitting shapes the remaining version cannot handle: stop or drain the worker, roll back the API, then roll back the worker. Never leave a new-version worker consuming old-version events or the reverse without having checked compatibility. **[when built]**
   - Roll back by redeploying the previous pinned version through the same pipeline, not by editing running instances.
5. **Do not run migrations backwards.** There is no down script. If the schema must change back, write a **new forward migration** that restores compatibility, review it, and apply it with the normal process; destructive steps need human approval. **[approval]** **[destructive]**
6. **Database restore is a last resort** (`database-restore-drill.md`): it loses recent data, reintroduces older state, and needs a reconciliation with the payment provider afterwards. Never restore over the live database without explicit approval. **[approval]** **[destructive]**
7. **Reverse configuration and flag changes** made with the release one at a time, recording each change with before and after values and the reason (T1-AC-122).
8. **Re-validate side effects:** reconcile bookings, payments and ledger written during the bad window; compensate affected users through the approved paths (refund approvals, DR-09); never edit ledger or audit rows. **[approval]**

## Rollback or recovery (if the rollback itself fails)
Stop and escalate to the incident commander rather than improvising. Options in order: re-apply the flag disable, put the service into a safe degraded state (read-only or maintenance with a clear message) **[when built]**, deploy a reviewed forward fix, restore from backup as a last resort. Keep the failed state for analysis; do not delete instances or volumes that hold evidence.

## Verification
- Readiness green; error rate, latency, queue and webhook lag back within normal range for a sustained period, not a single sample.
- Version and schema state recorded: which application version runs on which schema version; the API and worker versions are consistent.
- Synthetic checks pass on the core journeys (search, hold, mock payment, confirmation) in the affected environment **[when built]**.
- Reconciliation shows no unexplained mismatch; no overlapping blocking occupancy; no events stuck or `dead` because of version skew.
- The original symptom is gone and was confirmed by the reporter or by metrics.

## Escalation and communication
Release manager and engineering lead run the rollback; the incident commander owns communication when users are affected. Tell Product, Support and Finance when bookings or payments were affected. Users and venues get approved, factual wording (what was affected, what to do, when the next update comes). Legal joins if personal data or tenant isolation may have been affected.

## After the event
1. Incident record in `docs/OPERATIONS/INCIDENTS/` with the release identifiers, timeline, detection time, decision, rollback time and data corrected.
2. Fix the cause with a test tagged with the affected T1-AC IDs, and fix the process gap: a missing gate, an untested rollback, a flag that did not exist, a threshold that was not alerting.
3. Decide whether the failed release is re-attempted, with what change, and keep the version record.
4. Update this runbook and add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs a staging environment, a deployment pipeline, a flag, and at least one expand-only migration: deploy N, roll back to N-1 while the worker runs, confirm N-1 tolerates the new schema and events, then repeat with the flag |

## Open points
- Hosting, deployment tooling, environments and the progressive-rollout mechanism (ADR-005, DR-15, DR-03).
- Feature-flag system and its default behaviour (REQ-022).
- The documents disagree: ADR-015 chooses forward-only migrations, while `DATABASE_DESIGN.md` says every migration is reversible or documents a recovery plan. Decide one rule (this runbook assumes forward-only, plus an expand-then-contract discipline).
- Rollback thresholds, SLOs and alerts (DR-22), and who may approve a production rollback and a flag disable at night (DR-16).
- Policy for outbox event compatibility and the worker's handling of unknown event types, which is not defined yet (DR-54).
- A maintenance or read-only mode does not exist and is not designed.
