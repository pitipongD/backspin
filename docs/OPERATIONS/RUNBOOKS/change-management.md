# Runbook: change management (decisions, documents, code and production changes)

- **Owner (role):** Product owner for decisions and scope; engineering lead for technical changes; release manager for production changes; none are named people yet (proposed)
- **Last rehearsed (date, environment, result):** **Partly practised, never as a runbook.** Since 2026-11-30 the project has recorded decisions as change records in `docs/OPERATIONS/CHANGE_RECORDS/` (13 files, indexed in its README). That practice has known gaps: the seven records drafted afterwards still need their approver's name, and most approvals were given in chat. There is no production, no staging, no CI, no remote and no review tooling, so the production-change parts of this runbook have never been used.
- **Related alerts, requirements and ADRs:** `AGENTS.md` (authority and precedence; mandatory workflow; actions that need human approval), `CLAUDE.md` (ask before dependencies, toolchain, architecture or new external services), `docs/OPERATIONS/CHANGE_RECORDS/README.md` and `TEMPLATE.md`, `DECISION_REGISTER.md`, ADR process (`docs/ADR/ADR-0002-OPEN-DECISIONS.md`), `PRODUCTION_READINESS.md` (release process and gates), `TEST_STRATEGY.md` (definition of done, release gates), REQ-022 (T1-AC-122: flag and setting changes are recorded with before and after, actor and reason), REQ-021 (T1-AC-064 audit), `release-rollback.md`, `dependency-update.md`, `secret-rotation.md`, `access-review.md`, `incident-response.md`.

**Status.** This runbook describes a **lightweight process** that fits a very small team and the rules that already exist in the repository; thresholds for approval levels, the make-up of any change board, change windows and the retention of records are **proposed or left to the owner**. It never replaces a named approver with an AI agent: an agent drafts and recommends, a **named human approves** (AGENTS.md). This file contains no secrets or personal data and must stay that way.

## When to use this
- Any change to something **frozen or accepted**: a business rule, booking state, an ADR, the authorization matrix, a requirement under approval, a decision-register row.
- Any change to the **toolchain, architecture, dependencies or external services** (CLAUDE.md requires asking first).
- Any **change to a production or staging environment**: release, migration, feature flag or setting, infrastructure, access, credentials, provider configuration, scheduled job.
- Any **action the project rules mark as requiring approval**: destructive migrations, financial flows and refund or payout changes, access-control changes, official result publication, production operations, production deployment.
- **Emergency changes** during an incident (see below), which are recorded afterwards.

## Impact and severity
Uncontrolled change causes most incidents and weakens the audit trail. A change that touches money, tenant isolation, authentication, personal data or availability is **high risk** and always needs a named approver and a rollback plan. A missing record for a high-risk change is itself a finding for `audit-log-review.md`.

## Principles
1. **Follow the precedence order** of AGENTS.md: accepted ADRs and approved change records first, then business rules, then approved requirements, and so on. When sources conflict, **stop and report the conflict** to a human; never choose silently.
2. **A named human approves.** The approver is a person with a role, not "via chat" and not an AI agent. A decision given in chat is recorded with date, person and a short quote, so it can be traced (change records README).
3. **Every change has a record that explains what, why, impact, risk, rollback and follow-up,** kept in the repository or the approved system, with no secrets or unnecessary personal data.
4. **Smallest coherent change,** one logical change at a time, with documents, tests, migrations, API specification and changelog updated together.
5. **Test and verify before and after,** reporting only what was actually run (CLAUDE.md).
6. **Separation of duties** where possible: the author is not the only approver; for money, access, security and tenant isolation, the reviewer is independent.
7. **Reversible by design:** know how to undo before doing it (`release-rollback.md`); irreversible steps get extra approval.
8. **No hidden changes:** no manual edits to production, no direct database changes, no untracked configuration; use migrations and the supported admin tools.

## Change classes
| Class | Examples | Approval | Record | Timing |
|---|---|---|---|---|
| **Standard** (pre-approved, low risk, repeatable) | A patch update of an existing pinned dependency with the full check passing, a documentation correction, a copy change | Reviewer of the change; owner approves the pattern once | The commit message and `CHANGELOG.md` | Any time |
| **Normal** | New requirement or business rule, migration, API change, new dependency or tool, feature release, flag change affecting users, infrastructure change | Named approver by risk (see below) | Change record, plus ADR if architectural | Planned; staging first |
| **High risk** | Money flows, refunds or payout rules, authorization or tenant isolation, authentication, destructive migration, personal data handling or retention, production deployment, provider or hosting change, secret or key rotation of live systems | Named approver plus an independent reviewer; Legal or Finance where their area is touched | Change record with rollback plan and verification plan | Planned, off-peak, with staffed on-call, not before a known peak |
| **Emergency** | Fix or mitigation during an active incident | Incident commander and a named approver, which may be given by message at the time | Recorded in the incident timeline immediately; change record within a short time after (proposed: a few working days) | As needed; scope kept minimal |
Which class applies is decided by the change owner and confirmed by the approver; when in doubt use the higher class.

## Approvals (who decides what; proposed until DR-16 and DR-22)
- **Product owner:** scope, business rules, requirement changes, priorities, launch decisions, user-facing policy.
- **Engineering lead:** architecture, dependencies, toolchain, test strategy, migrations (with human approval for destructive ones).
- **Security lead:** authentication, authorization, secrets, tenant isolation, access and threat-model changes.
- **Finance / Legal:** money flows, fees, payout and settlement rules; privacy, retention, terms, regulatory topics (legal conclusions are never made by engineering or an AI agent).
- **Release manager:** production deployment and flag or setting changes, within the approvals above.
Approval authority, delegation during absence, and approval thresholds (for example refund amounts) are not decided (DR-16); record delegations in writing.

## Procedure
### A. Request and assess
1. **State the change** in a few lines: what, why, which documents, requirements, acceptance criteria, ADRs or business rules it touches, and who is affected (users, tenants, operators).
2. **Check authority and conflicts:** read the relevant documents in the precedence order; if the proposal conflicts with an approved item, report the conflict and ask for a decision rather than proceeding. A change to an accepted item needs a change record.
3. **Assess risk:** impact on money, tenant isolation, authentication, personal data, availability, compliance; reversibility; blast radius; dependencies (providers, hosting). Pick the class.
4. **Plan:** steps, owner, tests, migration plan, API changes, observability needed, **rollback or recovery path**, and the verification you will run. For database changes, state whether the change is additive (expand) or destructive, and how old and new versions coexist.
5. **Write the change record** from `TEMPLATE.md` (date, IDs, approver, how approval was given, requested by, what changes, why, impact, risks and rollback, follow-up), saved as `YYYY-MM-DD-<short-title>.md`, and add it to the index in the README.

### B. Approve
1. Send the record to the named approver (and the independent reviewer for high-risk changes). The approver reads it, asks questions and approves, rejects or requests changes **in a way that can be traced** (a review comment, a signed note, or a message quoted in the record with date and person).
2. For decisions that are `Open` in an ADR or the decision register, the approval also updates the decision-register row (Decided, date, approver) and the ADR status; an `Open` ADR is not a decision.
3. **No approval, no implementation** of high-risk changes. If the approver is unreachable, wait; escalate only through the delegation recorded in advance.

### C. Implement
1. Work on a branch; make the smallest coherent change; update documents, migrations, specifications, tests and `CHANGELOG.md` together.
2. Run the full local check (`scripts/check.sh`) and any extra tests the class requires; inspect the output; report only what was run.
3. Have an independent person review the diff (for AI-authored changes, a human); high-risk changes also get a security or finance review where relevant.
4. For production: follow `PRODUCTION_READINESS.md` (checks, migration compatibility review, staging, smoke and acceptance tests, production approval, progressive rollout or flag, monitoring, rollback if thresholds are breached). Schedule outside known peaks and with on-call staffed (`on-call-handover.md`, `capacity-planning.md`). Avoid overlapping high-risk changes.
5. **Flags and settings:** record before and after values, who and why (T1-AC-122); revert by returning to the previous version.

### D. Verify and close
1. Run the verification plan (checks, smoke tests, metrics, invariants) and record the result honestly, including anything not verified.
2. Update the change record with the outcome, the date, and links to the commit or release; update the decision register, ADR, requirement or business rule if affected; update the traceability matrix and runbooks where behaviour changed.
3. Close the record. For failed or rolled back changes, record why and what is next.

### E. Emergency change
1. The incident commander and a named approver agree the minimal change; the approval may be oral or by message at the time and is written into the incident timeline right away.
2. Implement the smallest fix or mitigation, preferring reversible steps (flag, rollback). No bypass of verification, signature checks, MFA, tenant isolation or payment rules.
3. After the incident, write the change record, review the emergency change within a few working days and either regularise it through the normal process or revert it. Track emergency changes as a metric; a rising count is a process problem.

## Special rules
- **Documents with status:** `Draft` documents are context, not authority; `Approved` and accepted ones change only through a change record. When a document status is raised (Draft to In review to Approved), the approval is recorded.
- **AI agents:** they may draft, recommend and implement approved work, but approval for scope changes, destructive migrations, financial flows, access-control changes, production operations and deployments is human. An agent never records an approval on a human's behalf and never writes an approver's name it was not given.
- **External services and tools:** adding one (CI platform, SMS provider, AI provider, scanner) is a high-risk class because of privacy, licence, cost and security; it needs Legal review where personal data or licences are involved.
- **Retroactive records:** a change that was made without a record is documented as such, with the date it was found, and approved after the fact or reverted; do not backdate.
- **Waivers:** a waiver of a gate or rule (for example the Phase 1 entry-gate waiver) is a change record that names the scope, the risk accepted, the approver and an end date.

## Rollback or recovery
Each record states how to revert or recover. If a change misbehaves, stop, use the stated rollback (`release-rollback.md`), and treat the failure as an incident if users, money or isolation are affected (`incident-response.md`). A decision recorded in error is corrected by a new change record that supersedes it and marks the old one `Superseded`, not by editing history.

## Verification
- Every high-risk change in the period has a change record with a **named** approver, the date, the plan and the outcome.
- Records, the index in the README, the decision register and the relevant ADR or requirement agree with each other.
- Emergency changes have records and a regularisation decision.
- Spot checks of releases, flags and access changes in the audit trail (`audit-log-review.md`) each map to a record.
- Unapproved or unrecorded changes found are treated as findings with owners and dates.

## Escalation and communication
Disagreements on class or risk go to the engineering lead and the product owner; security, finance or legal doubts go to the respective lead. Tell affected users, venues and support in advance of user-visible changes using approved wording; tell on-call about planned high-risk changes and windows. Changes with legal or regulatory effect are communicated only after Legal review.

## After the event
1. Periodically (proposed: monthly) review the list of changes, rollbacks and emergency changes for patterns; reduce risk by automation, tests or smaller steps.
2. Keep the record index complete; mark superseded records; make sure each frozen item can be traced to its latest approved change.
3. Update this runbook and add a row below.

## Known gaps in the current records
- Seven change records drafted after the fact need their approver's name before they count as final (`CHANGE_RECORDS/README.md`); several decisions were given in chat by the product owner and the person's name is still to be entered.
- The Phase 1 entry-gate waiver record has no approver name entered, and I found no explicit end date in it.
- The decision register and some ADRs say "Decided" or "Accepted" while the named approver is missing; this runbook does not change their status, but they should be completed.
- There is no review tool, remote repository or branch protection yet, so independent review is manual.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| 2026-11-30 onward | Repository, chat | Decisions recorded as change records and indexed (13 files) | Practice exists; approver names missing on the after-the-fact records; this runbook formalises it and adds classes, emergency handling and verification |
| (none) | | | Not rehearsed for production changes. First exercise should be a table-top of a high-risk change and an emergency change with named people, once a staging environment and a review tool exist |

## Open points
- DR-16: approval thresholds, dual control, delegation and who may approve what; named approvers for each area.
- DR-22: change windows, on-call involvement and the severity vocabulary used for emergencies.
- Tooling: a remote repository, pull-request review, branch protection and CI (DR-03, DR-52) would turn several manual checks into controls.
- Where change records live once the project has more people, and how long they are kept (DR-21).
- Whether a change advisory group is needed at all for a team this small; this runbook assumes a named approver and an independent reviewer instead.
