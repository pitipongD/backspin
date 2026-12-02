# Pre-launch runbook list (DRAFT, proposal for approval)

- **Status:** Draft written 2026-12-02. **Not approved, and not a requirement.** No document in this repository defines a required set of runbooks. `PRODUCTION_READINESS.md` says only that alerts and release gates link to one, and T1-AC-141 requires alerts to carry a runbook reference. This list is my reading of those sources; the tiers are a proposal for the product owner and engineering lead to change.
- **What "launch" means here:** the first time real players, real venues or real money are involved. No launch date or scope is decided, so the tiers are relative to that moment.
- **Honest limit:** every existing runbook is a draft that has **never been rehearsed**, and most steps depend on hosting, tooling and providers that do not exist yet (DR-15, DR-52). Having a file is not readiness. Rehearsal is the gate, and no rehearsal can happen until a staging environment exists.

## 1. Sources the list is derived from
| Source | What it requires of runbooks |
|---|---|
| `PRODUCTION_READINESS.md` | Alerts for 5xx, latency, DB saturation, queue backlog, failed webhooks, reconciliation mismatch, backup failure; dead outbox rows (ADR-007); occupancy consistency discrepancies (ADR-014); hold-expiry lag; unusual SMS spend (T-02), hold creation (T-13) and export volume (T-39); security events (lockouts, cross-tenant denials, MFA failures) |
| T1-AC-141 (REQ-024) | Webhook lag, queue lag, reconciliation mismatch and backup failure alerts fire **with a runbook reference** |
| T1-AC-139 (REQ-024) | Restore drills compare achieved RPO and RTO with targets |
| `PRODUCTION_READINESS.md`, open operations decisions | Production change process, secret rotation, on-call and severity, capacity and cost, disaster recovery, **feature-flag operations** are each named as needing a procedure |
| `TEST_STRATEGY.md` | Definition of done: "Monitoring/alerts/runbook updated for operational feature" |
| REQ-021 | Breach-notification content is out of scope there and assigned to a Legal-reviewed security runbook |

## 2. Already drafted (20, none rehearsed)
| Runbook | Covers |
|---|---|
| `incident-response.md` | Severity, roles, comms, evidence, postmortem |
| `payments-webhook-backlog.md` | Failed or lagging webhooks (T1-AC-141) |
| `database-restore-drill.md` | Restore and measured RPO/RTO (T1-AC-139) |
| `disaster-recovery.md` | Loss of site or environment |
| `tenant-data-exposure.md` | Cross-tenant exposure, breach handling hand-off to Legal |
| `provider-outage.md` | Payment, SMS, email, identity provider outages |
| `release-rollback.md`, `change-management.md`, `dependency-update.md` | Releases, approvals, updates |
| `secret-rotation.md`, `access-review.md`, `audit-log-review.md` | Secrets, access, audit |
| `on-call-handover.md`, `capacity-planning.md`, `cost-monitoring.md` | On-call, capacity, spend |
| `data-retention.md` | Retention jobs, legal hold, partly data subject requests |
| `vendor-onboarding.md`, `vendor-offboarding.md` | Tenant lifecycle |
| `vendor-support-escalation.md`, `player-support-escalation.md` | Support |
Alerts in `PRODUCTION_READINESS.md` that **already** have a runbook to point at: failed webhooks, queue backlog (partly), backup failure (restore only, see gap 3), secrets, provider spend (partly, see gap 7).

## 3. Gaps, proposed by tier
**Tier A, needed before any real-money launch.** Each maps to an alert, a gate or an open decision in the sources.

| # | Proposed runbook | Why (source) | Today |
|---|---|---|---|
| 1 | **Feature flags and settings in production** | Listed as an open operations decision; T1-AC-122 records before/after, actor and reason; the main fast mitigation in `release-rollback.md` | `change-management.md` mentions flags in one step only |
| 2 | **Outbox dead events and notification dead-letter** | Alert on `dead` outbox rows (ADR-007); T1-AC-106 dead-letter view; DR-54 (ordering after a dead event) is still open | Not covered |
| 3 | **Backup failure and backup monitoring** | T1-AC-141 requires a runbook for the backup-failure alert; the drill runbook covers restore, not "last backup failed" | Partly: `database-restore-drill.md` |
| 4 | **Reconciliation mismatch, settlement close and payout** | T1-AC-141 (reconciliation alert), T1-AC-026, T1-AC-136; payout needs Finance approval (BR-016) | Partly: `payments-webhook-backlog.md` handles webhooks, not settlement or payouts |
| 5 | **Refunds, chargebacks and payment disputes (Finance procedure)** | REQ-007 refund approval (T1-AC-134), DR-09 late payment, support runbooks route here | Referenced by both support runbooks, no owner procedure |
| 6 | **Account takeover and authentication abuse** | T-01 and T-02 in the threat model; lockout and MFA-failure alerts; session-family revocation (T1-AC-005) | Only as a step inside `incident-response.md` |
| 7 | **SMS and OTP abuse, including spend spikes** | T-02 (SMS pumping); readiness alert on unusual SMS volume | Partly: `cost-monitoring.md` |
| 8 | **Occupancy and hold consistency (double-booking check)** | ADR-014 consistency job; hold-expiry lag; T1-AC-015, 091 | Not covered |
| 9 | **Data subject requests and breach notification** | T1-AC-065, 112, 113; REQ-021 hands breach content to a Legal-reviewed runbook; DR-51 | Partly: `data-retention.md`, `tenant-data-exposure.md` |

**Tier B, needed before tournaments or community features go live** (needed when those features are enabled, not for first bookings):

| # | Proposed runbook | Why (source) |
|---|---|---|
| 10 | **Tournament result correction and dispute** | REQ-014 corrections and disputes, T1-AC-047; official results are immutable to ordinary users |
| 11 | **Content moderation and safety reports** | REQ-009 (T1-AC-032), REQ-018 (T1-AC-209 to 212); the support runbooks hand safety reports to a "safety route" that is not defined |
| 12 | **Abuse and fraud monitoring (holds, exports, scraping)** | Readiness alerts on hold creation (T-13) and export volume (T-39) |

**Tier C, later:** AI agent misbehaviour and suspension (REQ-020, BR-016), status page and public communications, penetration-test findings handling (DR-51), data-residency exceptions (DR-15, DR-21).

## 4. What would change this list
- DR-15 and ADR-005 (hosting) change gaps 3 and the disaster-recovery runbook the most.
- DR-51 (security governance, breach process, penetration tests) decides gaps 6 and 9.
- If tournaments or open matches ship in a later phase, Tier B moves out of the first launch.
- If payouts are manual or delayed at launch, gap 4 shrinks but does not disappear.

## 5. Proposed order and the real constraint
1. Draft Tier A items 1 to 4 first: they sit on alerts that T1-AC-141 says must carry a runbook link.
2. Do not draft more beyond Tier A until a staging environment exists. A drafted but unrehearsed runbook adds little; the first staging rehearsal of the existing 20 will probably change them.
3. At each rehearsal, record date and result in the runbook (the README rule), and mark a runbook "trusted" only after that.
4. Approval: a named human (product owner or engineering lead) approves this list; I do not.

## 6. Open questions for the owner
- Is the first launch a closed pilot (a few venues, limited payments) or open? It decides Tier A scope.
- Will tournaments or open matches be in the first release?
- Who will own each runbook once there are named people (DR-22, DR-51)?
- Should every alert-linked runbook be required in `check.sh` (a script that confirms each alert in the metric catalogue names an existing file)? That is a possible control; it is not built.
