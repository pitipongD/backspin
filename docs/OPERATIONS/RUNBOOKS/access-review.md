# Runbook: periodic access review (who can do what)

- **Owner (role):** Security lead (proposed); system and role owners attest for their own areas; no named people yet
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no identity system (DR-04), no `role_grants` table, no production, no cloud or CI accounts, no secret manager and no staff beyond the developer. The only access that exists today is on the local developer machine. Nothing here has been followed.
- **Related alerts, requirements and ADRs:** `AUTHORIZATION_MATRIX.md` (roles ANON, PLR, STF, MGR, OWN, ORG, OPS, SUP, FIN, ADM; default deny; approved as working baseline, DR-11, approver name still to record), BR-001, REQ-001 (T1-AC-003, T1-AC-004 role changes audited, T1-AC-076 MFA for privileged roles, T1-AC-077 revocation takes effect within the propagation bound), REQ-022 (T1-AC-069, 117, 118 support elevation; T1-AC-120 conflict of interest; T1-AC-122 admin endpoints need a platform role and satisfied MFA), REQ-021 (T1-AC-064, 116), ADR-013 (runtime database roles, no superuser app role), DR-04, DR-11, DR-16 (approvals and elevation), DR-24, `audit-log-review.md`, `secret-rotation.md`, `vendor-offboarding.md`, `tenant-data-exposure.md`, `incident-response.md`.

**Status.** Review frequency, who attests, what "dormant" means, the maximum elevation length and the break-glass policy are **not decided** (DR-16, DR-04, DR-22) and are left blank here. Items marked **[when built]** need systems that do not exist. The authorization matrix is the **reference** for what access should be; the review compares reality with it and with the grants' recorded reasons. This runbook contains no personal data, account identifiers or secrets and must stay that way: record **roles, counts and grant identifiers**, never names, emails or credentials.

## When to use this
- **Scheduled review** of all privileged and platform access (cadence to be set; proposed: before launch and then regularly, with a shorter cycle for the highest-risk access).
- **Joiner, mover or leaver events:** someone joins, changes role or leaves (immediate partial review of that person's access).
- **After an incident** involving access, a suspected compromise, a role-matrix change or a vendor exit.
- **Before an external audit or a launch gate.**

## Impact and severity
Excess or stale access is the usual path to account takeover impact, insider misuse and cross-tenant exposure. Finding **unauthorised privileged access, active access of a departed person, or a shared account** is a security incident (`incident-response.md`, proposed SEV1/SEV2 depending on privilege and exposure). Routine findings (unused access, missing reasons) are planned remediation.

## Principles
1. **Default deny, least privilege.** Access should match a current role and need, scoped as narrowly as the matrix allows (one venue rather than all, one event rather than the organization).
2. **Person accountable, not shared.** Every account has one human or one named service owner. Shared accounts are findings; service accounts have an owner, a purpose and a rotation plan.
3. **Independent attestation.** A person does not approve their own access or their own review. Managers or system owners attest for their reports and systems; Security reviews the reviewers; conflicts of interest are routed to someone else (REQ-022, T1-AC-120).
4. **Time-boxing beats review.** Prefer access that expires on its own (elevations, project grants) over access that persists until someone remembers to remove it (T1-AC-117).
5. **Review the effective access, not just the label:** group memberships, inherited grants, API keys and delegated administrators included.
6. **Revocation must be effective and proven,** including on live sessions within the propagation bound (T1-AC-077).
7. **The review record is evidence;** it holds identifiers and decisions only, and reading identity and grant data for the review is itself audited (T1-AC-116).

## Scope: what to review
Build and maintain an access inventory; the table below is the starting scope.
| Domain | What to list | Reference for "should be" |
|---|---|---|
| Platform roles (OPS, SUP, FIN, ADM) | Every holder, grant date, approver, reason, MFA state, last activity, expiry | Authorization matrix; MFA mandatory for platform roles (DR-11, T1-AC-076) |
| Organization owners and venue managers | Holders per organization and venue, MFA state, recent changes, orphaned organizations (no active owner) | Matrix; MFA mandatory for owners and managers |
| Venue staff and organizers | Functions granted to staff (`bookings.manage`, `pricing.manage`, `staff.manage`, `finance.view` and others) and event-scoped organizer grants | Matrix; owners attest for their own organization; the platform reviews the process and samples |
| Cross-tenant grants | Court grants between organizers and venues (ADR-013), period and approver | ADR-013; expiry and revocation |
| Support elevations | Active and recent elevations: reason, scope, read-only or write, approver, expiry | T1-AC-069, 117, 118; none open longer than the approved maximum (DR-16) |
| Service and runtime identities | Database roles (`tennisone_app`, `tennisone_worker`, owner role), service accounts, workers, CI identity, integration and API keys, webhook credentials | ADR-013: runtime roles non-owner, non-superuser, no `BYPASSRLS`; owner role used only for migrations |
| Infrastructure and tooling | Hosting and cloud accounts, console users, CI and repository permissions, container registry, secret manager, observability, payment and notification provider dashboards, domain and DNS, backup storage and restore rights | Least privilege per system; MFA; named owners **[when built]** |
| Break-glass | Emergency accounts, who holds them, how they are stored and when they were last used | **[policy needed]**; every use reviewed |
| AI assistant | Tools it may call, the scopes of its credentials, approval requirements | REQ-020 and BR-016: no more access than the invoking user; cannot approve money |
| Local developer machines | Credentials stored locally, `.env` files, personal tokens | Synthetic data only; no production secrets on laptops (AGENTS.md) |

## Preparation
1. **Fix the scope and period** and name the reviewer and the independent second reviewer. Record the approver. **[approval]**
2. **Extract the access data** through an approved, read-only, audited path **[when built]**: role grants with scope, reason, approver, created, expiry and revoked times; credential and MFA state; last sign-in or last use; active elevations; service accounts and keys; and the HR or contractor list of current staff supplied by the people owner (identifiers only).
3. **Prepare the expected view:** from the authorization matrix and the staffing list, state who should have which role, with the business reason.
4. **Freeze changes or note them:** list grants made during the review so they are not missed.

## Procedure
**[approval]** needs a named approver recorded in the review; **[destructive]** cannot be undone.
1. **Reconcile with the people list:** every account maps to a current person or a named service; accounts of departed or unknown people are removed immediately, with the audit trail kept (not deleted). Contractors and temporary staff have an end date.
2. **Check each grant against the matrix:** role, scope and functions are allowed for that person's job; any grant outside the matrix is a finding. Privileged roles require MFA and a recorded reason and approver (T1-AC-004, T1-AC-076).
3. **Find stale and excess access:** grants with no recorded reason, no approver, no use within the dormancy period **[policy needed]**, unusually broad scope, many roles on one person, or privileges that exceed the role (for example finance functions for a front-desk member).
4. **Check separation of duties:** the same person should not request and approve refunds or payouts, approve their own venue's review, grant themselves roles or hold both reviewer and requester roles for the same action (T1-AC-120, T1-AC-134, T1-AC-083).
5. **Check elevations and break-glass:** every elevation in the period had a reason, scope, approver and expiry, and ended on time; break-glass uses were justified and reviewed.
6. **Check service identities and keys:** each has an owner, a purpose, a rotation record (`secret-rotation.md`), least privilege, and is still used; unused ones are disabled. Confirm the application database role still cannot bypass RLS or alter policies, and that migrations use a separate owner role.
7. **Check authentication strength:** MFA satisfied for mandatory roles; no shared or generic accounts; recovery and reset flows revoke sessions (T1-AC-079).
8. **Check tenant-level hygiene** (sampled): organizations with no owner, venues with many managers, staff with `staff.manage` outside management, and invitations that never expired.
9. **Remediate** each finding with an owner and a due date. For immediate risk, revoke first and ask questions afterwards. Revoke through the supported path and confirm the effect on existing sessions within the propagation bound (T1-AC-077). **[approval]** for anything that affects live operations.
10. **Attest:** each system or team owner confirms in writing that the remaining access is needed; the second reviewer checks the reviewer's own access and the owners' attestations. The record lists scope, counts reviewed, counts removed or changed, findings and sign-offs.

## Joiner, mover, leaver (continuous)
- **Joiner:** least access by default; role granted on request with reason, approver and expiry where possible; MFA enrolled before privileged use.
- **Mover:** old grants removed at the time of the move, not added on top; the manager and Security confirm the new set.
- **Leaver:** all access removed on the last working day, or immediately for cause, in this order: sessions and refresh families, application and platform roles, infrastructure and tooling accounts, secrets they knew (rotate per `secret-rotation.md` where they had read access), and devices. Record completion; check again a short time later.

## Rollback or recovery
A removal that breaks a legitimate duty is reversed by a normal grant request with reason and approver, not by restoring a backup. If a review action locked out all administrators, use the documented break-glass path **[policy needed]** and review its use. If access was wrongly granted during remediation, revoke and record it.

## Verification
- The inventory matches the people list and the matrix, with every exception either removed or recorded with an approver and an expiry.
- Revoked access is proven: negative checks with test accounts (never real credentials) show access denied, including on existing sessions.
- All MFA-mandatory roles have MFA; no shared accounts remain; service identities have owners.
- The review record exists with scope, counts, findings, owners, due dates and attestations, without personal data.
- Findings from the previous review are closed or carried over with reasons.

## Escalation and communication
Escalate to the Security lead for unauthorised privileged access, departed-person access or shared admin accounts, and to Legal and the people owner when misuse is suspected. Tell managers what was removed and why through the approved channel. Do not announce individuals' findings widely. External parties (providers, auditors) get only what Legal approves.

## After the event
1. File the review record and findings tracker, and keep them for the period set by the retention decision (DR-21).
2. Improve the process: automate extraction, add alerts for privileged grants without a ticket, for access unused beyond the dormancy limit, for accounts without MFA, and for elevations beyond the maximum (REQ-024, T1-AC-141); add tests for revocation effect and matrix conformity (T1-AC-003, 077, 117) tagged with their IDs.
3. Update the authorization matrix if a role or function was wrong; update this runbook and add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs identity and `role_grants` in staging with synthetic accounts: grant a role outside the matrix, an expired elevation and a dormant account, run the review and confirm each is found and revoked, and that existing sessions lose access within the bound |

## Open points
- DR-04: identity model, MFA, session and permission propagation bound; without it the extraction, revocation checks and MFA state cannot be defined.
- DR-16: maximum elevation duration, who approves elevation, suspension and break-glass; REQ-022 OD-2 to OD-4.
- Review cadence, dormancy period, attestation roles and the independent reviewer pool (a small team makes independence hard; record that risk).
- The authorization matrix rows for moderator, referee or scorer, coach and guardian are not defined yet.
- Infrastructure access depends on the hosting and tooling decisions (DR-15, DR-03); staff and contractor lists belong to a people owner who has not been named.
- Legal basis and employee-privacy aspects of reviewing staff access data are for Legal (DR-21).
