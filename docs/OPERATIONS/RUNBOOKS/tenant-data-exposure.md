# Runbook: suspected tenant data exposure

- **Owner (role):** Security lead with the incident commander (proposed; no named owners)
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no production, no identity system, no audit log table and no tenant-owned data besides `organizations`, so none of this has been followed. The RLS check queries below were **not run** for this draft.
- **Related alerts, requirements and ADRs:** ADR-013 (tenant isolation and RLS), BR-001, REQ-001 (T1-AC-003), REQ-017 (T1-AC-055), REQ-021 (T1-AC-064, 066, 110, 111, 115, 116), REQ-022 (support elevation, T1-AC-117 and 118), REQ-019 (T1-AC-059 and 184 report scoping, T1-AC-182 export links), `docs/SECURITY/THREAT_MODEL.md` (T-07, T-10, T-11), `docs/SECURITY/DATA_CLASSIFICATION.md`, DR-21 (privacy and breach handling), DR-24 (audit integrity), `incident-response.md`.

**Status.** This is a specialised companion to `incident-response.md`; start there for roles, severity and the timeline, and treat any suspected exposure as **SEV1 until proven otherwise** (proposed; severity is not approved, DR-22). Breach-notification duties and deadlines are **not stated here**: they need qualified counsel (DR-21, REQ-021 OD list). Items marked **[when built]** refer to controls that exist only as requirements today. This runbook contains no secrets or personal data and must stay that way, including in tickets, chat and screenshots.

## When to use this
- A user, venue, organizer or staff member reports seeing another tenant's data (bookings, customers, pricing, reports, documents, notifications).
- An authorization or tenant-escape test fails, or a code review or scanner finds a path that skips tenant checks.
- A report, export, search result, notification, log line or public page contains data from the wrong tenant, or C2/C3 data that should not be there (T-11, T1-AC-066).
- Support elevation or an admin tool is suspected of being used outside its scope (T-10).
- An export link or backup is believed to be accessible to someone it should not be.
- Also use it for an **unexpectedly empty result** after a database change: RLS misconfiguration can fail closed with empty results rather than errors (ADR-013), which hides outages, and can also mean a role changed.

## Impact and severity
Exposure of C2 (confidential personal or commercial) or C3 (restricted: financial, credentials, identity documents, minors, audit) data (`DATA_CLASSIFICATION.md`) to the wrong tenant or the public is potentially a personal-data breach and a contractual breach with venues. Severity and communication follow `incident-response.md`. Minors' data and anything C3 raises the urgency.

## Diagnosis
Principle: **establish scope with identifiers and counts, without reading the exposed data yourself and without reproducing the leak against real tenants.** Reproduce only with synthetic tenants in a non-production environment.

1. **Record first awareness** (time, source, who) in the incident timeline. Legal deadlines usually run from it.
2. **Classify the pathway,** because containment depends on it:
   | Pathway | Typical cause | First containment |
   |---|---|---|
   | API reads or writes by resource ID | Missing service-layer check, trusted client tenant or ID (T-07, T-08) | Disable or restrict the endpoint |
   | Database layer | RLS disabled or policy missing, application connecting as owner or with `BYPASSRLS`, a worker role with a blanket bypass | Fix the grant; stop the affected component |
   | Read models, search index, reports, exports | Unscoped query, filter applied after the fact (T1-AC-184), index holding unpublished data (T-11) | Take the read model offline and rebuild from source |
   | Notifications and logs | Personal data in templates or logs (T1-AC-055, T1-AC-066) | Disable the template or sink; purge per policy with Legal's hold |
   | Support or admin access | Elevation not expiring or not scoped (T-10, T1-AC-117) | Revoke elevation; suspend the account |
   | Links, files, backups | Export link not expiring or guessable (T1-AC-182), storage ACL too open | Revoke or rotate links and storage credentials |
3. **Check the database isolation controls** (read-only, as a privileged operator role; identifiers only). Examples written from migrations 0001 and 0002, not run for this draft:
   ```sql
   SELECT relname, relrowsecurity, relforcerowsecurity FROM pg_class
   WHERE relkind='r' AND relnamespace='public'::regnamespace ORDER BY 1;
   SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname LIKE 'tennisone%' ORDER BY 1;
   SELECT tablename, policyname, roles FROM pg_policies ORDER BY 1,2;
   ```
   Expect: every tenant-owned table has RLS enabled and forced; runtime roles are neither superuser nor `BYPASSRLS`; the application does not connect as the table owner. Compare with the migration source, not memory.
4. **Find who saw what:** from audit events (T1-AC-064, T1-AC-116) **[when built]** and access logs by correlation ID, establish the time window, the actor or token, the endpoints and the number of distinct records and tenants affected. Do not export row contents; counts and record IDs only. If audit writes failed, privileged actions should have rolled back (T1-AC-110); check that they did.
5. **Determine the data classes involved and whether minors, financial or identity data are included.** If this cannot be established, assume the highest class.
6. **Decide whether this is ongoing:** is the defective path still reachable now? That drives how fast containment must be.

## Mitigation steps
Safe-first. **[approval]** needs a named human decision in the timeline. **[destructive]** cannot be undone.
1. Open or join the incident (`incident-response.md`); assign Security lead, IC and a scribe. Bring in Legal immediately when personal data may be involved. **[approval]**
2. **Contain the pathway** from the table above using the least destructive control: feature flag, disabling the endpoint, taking the read model offline, expiring links, revoking sessions or elevation, suspending an account (REQ-022). Do **not** rely on "it's hard to guess". Containment that blocks legitimate use is acceptable and should be stated to users.
3. **Preserve evidence** before deleting or fixing anything: export logs and audit events for the window to access-controlled storage, record the code and migration versions deployed, take database snapshot references. Do not clean up the exposed data until Legal agrees; deleting it can destroy evidence and break retention duties. **[destructive]**
4. **Do not ask affected tenants to send you the leaked data** and do not paste it anywhere. Ask for record IDs, screenshots without personal data, or a time and action.
5. **Fix at both layers** (ADR-013): the service-layer check and the database policy. A fix at one layer only is incomplete.
6. **Prove the fix before reopening:** run the tenant-escape suite twice, once with RLS only and once with service checks only, over every ID parameter and nested resource (T1-AC-003); add a regression test for this exact path, tagged with the T1-AC IDs. Test with synthetic tenants only; never against production data.
7. If credentials, tokens or keys were exposed, rotate them and revoke sessions (see the credential playbook in `incident-response.md`).
8. If other tenants' data may have been written or altered (not only read), treat integrity as a second incident: compare against audit and ledger, and correct only by compensating, audited changes. **[approval]**

## Rollback or recovery
Reopen contained pathways one at a time after verification, with monitoring on the endpoint and on cross-tenant denials. If a database restore is considered, follow `database-restore-drill.md`, remembering that a restore can reintroduce the defect and loses recent data. **[approval]**

## Verification
- The defective path is unreachable by an unauthorised tenant, shown by a failing-closed test at the service layer **and** at the database layer, and by a negative control (disable one layer and see the test fail).
- Access logs after the fix show no further cross-tenant reads for the affected endpoint or read model.
- Read models and exports were rebuilt from source and re-scanned with the canary approach (T1-AC-115) for leakage.
- RLS flags, roles and policies match the migration source.
- The list of affected tenants and data subjects is complete according to the audit and log analysis, and its basis is written down.

## Escalation and communication
- **Internal:** per `incident-response.md` cadence; keep the circle small because the content is sensitive.
- **Affected tenants and users:** wording approved by Product and Legal; say what happened, what data classes, what was done and what to do, without personal data of other parties. Do not promise outcomes before the scope is known.
- **Regulator and others:** **whether, when and how to notify the Thai data protection regulator, data subjects, payment providers or card schemes is decided by Legal on the facts; this runbook deliberately gives no deadline.** Keep a record of the decision and its reasoning.
- **Providers:** inform processors whose systems were involved through the channel in their agreement (not yet known).
- **Public statements:** only through the designated spokesperson with Legal review.

## After the event
1. Incident record in `docs/OPERATIONS/INCIDENTS/` with the timeline, pathway, data classes, counts of tenants, users and records (no names), containment time, time to fix and the notification decisions.
2. Add the regression test and, where possible, a detection: an alert on cross-tenant denials, a test that fails if a new tenant-owned table lacks `organization_id`, composite foreign keys, RLS or a policy (ADR-013 schema review).
3. Review adjacent code for the same pattern (the same helper, the same missing check); update `THREAT_MODEL.md` and `AUTHORIZATION_MATRIX.md` if the matrix was wrong.
4. Blameless review with tracked prevention tasks; update this runbook and add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First exercise should be a table-top with Security and Legal using a scenario such as "export link works for another tenant", then a technical drill in a non-production environment with two synthetic tenants once identity (DR-04) and a second tenant-owned table exist |

## Open points
- DR-04 (identity): without it, tenant context derivation, session revocation and token rotation cannot be written down.
- DR-21 and Legal: breach-notification process, deadlines, retention of evidence and what may be told to tenants.
- DR-24 and REQ-021: audit integrity and whether tenants can see their own access history; today no audit table exists, so step 4 of Diagnosis cannot be done.
- DR-16 and REQ-022 OD-2 to OD-4: who may suspend accounts and grant or end elevation during an incident.
- ADR-013 open points: the cross-tenant write policy for tournament court use and the pooler's effect on `SET LOCAL` context.
- Detection: there is no alerting on cross-tenant denials or unusual per-tenant access volumes yet (REQ-024, DR-22).
