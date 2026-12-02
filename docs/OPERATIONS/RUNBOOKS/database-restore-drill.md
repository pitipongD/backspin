# Runbook: database backup restore drill

- **Owner (role):** DevOps (proposed; no named owner yet)
- **Last rehearsed (date, environment, result):** 2026-12-02, **local Docker only** (not staging): logical dump of the local synthetic database restored into a scratch container; schema, row-level security and privilege checks matched the source. The tables held no rows, so no data comparison was made, and no production-like backup, WAL archive or point-in-time recovery (PITR) was exercised. See "Rehearsal log".
- **Related alerts, requirements and ADRs:** REQ-024 (T1-AC-073, T1-AC-139, T1-AC-141), DR-22 (RPO/RTO), DR-15 and ADR-005 (hosting; decides the real backup mechanism), ADR-013 (RLS), `docs/OPERATIONS/DECISION_REGISTER.md`.

**Status:** Draft. The target numbers below are the **proposed** working targets from REQ-024 OD-1 (RPO 15 minutes, RTO 4 hours), not approved. The production backup tooling is undecided because hosting is undecided (DR-15), so steps marked "platform" must be replaced with the chosen provider's procedure before this runbook is trusted. Per `RUNBOOKS/README.md`, it is only trusted after someone has followed it in staging.

## When to use this
- Scheduled drill (proposed: at least once before launch and then on a regular schedule set by DR-22) to measure achieved RPO and RTO.
- A backup failure alert (T1-AC-141) fired and the last good backup must be proven restorable.
- A real recovery is needed. For a real incident, stop at "Mitigation steps" step 1 and follow the incident process instead; this runbook then provides the restore commands only.

## Impact and severity
A drill runs in an isolated environment and must have **no effect** on production traffic. A failed or slow drill is a defect with an owner and a date, not a closed ticket (REQ-024 §6); severity definitions do not exist yet (DR-22), so classify by hand and record the reasoning.

## Diagnosis
Before starting, record (identifiers and timestamps only, never data):
1. Time of the latest successful backup and its identifier; time of the latest archived WAL or equivalent (platform).
2. Source database version (PostgreSQL 18 per ADR-015) and the migration versions applied (`schema_migrations`).
3. Backup size and the retention window.
4. The agreed RPO and RTO for this drill (proposed 15 minutes and 4 hours).

## Mitigation steps (the drill)
Mark: **[destructive]** needs human approval; **[platform]** depends on the hosting decision.
1. Declare the drill: owner, start time, environment, and that the target is an isolated restore environment. **Never restore over the live database. [destructive if done]**
2. Choose the recovery point: the latest backup, or, if PITR exists, a chosen timestamp **[platform]**. Write the chosen timestamp down; this is the reference for measuring RPO.
3. Create an isolated environment: separate network, no route to the payment provider, notification providers or any production service, and no real credentials. Use the same PostgreSQL major version and the same image or build as production.
4. Fetch the backup into the isolated environment through the approved, access-controlled path. Backups hold personal and financial data (classes in `DATA_CLASSIFICATION.md`): restrict access, never copy to a laptop or a shared folder, and delete the restored copy when the drill ends.
5. Start the stopwatch for RTO at the moment the recovery decision is made (step 2), not when the restore command starts.
6. Restore. Platform-neutral logical procedure (what was rehearsed locally):
   - roles first: restore the cluster's global objects **without password hashes** (`pg_dumpall --globals-only --no-role-passwords` at backup time), **skipping the role the new cluster was bootstrapped with**. Loading the whole file stops at the first `CREATE ROLE` for an existing role and silently leaves later roles missing; this happened in the first local attempt;
   - create an empty database, then `pg_restore --exit-on-error` from a custom-format dump;
   - set login passwords for runtime roles from the environment's secret store, never from the backup.
   For a physical backup with PITR, use the provider's restore procedure instead **[platform]**.
7. Verify (see Verification). Stop the stopwatch when verification passes.
8. Compute achieved RPO and RTO (see below), write the report, and open a tracked remediation item for every shortfall (T1-AC-139).
9. Destroy the isolated environment and its restored data. Confirm that no copy remains in scratch locations. **[destructive: only the drill environment]**

## Rollback or recovery
The drill changes nothing in production, so it needs no rollback. If the drill itself breaks the isolated environment, destroy it and start again. If a real recovery is under way and the restore fails, do not retry on the live database; escalate immediately and keep the failed attempt's logs.

## Verification
All checks run against the restored database, using identifiers and counts only:
1. Migration list: `schema_migrations` versions and checksums equal the source (the migration runner records a SHA-256 per file).
2. Row-level security: `relrowsecurity` and `relforcerowsecurity` per tenant-owned table and the count of policies equal the source (ADR-013). A restore that loses a policy is a security defect.
3. Roles: runtime roles exist, are not superuser, and do not bypass RLS; grants on privileged tables (for example the outbox) equal the source.
4. Data: row counts per table equal the source at the recovery point; ledger totals balance and the audit chain or append-only checks pass, once those tables exist. Compare counts and checksums, never print rows.
5. Application smoke test against the restored database in the isolated environment: readiness check passes, one synthetic tenant-isolation test fails closed.
6. The existing SQL tests (`scripts/db.sh test`) were not run against the restored copy in the first rehearsal because the script targets the fixed local container name; adapt it before relying on it.

**Computing the objectives**
- Achieved **RPO** = (time of the last committed transaction in the source at the moment of the simulated loss) − (newest transaction present in the restored database). For a logical dump this is the time since the backup started; for PITR it depends on WAL archive lag.
- Achieved **RTO** = (time verification passed) − (time the recovery decision was made).
- Compare with targets and record "met" or "missed" with the numbers. A pass of the backup job alone is not a pass of the drill.

## Escalation and communication
Drill: notify the owner and DevOps before and after. Real recovery: follow the incident process (severity per DR-22 once defined), tell the product owner, and prepare user messaging with Product and Legal if personal data may be affected (notification duties, DR-21, are undecided and need Legal).

## After the event
- Write the drill report in `docs/OPERATIONS/INCIDENTS/` (or the drill-report location chosen later), with date, environment, versions, recovery point, RPO, RTO, findings and remediation items.
- Add a line to "Rehearsal log" below and update "Last rehearsed" at the top.
- Add or adjust alerts (T1-AC-141) and tests for anything the drill exposed.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| 2026-12-02 | Local Docker (digest-pinned PostgreSQL 18 image), synthetic data, scratch container on the same machine | `pg_dump -Fc` of the local database and `pg_dumpall --globals-only --no-role-passwords`; restore into a fresh container; compared migrations, RLS flags, policy count, roles and grants as one checksum | **First attempt failed to restore the policies** because the globals file was loaded with stop-on-error and aborted at the bootstrap role, so `tennisone_worker` was never created and `CREATE POLICY ... TO tennisone_worker` failed. After skipping the bootstrap role the restore succeeded and the checks matched the source. Tables held no rows, so no data comparison. Times of one to two seconds are for an empty database on a laptop and say nothing about real RPO or RTO. Not rehearsed: PITR, encrypted backups, restore from remote storage, backup retention, access control to backups, the application smoke test. Scratch container and dump files were deleted afterwards |

## Open points
- Backup mechanism, encryption, storage location and retention depend on DR-15 and ADR-005; retention periods per data class depend on DR-21.
- RPO and RTO values and the drill frequency depend on DR-22.
- Who may approve a restore into production and who holds the keys is not decided (relates to DR-16 and DR-24).
- Backups contain personal data: whether a restored drill copy may exist at all outside the production data region needs Legal (DR-15, DR-21).
