# Runbook: cost monitoring and spend limits

- **Owner (role):** Budget owner (not yet named) with DevOps for infrastructure and each integration owner for provider spend; Finance for the accounts
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no hosting, no cloud account, no provider contract, no budget, no billing data and no cost dashboard; the project runs only on a developer machine. Nothing here has been followed, and the repository contains **no cost figures of any kind**.
- **Related alerts, requirements and ADRs:** `PRODUCTION_READINESS.md` (capacity model and cost monitoring, including provider spend limits for SMS and payments, DR-22), DR-15 and ADR-005 (hosting), DR-13 (payment provider and fees), DR-18 (notification channels and providers), DR-19 (maps and search), DR-47 (AI assistant provider terms and cost budget), REQ-020 (T1-AC-219: sessions stop at configured rate, cost or step limits), REQ-024 (telemetry cost, T1-AC-141 alerts with runbook links), `capacity-planning.md`, `provider-outage.md`, `secret-rotation.md`, `incident-response.md`.

**Status.** This runbook gives **a method and the places to look**, not budgets, thresholds or prices. Every budget, alert threshold, spend cap and review period is **left to the budget owner and DR-22**; none is proposed, because nothing has a price yet. "Cost" here means what the platform **pays** (hosting, providers, tooling, people time), not the commission and fees the marketplace charges venues (BR-018), which are revenue and are handled by Finance and REQ-007 and REQ-019. Items marked **[when built]** need systems that do not exist. This file contains no secrets, account identifiers or invoices and must stay that way.

## When to use this
- **Scheduled review** (period set by the budget owner; proposed: monthly once there is a bill).
- **A spend alert fires**, a provider sends a usage or quota warning, or an invoice is larger than forecast.
- **Before a known peak** (campaign, tournament registration, onboarding wave) together with `capacity-planning.md`.
- **A change that can move cost:** a new provider or plan, a new region, a larger instance, a new scheduled job, higher log or trace volume, a feature that sends many messages or calls the AI provider, a retention change (DR-21).
- **Suspected abuse:** SMS pumping, bot traffic, an AI session stuck in a loop, a leaked API key (use `secret-rotation.md` at once for the key).

## Impact and severity
Unbounded spend can occur quickly and silently: per-message SMS and notification charges, AI tokens, payment and refund fees, egress, logs and traces, and autoscaled instances. A runaway cost is an incident when it is happening now, so classify with `incident-response.md` (proposed levels): a fast-growing, uncontrolled spend or a leaked billing-capable key is **SEV1/SEV2**; a slow drift against budget is a planned action. Cost controls must **never override correctness**: do not disable payment verification, MFA, booking checks or required notifications to save money.

## Where cost comes from (inventory to fill in)
| Area | Typical drivers | Controls to define | Status |
|---|---|---|---|
| Hosting and compute | Instance size and count, autoscaling, idle environments | Budget per environment; auto-stop for non-production; tags for owner and purpose | **[when built]** (DR-15) |
| Database and storage | Instance, IOPS, storage growth, backups and snapshots, retention | Alert on growth rate; backup lifetime aligned with retention (DR-21) | **[when built]** |
| Network and edge | Egress, WAF, CDN, TLS | Budget alert; review of large downloads and exports | **[when built]** |
| Observability | Log, metric and trace ingest, cardinality, retention | Sampling, cardinality limits, retention by class; never block requests on telemetry | **[when built]** (REQ-024) |
| SMS and OTP | Per message cost, retries, abuse | Per-identifier and per-source rate limits (REQ-001), daily cap, alert on spike, no sending of expired OTPs (T1-AC-109) | **[when built]** (DR-04, DR-18) |
| Email, push, LINE | Volume, retries, marketing sends | Consent and preferences, daily caps, dedupe (T1-AC-104) | **[when built]** (DR-18) |
| Payments | Provider fees on charges, refunds and chargebacks | Fee tracking in the ledger and settlement reports; reconcile with provider statements (REQ-007, REQ-019) | **[when built]** (DR-13) |
| Maps and search | Per-request cost, geocoding | Caching within provider terms, request caps, district fallback (DR-19) | **[when built]** |
| AI assistant | Tokens, tool calls, session length | Per-session and per-tenant limits for rate, cost and steps, with stop and notice (T1-AC-219); kill switch (T1-AC-217); budget from DR-47 | **[when built]** (REQ-020) |
| CI and tooling | Runner minutes, storage, licences of any paid tool | Concurrency cancel, timeouts and caches in the workflow draft; licence review before adding paid tools | **[when built]** |
| People | On-call, support, reconciliation effort | Counted in capacity and staffing reviews (`on-call-handover.md`) | n/a |

## Diagnosis (a spike or an over-budget month)
Use identifiers, counts and totals; never paste invoices, account numbers or secrets into tickets.
1. **Find the biggest movers:** compare this period with the previous one by service, environment and tag **[when built]**. Start from the top line items, not from the total.
2. **Separate volume from price:** did usage grow (more users, retries, a loop) or did the unit price or plan change? Check contract and plan changes with the integration owner.
3. **Look for abuse or defects:** a sudden rise in SMS or notification sends, repeated retries of one event, an outbox backlog being re-processed, a job running more often than designed, an AI session with many steps, a forgotten non-production environment, a scraper hitting search or maps.
4. **Check that the cost is real:** forecast and billing delays, cloud credits, taxes and currency conversion can distort a single day.
5. **Check controls:** were caps, alerts and budgets in place and did they fire? If not, record the gap.

## Mitigation steps
Safe-first. **[approval]** needs the budget owner or a delegate; **[destructive]** cannot be undone.
1. **If a billing-capable credential may be exposed,** rotate and revoke it first (`secret-rotation.md`); then investigate use.
2. **Stop the leak before tuning:** pause the runaway job or consumer, lower provider concurrency, enable or tighten rate limits, turn on the AI kill switch, stop idle environments, scale down over-provisioned non-production resources. Do not purge events or delete data to save money. **[destructive if purged]**
3. **Apply spend caps at the provider** (daily or monthly limits, quotas) and in our own throttles, but only where a hit fails safe: a cap on marketing sends is fine; a cap that blocks OTP or payment status messages needs **[approval]** and a prepared fallback.
4. **Protect correctness:** do not skip verification, retries that keep money correct, reconciliation or required notices to reduce cost. If a cost cut changes behaviour users see, Product approves the change.
5. **Right-size with evidence:** use `capacity-planning.md` measurements; do not cut capacity ahead of a known peak. Scheduled scaling for known quiet periods needs a tested way back.
6. **Contract and plan changes** (a cheaper tier, commitments, reserved capacity) need the budget owner and, for personal-data processors, a new region or terms review (DR-15, DR-21). **[approval]**

## Rollback or recovery
Every cost-driven change records the previous setting and a way back, and is made one step at a time while watching the service signals and invariants (no double booking, no phantom confirmation, no duplicate charge). If a cost cut causes user-visible harm, revert it first and look for another saving.

## Verification
- Spend rate has returned to the expected range for a sustained period, confirmed in the provider's own usage data and in our internal counters.
- No correctness or compliance control was weakened; service signals and reconciliation are normal.
- Caps, alerts and budgets exist for the area that failed, and a test or dry run shows the alert reaches a person **[when built]**.
- The cost event is explained: a cause, a count and a decision, with an owner for follow-up.

## Escalation and communication
Escalate to the budget owner when spend runs ahead of budget by an amount the owner has set, when a cap would block a required function, or when a contract decision is needed. Inform Finance for accounting impact and Legal when a data-processing contract or region changes. Tell Product before any user-visible limit. Do not discuss prices or contract terms outside the approved audience.

## After the event
1. Write what happened, the amount in totals only, the cause, the controls that did or did not work, and the owner of the fix. Use the incident record if it was an incident (`docs/OPERATIONS/INCIDENTS/`).
2. Add or fix the control: a budget, a provider cap, a throttle, an alert with a runbook link (T1-AC-141), or a test (for example a loop or retry limit). Where an AC covers the behaviour, tag the test.
3. Update the inventory table, the forecast and this runbook; add a row to the cost log below.

## Cost log
| Date | Period | Environment | Finding and decision |
|---|---|---|---|
| (none) | | | No cost data exists. First entry should be the first real bill or the first provider quote, with the forecast and its assumptions |

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs a budget and an alert: simulate a runaway notification consumer or an AI session loop in a non-production environment and confirm that the cap, the alert and the person reached all work |

## Open points
- Who is the budget owner, what is the budget, and what review period applies; none is defined.
- DR-15, ADR-005: hosting and region, which determine cost structure, tagging, budgets and alerting tools.
- DR-13, DR-18, DR-19, DR-04: provider choices and their pricing, quotas and caps.
- DR-47: AI assistant cost budget and limits; REQ-020 T1-AC-219 specifies the behaviour, not the values.
- DR-22: alert thresholds, load model and capacity inputs; cost alerts should reuse the paging path.
- Tracking of provider fees in the ledger and reports (REQ-007, REQ-019) and the accounting treatment are Finance and Legal matters (DR-14).
- A cost dashboard and tagging scheme do not exist.
