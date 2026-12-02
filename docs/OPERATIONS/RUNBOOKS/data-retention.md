# Runbook: data retention, deletion and legal hold

- **Owner (role):** Data protection owner (not yet named, DR-21) with Engineering for the job and Legal for the schedule
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no retention job, no `retention_policies` or `legal_holds` table, no `audit_events` table, no DSR workflow and no personal data in the system yet; the repository holds only `organizations` and the outbox and inbox tables. Nothing here has been followed or tested.
- **Related alerts, requirements and ADRs:** REQ-021 (T1-AC-065, T1-AC-112, T1-AC-114, T1-AC-113, T1-AC-115, `retention.applied` event), BR-017, `DATA_CLASSIFICATION.md` (classes C0 to C3 and per-table retention column), ADR-007 (processed outbox rows pruned, dead rows kept until resolved), AGENTS.md (no hard deletion of financial records, published results, audit records or legally retained data), DR-21 (privacy programme and retention schedule, open), DR-24 (audit integrity), REQ-021 OD-3 and OD-6, `database-restore-drill.md`, `incident-response.md`.

**Status.** **No retention period is decided anywhere** (DR-21, REQ-021 OD-6, `BUSINESS_RULES.md` BR-017 marks them configurable with no initial value). This runbook therefore states procedure only and **never a number of days or years**; periods come from the approved schedule after qualified Thai legal review. It does not give legal advice or interpret statutes. Items marked **[when built]** depend on components that exist only as requirements. This file contains no personal data and must stay that way, including in tickets and run logs.

## When to use this
- A scheduled retention run is due, has run, or failed or produced an unexpected count.
- A data subject request (access, correction, deletion, restriction) arrives (T1-AC-065, T1-AC-112).
- Legal needs to place or lift a hold (litigation, investigation, regulator request, an open incident).
- The retention schedule changes, or a new table or data class is added.
- Data was deleted that should not have been, or kept that should have been removed.
- Storage growth suggests a table (outbox, logs, webhook bodies, search logs) is not being pruned.

## Impact and severity
Over-retention creates privacy and breach exposure; over-deletion destroys legally required records, evidence for disputes and incident investigations, and cannot be undone except from a backup. Treat **deletion of protected records or deletion during a legal hold as SEV1** (proposed; severity is not approved, DR-22) and use `incident-response.md`. Routine retention failures are SEV3 until they threaten a deadline.

## Principles
1. **The schedule decides, not engineering.** Periods, legal bases, exceptions and the choice between deletion, anonymisation and pseudonymisation are set by Legal and the data protection owner (DR-21, REQ-021 OD-3), per data class, and recorded with an approver.
2. **A legal hold always wins.** Any run, DSR or manual deletion skips records under hold (T1-AC-114).
3. **Never hard-delete protected categories:** financial and ledger records, published results, audit records, and legally retained data (AGENTS.md). The application role cannot delete ledger or audit rows (T1-AC-111 for audit; REQ-007 T1-AC-132 for the ledger). Personal fields inside them are minimised or pseudonymised per policy and the exception is recorded (T1-AC-112).
4. **Dry-run first, then run, always logged.** Every run records class, rule version, counts deleted or anonymised, counts skipped for hold, and outcome, with no personal data in the log (T1-AC-114, T1-AC-066).
5. **Backups are part of retention.** Data deleted from the live database may persist in backups until they expire; the backup retention and the handling of restores must be consistent with the schedule (see "Backups" below).
6. **Least destructive first.** Prefer restriction, access removal or anonymisation to deletion when a rule allows it, and say so in the record.

## Diagnosis
Use identifiers, classes and counts only.
1. **Which data class and rule version is involved?** Look up the class (`DATA_CLASSIFICATION.md`) and the approved rule **[when built]**. If no approved rule exists for the data, **do not invent one and do not delete**: record it as a schedule gap for Legal.
2. **Scheduled run problem:** check the run log for the last successful run, rows eligible, rows processed, rows skipped for hold, errors. Compare with the previous run for an unexplained jump (a sudden large count is a red flag, not a success).
3. **Check legal holds before anything else:** list active holds covering the class, tenant or subject **[when built]**; confirm each has an owner, a reason code (no case details) and a review date.
4. **DSR:** confirm identity verification was completed, the request type, deadline clock and which modules hold the person's data (REQ-021 flow). Locate data by identifier across modules; do not export it into the ticket.
5. **Over-retention or unbounded growth:** find the table or sink (outbox `processed` rows, logs, search logs, webhook raw bodies, notification content, exports, backups) and compare age distribution against the rule.
6. **Possible mistaken deletion:** establish the window, class, rule version, counts and whether any held or protected record was affected, from the run log and audit events **[when built]**.

## Mitigation steps
Safe-first. **[approval]** needs a named human decision recorded (data protection owner or Legal). **[destructive]** cannot be undone except from backup.
### A. Scheduled retention run
1. Confirm the approved rule version and that holds are loaded. Run in **dry-run** mode and review counts against expectation, including zero-protected-records and zero-held-records checks. **[when built]**
2. Obtain approval for runs that delete more than the usual volume or touch a class for the first time. **[approval]**
3. Run for real; verify the run log shows counts equal to the dry-run (within the expected drift) and the `retention.applied` event was emitted.
4. If the run fails midway, do not repeat it blindly: confirm it is idempotent and safe to resume, otherwise escalate. Never delete rows by hand to "finish" the run. **[destructive]**
### B. Data subject deletion or correction request
1. Verify identity through the approved process; do not accept unverified requests. Record the legal basis and the deadline.
2. Evaluate retention obligations per module. For each data set decide: erase, anonymise, pseudonymise or retain with an exception, using the schedule. Records inside financial, audit or legal-hold sets are **minimised, not erased**, and the exception and basis are recorded (T1-AC-112). **[approval]**
3. Execute through the supported workflow **[when built]**, then verify with a search across modules that remaining personal fields are only those allowed by the recorded exceptions.
4. Respond to the requester with the outcome, including what was kept and why, in wording approved by Legal. Record the outcome (T1-AC-065).
### C. Legal hold
1. Legal requests a hold in writing with scope (subject, tenant, class, period) and a reason code. Record the owner and the review date. **[approval]**
2. Apply the hold **before** the next retention run; verify with a dry-run that the held records are skipped. Holds suspend DSR erasure for the held scope as well.
3. Lift a hold only on Legal's written instruction; the next run then applies the normal rule. **[approval]**
### D. Changing the schedule or adding a data class
1. A change needs an approved change record naming the approver (`docs/OPERATIONS/CHANGE_RECORDS/`), the legal basis, the old and new rule versions and the affected classes. Lengthening is easy; shortening deletes data and needs the dry-run counts first. **[approval]**
2. Update `DATA_CLASSIFICATION.md` and the register of configurable values; add tests for the class (T1-AC-114).
### E. Deleted or kept wrongly
1. **Deleted wrongly:** stop further runs, preserve logs, and follow `incident-response.md`. Recovery is only from backup (`database-restore-drill.md`): restore into an isolated environment, extract the minimum needed, and re-insert through an approved, audited path. Never restore over the live database. Legal decides whether restored personal data must be re-deleted afterwards because the subject had asked for deletion. **[approval]**
2. **Kept wrongly (over-retention):** fix the rule or the job, run a corrective dry-run and run, and check whether the over-retention is itself a notifiable event (Legal decides).

### Backups
- Backups contain data already deleted from the live database. The schedule must state how long backups live and what happens to a **restored** copy: a restore must not silently resurrect data that was erased on request or by schedule. A common approach is to keep a log of erasures and re-apply it after a restore; this is **not designed here** and is an open point (REQ-021 OD-3, DR-15, DR-21).
- Backup expiry is part of the retention job's evidence; record the expiry mechanism of the chosen hosting once ADR-005 is decided.

## Rollback or recovery
Retention deletion is not reversible except from backup, so the controls are the dry-run, the hold check and the approval step. If a run was wrong, follow E.1. If a rule change was wrong, restore the previous rule version, re-run a dry-run and record it.

## Verification
- Run log counts match the dry-run, protected categories untouched, held records skipped, `retention.applied` emitted.
- For a DSR, a cross-module search shows only the allowed remainder, and the exception record exists.
- Canary check (T1-AC-115): synthetic personal values placed in test data are gone after a test run and absent from logs.
- Storage growth for the affected sink returns to the expected trend.
- No ledger, audit, published result or held record was deleted (check with counts before and after).

## Escalation and communication
Escalate to the data protection owner and Legal for: any exception, any hold, any deletion that touches protected categories, any DSR near its deadline, and any mistaken deletion or over-retention. Do not communicate with data subjects, regulators or tenants about retention or deletion except through the approved wording. Notification duties after a wrongful exposure or loss are for Legal and are not stated here.

## After the event
1. Record DSR and incident outcomes in their registers, with identifiers only. For a mistaken deletion, write an incident record in `docs/OPERATIONS/INCIDENTS/`.
2. Fix the gap: schedule, job, test or dashboard. Add tests tagged with T1-AC-112 or T1-AC-114 where behaviour changed.
3. Update `DATA_CLASSIFICATION.md` and this runbook; add a row to the rehearsal log.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs the retention job, `retention_policies` and `legal_holds`: run a dry-run and a run on synthetic data with a held record, a protected ledger-like record and a canary personal value; then a table-top DSR with Legal |

## Open points
- DR-21 and Legal: retention period per data class (including tax and financial records, notifications, search logs, webhook bodies, minors' data), DSR types and timelines, the data protection owner and who answers requesters.
- REQ-021 OD-3: pseudonymisation versus crypto-shredding for personal data inside retained records; whether erasure must reach backups.
- Backup lifetime and a way to re-apply erasures after a restore (DR-15, ADR-005).
- DR-24: audit integrity, which interacts with minimising personal fields inside audit events.
- No retention job, hold mechanism, DSR tool or outbox pruning exists; ADR-007 says processed outbox rows are pruned after a configured period and dead rows are kept until resolved, but no pruning code exists today.
- Minors' data retention depends on ADR-011.
