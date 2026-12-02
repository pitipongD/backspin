# Runbook: payments webhook backlog

- **Owner (role):** Payments engineering with Finance operations (proposed; no named owners)
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. No payment code, webhook endpoint or provider integration exists yet, so nothing here has been followed. Only the outbox queue tables and worker are built (migration 0003, `backend/internal/platform/outbox`), and the queries in the Diagnosis section that touch them were **not run** for this draft.
- **Related alerts, requirements and ADRs:** REQ-007 (T1-AC-023, 024, 026, 129–137), REQ-024 (T1-AC-141: webhook lag, queue lag and reconciliation mismatch alerts), ADR-007 and DR-54 (outbox mechanics, `dead` events), ADR-002 and DR-13 (payment provider undecided), DR-09 (late payment after hold expiry), DR-16 (approvals), `incident-response.md`, `database-restore-drill.md`.

**Status of everything below.** The provider, the webhook endpoint, the `payment_webhook_events` inbox table and the payment state list are **not built or not decided** (DR-13, REQ-007 OD-1; `DATABASE_DESIGN.md` describes the inbox only logically). Steps that depend on them are marked **[when built]**. Alert names, thresholds and dashboards do not exist yet (DR-22). This runbook contains no secrets or personal data and must stay that way, including in tickets.

## When to use this
- A webhook lag, queue lag or reconciliation-mismatch alert fires and persists (T1-AC-141).
- Players report that they paid and the booking is not confirmed, or that a hold expired after payment.
- Provider reports repeated delivery failures to our webhook endpoint.
- `outbox_events` rows are accumulating in `pending` or `processing`, or any are `dead`.

## Impact and severity
Players may have paid without confirmation (money taken, slot not secured), holds may expire while a payment is in flight, and finance reconciliation drifts. Classify with `incident-response.md` (proposed SEV levels, not approved). Proposed starting point: backlog growing with confirmations delayed is SEV2; any suspicion of wrong amounts, double postings or unverified confirmations is SEV1.

## Diagnosis
Use counts, ages and identifiers only. Never copy payloads, signatures or personal data into chat or tickets.

1. **Is the endpoint receiving events?** **[when built]** Compare the provider's delivery dashboard (failed or retried deliveries) with our `received_at` of the latest `payment_webhook_events` row. Receipt must be fast and independent of processing: a slow receive path is its own fault.
2. **Is the backlog in the inbox or in the queue?** The design is receive → inbox → verify and deduplicate → transactional state change and ledger posting → outbox for notifications. Find which stage is stuck.
   - Inbox **[when built]**: rows with `processed_at IS NULL`, oldest `received_at`, grouped by provider.
   - Outbox (built), read-only, as a privileged operator role (the application role cannot read the queue):
     ```sql
     SELECT status, count(*), min(created_at) AS oldest, max(attempts) AS max_attempts
     FROM outbox_events GROUP BY status ORDER BY status;
     SELECT aggregate_type, event_type, count(*) FROM outbox_events
     WHERE status IN ('pending','processing') AND created_at < now() - interval '5 minutes'
     GROUP BY 1,2 ORDER BY 3 DESC;
     ```
     These are examples written from the migration; they have not been run against a payment workload.
3. **Why?** Check, in order:
   - **Worker not running or crashing:** health, restarts, logs by correlation ID.
   - **Lease churn:** events stuck in `processing` with an expired `locked_until`; a worker is dying mid-event or `LockDuration` is too short for the handler (the draft default is a proposal, ADR-007 open points).
   - **Poison event:** the same `event_type` repeatedly failing with the same `last_error_class` and rising `attempts`. After `MaxAttempts` (draft default 5) the event becomes `dead`.
   - **Ordering stall:** a claim requires that no *earlier* event of the same aggregate is still `pending` or `processing`, so one stuck event delays later events of that aggregate only. A `dead` event does **not** block later events in the current draft; whether it should is open (DR-54). Treat a dead payment event as needing a decision, not as harmless.
   - **Database saturation:** connection pool, slow queries, locks; also the readiness endpoint.
   - **Provider-side:** outage, signature key rotation, schema change; compare with the provider status page.
   - **Traffic spike:** campaign or tournament peak; compare the arrival rate with the processing rate.
4. **Is anything wrong rather than late?** Check for amount, currency or reference mismatches, invalid-signature rejections and out-of-order events (T1-AC-129, 130 and 135) **[when built]**. A rise in rejections means a configuration or attack problem, not a backlog.

## Mitigation steps
Safe-first. **[approval]** needs a named human decision recorded in the incident timeline. **[destructive]** cannot be undone.
1. **Do not lose events.** Keep receiving and storing webhooks even if processing is paused. Never purge, truncate or hand-edit inbox, outbox or ledger rows. **[destructive]**
2. **Fix the cause, not the symptom.** Restart or scale the worker only if diagnosis points to capacity or a crashed process; a poison event will keep failing after a restart.
3. **Poison or dead event:** do not re-run the business action by hand. After the defect is fixed, re-queue the event through the supported re-drive path **[to be built; none exists yet]**, which must be idempotent (inbox key per consumer) so a second run cannot double-post. Until that path exists, escalate; do not `UPDATE` queue rows in production. **[approval]**
4. **Payment confirmed by the provider but not by us:** the provider's verified event is the truth (T1-AC-024: redirects prove nothing). Process the stored event once the stall is fixed. If the hold has expired meanwhile, the booking engine re-validates the slot; if it is free it confirms, otherwise the payment is routed to the automatic refund path (DR-09, T1-AC-137) with the platform bearing the provider fee, pending DR-16. Never manually mark a booking paid.
5. **Provider outage:** keep players informed from server state (bookings stay `awaiting_payment` until the hold expiry); extend nothing silently. Whether holds may be extended during a provider outage is **not decided**; do not extend them ad hoc, because overlapping occupancy is the failure to avoid (ADR-014).
6. **Signature or key problems:** if a webhook secret rotated at the provider, update ours through the secret store and confirm with a provider test event **[when built]**; do **not** disable signature verification to drain the backlog. **[prohibited]**
7. **Customer-impacting delays:** Support may tell affected players that payment is being confirmed and what to do if the amount is charged twice; wording approved by Product. Do not promise refunds outside the approved policy.
8. **Money corrections** (refunds, compensating ledger entries) go only through the REQ-007 approval flow; AI cannot approve. **[approval]**

## Rollback or recovery
- Re-enable any paused consumer one at a time and watch error rate, lag and attempts after each change.
- If a fix caused wrong postings, stop processing, preserve evidence and correct with compensating ledger entries; ledger and audit rows are immutable (T1-AC-132, REQ-021).
- A database restore is a last resort and follows `database-restore-drill.md`; restoring loses recent events and needs **[approval]** and a reconciliation against the provider afterwards.

## Verification
- Oldest pending inbox and outbox item is within the normal range, `processing` rows with expired leases are gone, and no unexplained `dead` event remains.
- **Reconcile with the provider:** every provider event in the window has exactly one inbox row and at most one ledger posting (T1-AC-023, T1-AC-135); counts and amounts match settlement data (T1-AC-026) **[when built]**.
- Ledger debits equal credits per currency for the window.
- No overlapping blocking occupancy was created by late confirmations.
- Each affected player has either a confirmed booking or an initiated refund.

## Escalation and communication
Payments engineering and Finance operations are paged first; escalate to the incident commander when severity is SEV1, when money may be wrong, or when the cause is unknown after the first 30 minutes (proposed). Notify the payment provider through the channel in their agreement (not yet known) if their delivery or our credentials are involved. Product approves user and venue messaging. If personal data may have been exposed, follow `incident-response.md` and bring in Legal.

## After the event
1. Incident record in `docs/OPERATIONS/INCIDENTS/` with the timeline, number of affected payments (not names), amounts, time to confirmation, and money corrected.
2. Add tests tagged with the relevant T1-AC IDs for the root cause (for example a poison-event or out-of-order case) and an alert on webhook lag and dead events (T1-AC-141).
3. Resolve DR-54 (does a `dead` event block later events of its aggregate) if the incident touched it.
4. Update this runbook where a step was wrong or missing; add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs the mock payment adapter, the inbox table and a re-drive path: inject a poison event, a duplicate and an out-of-order webhook, then run the Diagnosis queries and reconcile |

## Open points
- DR-13 and ADR-002: provider, signature scheme, retry behaviour, delivery dashboard and support channel.
- REQ-007 OD-1: final payment state list; DR-30.
- DR-54: whether `dead` events block later events, polling interval, batch size, `LISTEN/NOTIFY` with the pooler.
- DR-22: alert thresholds for webhook lag, queue lag and mismatch; on-call.
- Hold behaviour during a provider outage (DR-25 and DR-09 follow-up).
- A supported re-drive tool for dead or stuck events does not exist; this is the most important missing control for this runbook.
