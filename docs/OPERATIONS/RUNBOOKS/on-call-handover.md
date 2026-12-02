# Runbook: on-call handover

- **Owner (role):** Operations lead (proposed; no named owner)
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no on-call rota, no paging tool, no alerts, no production and no team yet: the on-call model, severity levels and communication channels are undecided (DR-22, DR-51; `PRODUCTION_READINESS.md`). Nothing here has been followed.
- **Related alerts, requirements and ADRs:** REQ-024 (on-call routing, T1-AC-074 alert generates on-call notification, T1-AC-141 alerts carry a runbook reference; OD-4 on-call staffing, escalation and severity), DR-22, DR-51, `PRODUCTION_READINESS.md`, and the runbooks in this folder: `incident-response.md`, `payments-webhook-backlog.md`, `provider-outage.md`, `tenant-data-exposure.md`, `secret-rotation.md`, `release-rollback.md`, `data-retention.md`, `database-restore-drill.md`.

**Status.** Everything about rota length, hours, compensation, tools and escalation is **[PROPOSED]** or left blank, because those are people and policy decisions (DR-22), not engineering ones. The shift length, the paging tool and the handover time are placeholders to be set by the decider. Handover notes are written with **identifiers and counts only**: never secrets, personal data or message contents, and never the real names of affected users or tenants. This file contains none.

## When to use this
At every change of on-call responsibility: end of shift or week, a swap, a sick or unavailable on-call, a temporary cover during an incident, and when a new person joins the rota (once, as their first read).

## Impact and severity
A missed or poor handover is how a growing backlog, a half-finished rollback or an open legal hold gets lost. Treat a handover that happens **during an active incident** as part of that incident (`incident-response.md`): the incident commander role does not change unless the incident commander says so in the timeline.

## Principles
1. **No gap.** The outgoing person stays reachable and on duty until the incoming person has acknowledged the handover. If the incoming person does not acknowledge, the outgoing person escalates to the engineering lead; the pager must never point at nobody.
2. **Written and short.** One handover note per transfer, in the agreed place, in the template below.
3. **State, not story.** What is open, what is risky, what changed, and what is expected next. Link to tickets, dashboards and timelines rather than copying their contents.
4. **No secrets in handover.** Never include credentials, tokens, recovery codes, personal data or message contents. If access is needed, the incoming person requests it through the normal process.
5. **Approval limits do not transfer by handover.** Actions that need a named approver (production rollback, restore, destructive operations, manual financial actions, legal-hold changes) still need that approval from the right person, not from "the previous on-call said it was fine".

## Preparation (outgoing, before handover)
1. **Review the period:** pages received and their outcomes, incidents opened or closed, alerts that were noisy or missing, manual workarounds still in place, temporary flags, paused consumers, extended limits or silenced alerts.
2. **Close or hand over each open item** explicitly. Every silenced alert and every temporary mitigation must have an owner and an expiry (or be removed). Anything with no expiry is a defect to record.
3. **Check the state of key signals** (the dashboards do not exist yet; use the list as a target): readiness and error rate, latency, booking and payment failures, webhook and queue lag, `dead` outbox events, reconciliation mismatches, backup status, certificate and credential expiry in the next period, planned releases or migrations.
4. **Record pending approvals and holds:** open legal holds, pending refunds or payout approvals, DSR deadlines near their limit, and any rollback or restore under consideration.
5. **Note planned work in the coming period:** releases, maintenance windows, provider maintenance notices, campaigns or tournaments expected to raise load.
6. **Write the handover note** (template below).

## The handover (live)
1. A short call or message exchange at the agreed time **[PROPOSED]**; for SEV1 or SEV2 activity a live call is required, not only a note.
2. Walk through the note; the incoming person asks questions and writes back what they understood in their own words for anything risky.
3. **Transfer the pager** in the paging tool **[when built]** and verify with a test page that it reaches the incoming person. Confirm the escalation path (secondary, engineering lead, incident commander, Legal and Finance contacts) is current.
4. **Confirm access** without sharing secrets: the incoming person can reach the dashboards, logs, the deployment tool and the runbooks, and knows how to request elevated access through the approved process (REQ-022).
5. The incoming person **acknowledges in writing**; only then does the outgoing person go off duty.

## Handover note template (copy per handover)
```
Handover: <outgoing role/ID> → <incoming role/ID>   Date/time (UTC and local): <>
Period reviewed: <from> – <to>

Active incidents: <ids, severity, status, commander, next update due>
Open issues and risks: <ticket ids; what could page you; what to watch>
Workarounds, silenced alerts, paused jobs, temporary flags: <what, why, owner, expiry>
Recent changes: <releases, migrations, flags, config, credential rotations; versions>
Pending approvals and holds: <refund/payout approvals, legal holds, DSR deadlines>
Provider and platform notices: <maintenance, incidents, expiries>
Planned work and expected load: <next period>
Backlog and queue state at handover: <counts and oldest age only>
What I did not get to: <items and why>
Contacts and escalation changes: <role names, not personal details in the repo>
Acknowledged by incoming (time): <>
```
Store notes where the team can find them but outside public or tenant-visible places. Retention follows the project's rules for operational records (DR-21); keep them free of personal data so retention is simple.

## Verification
- A note exists for the handover, complete in every section (or marked "none").
- The incoming person acknowledged in writing and received a test page.
- Every silenced alert, workaround and paused job has an owner and an expiry.
- The escalation list is current and reachable.
- The first alert or question after handover is answered by the incoming person without needing the outgoing one.

## Escalation and communication
Unclear or unacknowledged handover, missing access or an uncovered period: escalate to the engineering lead immediately. During an incident, tell the incident commander, who records the change of responder in the timeline. Do not announce on-call changes to users.

## After the event
Review recurring handover problems in the regular operations review: repeated noisy alerts, items passed on without an owner, or notes missing sections. Update the template and this runbook, and add a row below. Where an alert fired without a runbook link, create the runbook (T1-AC-141).

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs a named rota and a paging tool: a dry run of a handover with a test page, and a table-top where the handover happens in the middle of a SEV2 |

## Open points
- DR-22, DR-51 and REQ-024 OD-4: on-call model (hours, rota length, primary and secondary, cover for holidays), severity definitions, response targets and who may be paged for what.
- The paging and alerting tools, and where handover notes live, are not chosen.
- Whether on-call is paid or compensated, working-time rules and rest after a night incident are people-policy questions for management and Legal; this runbook does not set them.
- Access for the on-call role: which production access is standing and which is time-bound elevation (REQ-022, DR-16).
- Whether there is enough staff for a sustainable rota at launch; a single person on call is a risk that should be recorded as such.
