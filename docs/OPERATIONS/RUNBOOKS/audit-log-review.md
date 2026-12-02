# Runbook: audit log review

- **Owner (role):** Security lead (proposed); reviewers are independent of the actions they review; no named people yet
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is **no audit table, no audit write path, no audit search, no privileged actions to audit and no production**: the repository has only `organizations` and the outbox and inbox tables, and no identity system (DR-04). Nothing here has been followed. The queries and event names below are **proposals**, taken from requirements, not from code.
- **Related alerts, requirements and ADRs:** REQ-021 (T1-AC-064 append-only audit events, T1-AC-110 failed audit write rolls the action back, T1-AC-111 application role cannot update or delete, T1-AC-116 reads and exports are audited, T1-AC-066 log hygiene; OD-4 integrity, OD-5 tenant-visible scope), BR-017, REQ-001 (T1-AC-004 role changes audited), REQ-022 (T1-AC-069, 117, 118 elevation; T1-AC-122 flag and setting changes; T1-AC-120 conflict of interest), REQ-007 (T1-AC-134 refund approver differs from requester), DR-24 (audit integrity and visibility), DR-16 (approvals), DR-21 (retention), `tenant-data-exposure.md`, `incident-response.md`, `data-retention.md`, `secret-rotation.md`.

**Status.** Review cadence, sampling rules, thresholds for "unusual", who the reviewers are and how long evidence is kept are **not decided** (DR-24, DR-16, DR-21, DR-22) and are left blank rather than invented. Items marked **[when built]** need components that do not exist. Audit events hold identifiers and references, not personal data payloads (REQ-021); this runbook must keep it that way: **never copy audit contents, personal data or secrets into tickets, chat or review notes**, only event identifiers, counts, time windows and conclusions.

## When to use this
- **Scheduled review** of privileged and financial activity (cadence to be set; proposed: at least before launch and then regularly).
- **Event-driven review:** an incident, a security or fraud signal, a complaint, an elevation or approval that looks unusual, a departing employee, a regulator or audit request, or a vendor exit (`vendor-offboarding.md`).
- **Control check:** confirming that audit coverage and integrity still work (after a release, a migration or a permission change).
- **Responding to a request** for audit data by a tenant or authority (see "Requests for audit data").

## Impact and severity
The audit log is the evidence base for every other runbook, so its gaps matter as much as its contents. A **missing, altered or unwritable audit trail for a covered action** is a security defect and is treated as at least SEV2 (proposed; severity levels are not approved, DR-22), SEV1 if tampering is suspected. Reading the log is itself a privileged act that must be justified and recorded (T1-AC-116).

## Principles
1. **Independence.** A person never reviews their own actions, their team's approvals alone, or an incident they handled; reviewers rotate. A reviewer linked to the party under review is replaced (REQ-022, T1-AC-120).
2. **Least access.** Only roles named in the permission matrix read audit data; tenants see only their own events if and as decided (OD-5). Cross-tenant audit access is denied (REQ-021 §8).
3. **Review is evidence too.** Each review writes its own record: who, when, scope, method, findings and decisions; the access it needed is audited (T1-AC-116).
4. **Verify the log before trusting it.** A clean review of an incomplete log proves nothing, so check coverage and integrity first.
5. **Findings are handled, not filed.** Every finding gets an owner, a severity, a decision and a due date; suspected exposure follows `tenant-data-exposure.md`, security incidents follow `incident-response.md`.
6. **No retaliation, no assumptions.** Unusual does not mean wrong; ask the actor and the approver for the reason through the proper channel before drawing conclusions.

## Preparation
1. **Confirm authority and scope** in writing: who is reviewing, the period, the action classes and tenants in scope, and the reason. Record the approver. **[approval]**
2. **Get the right access** through the approved process (time-boxed, read-only, audited). Never use another person's credentials or shared accounts. **[when built]**
3. **Prepare the coverage list:** the minimum audited action classes proposed in REQ-021 §5. Once the list is approved, the review follows the approved list.

## Step 1: verify coverage and integrity (the log itself)
1. **Coverage:** for each audited action class, confirm events exist for known recent actions (for example a refund or a flag change made in staging with a synthetic account) and that every covered endpoint emits an event (the coverage test, REQ-021 test cases). A class with no events over a period in which the action happened is a defect. **[when built]**
2. **Write failures:** a covered privileged action whose audit write fails must roll back (T1-AC-110). Check the metric or alert for audit write failures (REQ-021 telemetry: alert on any) and review each one: was the action blocked, and was it retried correctly?
3. **Continuity:** look for gaps in the event sequence or timestamps, clock anomalies, and time windows with no events at all during known activity. If hash chaining or external immutable storage is adopted (OD-4), verify the chain or the external copy; otherwise rely on database permissions and backup-level protection and say that this is the weaker control.
4. **Permissions:** confirm the application role has INSERT and SELECT only on audit tables and cannot update or delete (T1-AC-111) by a controlled negative test in a non-production environment; confirm no application path edits audit rows.
5. **Reads and exports:** confirm audit reads and exports are themselves recorded with the reader, filters and time (T1-AC-116).
6. **Log hygiene:** sample audit events and application logs for personal data, secrets or payloads that should not be there (T1-AC-066); canary values should not appear (T1-AC-115).
Record the result of each check. If any fails, **stop and treat it as a finding** before reviewing content.

## Step 2: review activity (content)
Work through the covered action classes (REQ-021 §5 proposed list). For each, define "expected" first from tickets, approvals and the authorization matrix, then compare. Examples of questions, not thresholds:
| Class | Questions |
|---|---|
| Role and grant changes (T1-AC-004) | Does every grant of a privileged role have a request, an approver and a reason? Any self-grants, dormant accounts regaining rights, or grants to departed staff? Is MFA satisfied for privileged roles (T1-AC-076)? |
| Support elevation (T1-AC-069, 117, 118) | Does every elevation have a reason, scope, approver and expiry? Did actions stay within scope and read-only limits? Were there denied writes or expiry denials worth explaining? Was the same person elevating repeatedly or into tenants they have an interest in? |
| Venue approval, suspension, reinstatement | Was the reviewer independent of the venue (T1-AC-083, 120)? Are reasons recorded? Any suspensions without notification? |
| Price, fee and commission changes | Are versions and approvers recorded (BR-018)? Any changes effective immediately without the expected approval? |
| Refunds, payouts, settlement adjustments, ledger compensations | Does each refund above the threshold have an approver different from the requester (T1-AC-134)? Any repeated small refunds that stay under a threshold? Payouts to unusual beneficiaries or after a recent change of beneficiary? Compensating entries without a linked original? |
| Published-result corrections and draw changes | Is each change after publication approved, reasoned and notified? |
| Data exports and DSR handling | Who exported what class of data, for which tenant and reason? Were exports and DSRs approved and completed within deadlines (REQ-021)? |
| Feature-flag and system-setting changes (T1-AC-122) | Before and after recorded, actor and reason present, changes outside release windows? |
| Webhook and other secret rotations | Did each rotation follow `secret-rotation.md` and have an event? Any rotation without a ticket? |
| Failed cross-tenant access | Counts, sources, repeated attempts by one actor or token, any success following failures? (this feeds `tenant-data-exposure.md`) |
| Audit reads by staff | Who read or exported audit data and why? |
Use counts, time windows and event identifiers; follow up individual events only when a question needs it, and access them through the audited path.

## Step 3: handle findings
1. **Classify:** control failure (audit gap or integrity), policy violation, suspected misuse or fraud, suspected exposure, false alarm, or improvement.
2. **Contain if needed** through suspension, revocation or elevation expiry (REQ-022) **[approval]**; preserve evidence first (`incident-response.md`).
3. **Ask for the reason** from the actor and approver through a recorded channel; compare with the ticket trail.
4. **Decide and record:** no action, coaching, access change, process fix, incident, report to Legal or HR, or report to an authority (Legal decides). Each with an owner and a due date.
5. **Do not edit or delete anything** in the audit log to resolve a finding; corrections are new events with a reason.

## Requests for audit data
- **Tenant requests** for their own history: allowed only within the approved tenant-visible scope (OD-5), scoped by tenant, through the audited export path with an expiring link; never include other tenants or internal staff identities beyond the approved level. **[policy needed]**
- **Authority, audit or legal requests:** route through Legal before releasing anything; apply minimisation; record who approved and what was released.
- **Data subject requests** that include audit data follow the retention and DSR rules (`data-retention.md`): audit rows are not deleted; personal fields are minimised per policy.

## Rollback or recovery
A review changes nothing in the audit log. If a review step caused a side effect (for example an access grant), revoke it. If a control failure was found (missing events, gap, write failures), fix forward with a reviewed change and a regression test; if the log was altered or lost, follow `incident-response.md` and `database-restore-drill.md` for recovery, with approval.

## Verification
- The review record exists: scope, period, reviewer, access used, checks run, findings, decisions and due dates, with no personal data.
- Step 1 checks passed or their failures are tracked findings.
- Every finding has an owner and a date; critical ones are escalated.
- The reviewer's own access was audited and has expired.
- Coverage gaps found now have a test added (tagged with T1-AC-064, 110, 111 or 116 as applicable).

## Escalation and communication
Escalate to the Security lead and the incident commander for suspected tampering, misuse by a privileged user, or evidence of exposure; to Legal for authority requests and any reporting decision; to the manager of the person concerned only through the approved process. Do not discuss findings outside the need-to-know circle. Notify tenants only with approved wording.

## After the event
1. File the review record and findings tracker; keep the retention period of the review records aligned with the audit retention decision (DR-21).
2. Improve coverage and detection: add events, alerts (for example on failed cross-tenant access, elevations without a ticket, refunds just below a threshold) and tests; update the authorization matrix if it was wrong.
3. Update this runbook and add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs the audit table, write path, search and at least three covered action classes in staging with synthetic accounts: run Step 1 including a negative permission test, make a deliberate out-of-policy action (for example a self-approved refund) and confirm that Step 2 finds it |

## Open points
- DR-24 and REQ-021 OD-4: hash chaining or external immutable storage; OD-5: tenant-visible audit scope; admin access network restrictions.
- The final covered-action list, event schema, search and export tool, and the review cadence, sampling method and reviewer roster.
- DR-16: approval thresholds and dual control that the review checks against.
- DR-21: retention of audit events and review records; legal basis for staff monitoring (employment law and PDPA aspects are for Legal).
- DR-22: severity and alert thresholds for audit write failures and anomalies.
- Reviewer independence is hard with a very small team; record that risk and consider an external reviewer.
