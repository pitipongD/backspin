# Runbook: external provider outage or degradation

- **Owner (role):** Operations lead with the owner of the affected integration (payments engineering, notifications, identity); proposed, no named owners
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. No provider is chosen (payments DR-13, notifications DR-18, SMS and identity DR-04, maps DR-19, hosting DR-15), no adapter exists except a planned mock, and there are no timeouts, circuit breakers or alerts to rely on yet. Nothing here has been followed or tested.
- **Related alerts, requirements and ADRs:** REQ-024 (T1-AC-140 degradation, T1-AC-141 alerts), REQ-005 and REQ-007 (provider outage keeps a booking `awaiting_payment` until expiry; T1-AC-133 idempotent retry, T1-AC-137 late payment), REQ-017 (T1-AC-054, 104, 106, 108, 109), REQ-001 (verification provider outage), ADR-007 and DR-54 (outbox retries), ADR-014 (occupancy), DR-09 and DR-25 (hold and late payment policy), `incident-response.md`, `payments-webhook-backlog.md`.

**Status.** Written provider-neutral because no provider is chosen. Steps marked **[when built]** depend on controls that exist only as requirements (circuit breakers, status banners, feature flags, alerts). Hold-extension behaviour during an outage is **not decided**. This runbook contains no secrets or personal data and must stay that way, including in tickets and provider support cases.

## When to use this
- A provider's status page reports an incident, or our timeouts, error rate or retry counts to a provider rise and persist (T1-AC-141 **[when built]**).
- Payments cannot be created or confirmed, OTP or verification messages do not arrive, notifications are not delivered, maps or search dependencies fail, file scanning or storage is unavailable, or the hosting platform degrades.
- Players, venues or staff report the symptom and no internal cause is found.

## Impact and severity
Classify with `incident-response.md` (proposed levels, not approved). Starting points: payment creation or confirmation unavailable is SEV2 and rises to SEV1 if money may be wrong; sign-in blocked for everyone by an OTP outage is SEV2; notification delays are usually SEV3 unless OTP or payment status messages are affected; any sign of wrong amounts, duplicate charges or unverified confirmations is SEV1 and moves to `payments-webhook-backlog.md`.

## Diagnosis
1. **Is it them or us?** Check the provider's status page and support channel (channel and contact are not yet known), our own error rate, latency and timeout counts by provider, and whether other providers and our database are healthy. Compare with a deploy or configuration change in the last hours (credentials, webhook secrets, IP allow lists, certificate expiry).
2. **What kind of failure?** Hard outage, slow responses, partial failure (one method or region), wrong results, rate limiting by the provider, or authentication failing (expired or rotated credential). Each needs a different response; a credential problem is ours to fix.
3. **Which journeys depend on it?**
   | Provider | Journeys affected | Documented safe behaviour |
   |---|---|---|
   | Payment | Create payment session, confirm payment, refunds, reconciliation import | Booking stays `awaiting_payment` until the hold expires; no phantom confirmation, no duplicate charge; retries reuse the idempotency key (REQ-005, REQ-007, T1-AC-133) |
   | SMS or OTP | Sign-in, verification, MFA | Show a pending state; no partial identity; expired OTPs are not sent late (REQ-001; REQ-017 T1-AC-109) |
   | Email, push, LINE | Booking and payment status messages, reminders | Retry with backoff; other channels unaffected; no business state change; failures to the dead-letter view (T1-AC-054, 106) |
   | Maps or search dependency | Venue discovery | Fall back to a district-based search or a clear error (DR-19) **[when built]** |
   | File storage or malware scanning | Venue verification documents, evidence uploads | Uploads fail closed: unscanned files are not retrievable (T1-AC-085, 212) |
   | Hosting, network, DNS, TLS | Everything | Readiness fails, load shed, `database-restore-drill.md` only if data is lost |
4. **How long and how many?** Count affected requests, holds in flight and queued messages. Record the start time; hold expiry windows (set by DR-25) decide how fast users are harmed.

## Mitigation steps
Safe-first. **[approval]** needs a named human decision in the incident timeline. **[destructive]** cannot be undone.
1. **Do not make correctness worse to look available.** Never bypass signature checks, MFA, payment verification or hold expiry to work around a provider problem.
2. **Stop making it worse:** if our retries are amplifying the problem or hitting provider rate limits, reduce concurrency or pause the affected outbox consumers rather than letting attempts run to `dead` (ADR-007; a dead event needs a decision, DR-54). Events must be kept, not purged. **[destructive if purged]**
3. **Payment provider down:**
   - Let bookings stay `awaiting_payment` and let holds expire on schedule. Whether holds may be **extended** during an outage is undecided; do not extend them ad hoc because that blocks slots for everyone else and risks overlapping occupancy (ADR-014). If Product wants a temporary extension, record the decision and its duration **[approval]** and use the supported mechanism **[to be built]**.
   - Show players the server-confirmed status only (REQ-023 T1-AC-190); a redirect proves nothing (T1-AC-024).
   - If the provider later delivers payments for expired holds, follow DR-09: re-validate, confirm only if the slot is free, otherwise automatic refund (T1-AC-137).
   - Consider a feature flag to stop new checkouts with a clear message **[when built]**; this protects players better than letting them hit timeouts. **[approval]**
4. **OTP or identity provider down:** keep sign-in pending with a clear message. Do not disable MFA or accept unverified identifiers, and do not give support a way to bypass verification. If a second channel exists and is approved (DR-04), switch to it **[when built]**; switching providers in an emergency needs a prepared adapter, which does not exist yet.
5. **Notification provider down:** let the outbox retry; prioritise OTP and payment status over marketing or reminders if the provider is slow **[when built]**; do not duplicate messages when switching channels (T1-AC-104). Venue staff may need a manual phone call for same-day bookings: keep a list outside the system **[approval]**.
6. **Maps, search or storage down:** use documented fallbacks; do not serve unpublished or unscanned content as a workaround.
7. **Credential or certificate problem on our side:** rotate through the secret store, confirm with a provider test call, and check every environment. Never paste credentials into tickets or chat.
8. **Communicate early:** a short status message to players and venues saying what is affected, what to do (for example "do not pay twice; check your booking status") and when the next update comes. Product approves the wording.
9. **Contact the provider** through the channel in the agreement with identifiers and timestamps only, never personal data; open a case and record its reference in the timeline.

## Rollback or recovery
When the provider recovers: restore concurrency gradually, re-enable paused consumers one at a time and watch error rate, lag and attempts after each step. Re-drive stuck or `dead` events only through the supported, idempotent path **[to be built]**; do not edit queue rows by hand. Re-enable checkouts only after a successful synthetic payment in the mock or the provider's test mode, not a live charge. Remove temporary banners and flags and record each in the timeline.

## Verification
- Provider calls succeed at the normal rate and latency for a sustained period; timeouts and retries returned to baseline.
- **Payments:** every payment initiated or received during the window is accounted for: each one is confirmed, expired, or refunded by policy; reconcile with the provider's data (T1-AC-026, T1-AC-135) **[when built]**; ledger balanced; no overlapping occupancy.
- **Identity:** no accounts were created or elevated without verification during the window.
- **Notifications:** queued OTP and status messages were sent or correctly expired; the dead-letter view is empty or each item has an owner.
- Affected users have a correct, server-confirmed status.

## Escalation and communication
Escalate to the incident commander when the outage affects payments or sign-in for more than a short period (proposed: 15 minutes), when money may be wrong, or when there is no provider ETA. Inform Finance for payment outages and Legal if personal data or a provider security incident is involved. Provider-caused data incidents follow `incident-response.md` and `tenant-data-exposure.md`.

## After the event
1. Incident record in `docs/OPERATIONS/INCIDENTS/` with provider, window, affected journeys, counts of affected bookings and messages (no names), provider case reference and what the platform did.
2. Review the contract implications (SLA, credits) with the owner of the provider relationship; this runbook does not interpret contracts.
3. Add or fix timeouts, circuit breakers, alerts and tests tagged with T1-AC-140 and the relevant journey ACs; consider a chaos-style test with the mock provider timing out (`TEST_STRATEGY.md`).
4. Decide the open policy gaps the incident exposed (hold extension, second channel, fallback), and update this runbook and add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs the mock payment adapter with an injectable timeout and failure mode: run a checkout during the simulated outage, confirm the booking stays `awaiting_payment` and expires, deliver a late "payment succeeded" event and check DR-09 handling |

## Open points
- DR-13 (payment provider), DR-18 (notification channels and providers), DR-04 (identity and SMS), DR-19 (maps and search), DR-15 (hosting): none chosen, so provider contacts, status pages, SLAs and fallbacks are unknown.
- Hold behaviour during a provider outage (DR-25 with DR-09), including who may approve a temporary extension and how long.
- A second channel or provider for OTP and for notifications; adapters and failover are not designed.
- DR-22: alert thresholds, on-call and severity definitions; timeout and circuit-breaker values (T1-AC-140).
- A supported re-drive tool for dead or stuck events does not exist.
