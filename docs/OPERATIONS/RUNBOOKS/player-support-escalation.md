# Runbook: player support and escalation (helping players)

- **Owner (role):** Support lead with the platform operations lead; escalation owners are Engineering (technical), Finance (money), Security (accounts and fraud), Legal (disputes, data requests, minors) and Product (policy); proposed, no named people
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There are no players, no support team, no ticketing tool, no support elevation tool, no contact channels, no payment provider in live mode and no service levels. Nothing here has been followed.
- **Related alerts, requirements and ADRs:** REQ-001 (sign-in, recovery, lockout: T1-AC-075, 078, 079), REQ-005 (holds and bookings: T1-AC-015, 016, 017, 019, 091, 092, 095), REQ-007 (payments and refunds: T1-AC-023, 024, 025, 133, 134, 137), REQ-008 and REQ-009 (profile visibility, blocks, open matches: T1-AC-027, 029, 146, 147, 148, 194, 196), REQ-017 (notifications: T1-AC-053, 054, 105, 106), REQ-018 (reviews and disputes: T1-AC-057, 208, 209, 210, 211, 212), REQ-021 (audit, data requests, consent: T1-AC-064, 065, 112, 113), REQ-022 (support elevation: T1-AC-069, 117, 118, 120), DR-09 (late payment: re-validate, confirm only if the slot is free, otherwise refund), DR-16 (approval limits, elevation), DR-17 (venue-initiated cancellation), DR-18 (notification channels), DR-21 (retention), DR-22 (service levels), BR-007 (cancellation), BR-016 (AI cannot approve money), `vendor-support-escalation.md`, `incident-response.md`, `payments-webhook-backlog.md`, `tenant-data-exposure.md`, `provider-outage.md`, `data-retention.md`, `audit-log-review.md`.

**Scope.** "Player" means an end user who searches, books, pays, joins open matches, registers for tournaments or reviews venues. Support for venues and organizers is `vendor-support-escalation.md`; shared rules are stated here again so this file stands alone.

**Status.** Service levels, support hours, channels, tools, refund and goodwill limits, the age threshold for minors (ADR-011) and the maximum length of an elevation are **not decided** and left blank. **[when built]** marks tools that do not exist; **[policy needed]** marks undecided policy; **[approval]** needs a named human. This file contains no personal data, payment details or ticket content and must stay that way: tickets carry **identifiers** (user, booking, payment, refund, ticket IDs), never copied personal data, card details, OTPs or documents.

## When to use this
A player (or someone on their behalf) contacts the platform, or staff notice a player-side problem, about: sign-in and account recovery, a booking or hold, a charge, refund or receipt, a venue cancelling or not honouring a booking, no-show or check-in, notifications not arriving, open matches and messages, profile visibility and blocks, reviews and disputes, tournament registration, data and privacy requests, safety or conduct, or suspected fraud.

## Impact and severity
Players are the platform's public face: a wrong charge, a lost booking or an unanswered safety report does harm quickly. The commonest serious failures are **acting for an impostor** (account takeover, refund to the wrong person) and **telling a player something untrue** (a refund promised, a booking "confirmed" that is not). Severity follows `incident-response.md` (proposed, not approved). **Several players with the same problem, any money wrong at scale, a possible exposure of another person's data or a suspected account takeover is an incident, not a ticket.**

## Principles
1. **Verify before you act.** Confirm the requester controls the account through the product's own verified sign-in or recovery, never through a caller's claim, a forwarded message or a name. Support never asks for passwords, OTPs, full card numbers or recovery codes, and never reads them out. Sensitive account changes (email, phone, credentials) are done by the player in the product, not by support. **[policy needed]**
2. **Least access.** Support has no standing access to player data (role SUP). It uses a **time-limited, reason-recorded, read-only-by-default elevation** approved per policy and audited (REQ-022, T1-AC-069, 118). Try to solve the case from what the player can see or share first.
3. **Support cannot do money or policy.** Support does not approve refunds above its threshold, edit ledger or audit rows, override booking rules, edit or remove reviews, or decide disputes (T1-AC-134, 209, 210, 211). A refund is a request in the REQ-007 flow; an AI agent never approves one (BR-016).
4. **Identifiers, not data.** Notes hold IDs and short descriptions. Evidence goes only through the approved, scanned, restricted path (T1-AC-212). Never paste secrets or personal data into tickets, chat or AI tools.
5. **One owner per case,** a clear next step and a promised update time; the player always learns the outcome.
6. **Say only what is known.** Payment status comes from the system (a verified provider event), not from the player's screenshot or the browser return (T1-AC-024). Do not promise refunds, compensation or outcomes the policy and evidence do not support, and do not speculate about cause.
7. **Safety first.** Reports of harm, threats, harassment, a minor at risk or a venue safety problem go to the safety route at once, ahead of anything else.
8. **Be fair and neutral** between player and venue; do not disclose one party's personal data to the other beyond what the product already shows.
9. **Spot patterns** and feed them back (defects, help content, policy).

## Intake
1. **Channels (to be decided):** in-product help, a monitored mailbox, in-app report buttons, an urgent route for a booking happening soon. **[policy needed]**
2. **Record:** user ID (verified), category, severity, booking, payment and venue IDs, time of first report, the player's wish, the language (Thai or English, T1-AC-107).
3. **Verify** the requester (principle 1). If it looks like social engineering (urgency, pressure to bypass a check, a request to change contact details or send a refund elsewhere), stop and escalate to Security without revealing what is checked.
4. **Classify** using the table, acknowledge within the service level (to be set), and tell the player what happens next. **[policy needed]**
5. **Time-critical cases** (a booking in the next hours, a charge with no booking, a safety report) are marked urgent and handled first.

## Triage and routing
| Category | First response by support | Escalate to | Runbook or rule |
|---|---|---|---|
| How-to, search, app questions | Answer from approved guidance | none | Help content **[when built]** |
| Cannot sign in, recovery, lockout, OTP not arriving | Point to the in-product recovery; explain lockout without saying whether an account exists (T1-AC-078); do not reset by hand | Engineering if the flow fails; Security if lockout looks like an attack | REQ-001, T1-AC-075, 079 |
| Suspected account takeover | Tell the player to recover through the product; open an incident | **Security at once** | `incident-response.md` |
| Booking missing, wrong status, double booking | Collect booking IDs and times; never edit bookings | **Engineering at once** if a confirmed booking is missing or overlaps | T1-AC-015, 017, 091, `incident-response.md` |
| Charged but no booking, or a hold that expired | Check status in the system; explain the rule: late payment is re-validated and refunded automatically if the slot is gone (DR-09, T1-AC-092, 137) | Finance if no automatic outcome appears | `payments-webhook-backlog.md`, REQ-007 |
| Refund request or cancellation | Show the policy snapshot that applied at booking (T1-AC-019); open the request in the REQ-007 flow | Finance approver above threshold; Product for gaps | BR-007, T1-AC-025, 134 |
| Venue cancelled or closed the court | Confirm with the venue-side record; start the venue-initiated cancellation path | Operations; Finance for refunds; Product for compensation policy | DR-17 |
| Wrong price, fee or receipt | Compare with the stored quote; do not adjust | Finance or Engineering | REQ-006, REQ-007 |
| Notification not received or duplicated | Check delivery status; essential messages are sent regardless of preferences (T1-AC-105) | Engineering if dead-lettered (T1-AC-106) | REQ-017, DR-18 |
| Open match, messages, blocks, unwanted contact | Explain blocks and visibility (T1-AC-029, 146); take the report | Moderation; Safety route if threats | REQ-008, REQ-009, T1-AC-032 |
| Reviews and disputes | Explain the review and dispute rules; support cannot remove or edit a review (T1-AC-209) | Dispute handler or moderator | REQ-018, T1-AC-057, 210, 211 |
| Tournament registration, results | Guide on the flows; do not change entries or results | Tournament operations | REQ-010 to REQ-014 |
| Data request (access, correction, deletion, consent) | Log it as a data request; do not export or delete | Data protection owner and Legal | REQ-021, T1-AC-065, 112, 113, `data-retention.md` |
| Player is under the age threshold, or a parent or guardian writes | Do not enable restricted features; collect no extra data | Legal and Product | ADR-011, T1-AC-148, 196 |
| Safety, harassment, injury, threats, legal threats, media | Brief holding reply only | **Safety route, Legal and Security at once** | `incident-response.md` |
| Fraud, chargeback, payment dispute with the bank | Explain the process; do not discuss internal risk rules | Finance | REQ-007 |
If a case fits several rows, handle safety, then money, then the rest.

## Support elevation (when support must see account data)
1. First try without access: ask the player for the booking ID they can see, use public or non-personal system status, or ask the player to confirm what the app shows.
2. If access is needed, request an elevation with the ticket reference, the minimum scope, the shortest useful duration and **read-only** by default. **[approval]** by the named approver per DR-16 **[policy needed]**.
3. The grant expires by itself (T1-AC-117). While elevated, look only at what the case needs; no changes, no exports, no copying into tickets; writes are denied and audited (T1-AC-118).
4. End the elevation when finished; record IDs and the conclusion in the ticket. Sampled elevations are reviewed in `audit-log-review.md`.
5. Staff do not work cases for people they know; reassign (T1-AC-120).

## Handling and escalating (procedure)
1. **Acknowledge** with a reference number and the time of the next update, in the player's language, using approved wording.
2. **Investigate** using IDs and correlation IDs with minimum access; reproduce only with synthetic data, never another player's real account.
3. **Resolve at the lowest safe level.** For anything outside support's authority, escalate with a **complete handover**: IDs, timeline, what was checked, what the player expects, urgency and the promised update time. The player should not have to repeat the story.
4. **Money:** payment state comes from the ledger and verified provider events. Refunds are requested in the REQ-007 flow and approved by the right human; corrections are compensating entries only (T1-AC-132). Never promise an amount or date before approval and the provider's result.
5. **Workarounds** must be safe and approved (for example, telling the player to check the booking status and not to pay twice); never ones that weaken controls or involve sharing credentials.
6. **Update** the player at the promised times even if there is no news; give a clear reason for a refusal and the next step if they disagree.
7. **Close** only when the player confirms or the agreed time has passed; record the outcome and link related tickets, incidents and defects.
8. **Out of hours:** urgent categories (booking correctness in the next hours, money, security, safety) use the on-call route (`on-call-handover.md`); the player gets an honest message about timing.

## Special situations
- **Provider or platform outage:** use the approved outage message and do not handle each player individually; see `provider-outage.md` and `incident-response.md`.
- **Booking elsewhere in the system conflicts with what the player holds** (for example, after a recovery): Engineering decides the facts from records; support does not confirm or cancel on its own (`disaster-recovery.md`).
- **Abusive or threatening players:** keep records factual, stop engaging beyond policy, and involve the support lead and Legal.
- **Vulnerable users, minors or accessibility needs:** keep communication simple, avoid collecting extra data and ask the owner for guidance (ADR-011).
- **Requests from third parties** (police, lawyers, employers, parents): never answer directly; route to Legal.

## Rollback or recovery
Support actions are mostly reversible by design. If support acted for the wrong person, viewed the wrong data or shared a detail it should not have, stop, tell the support lead, record it and treat it as an incident if personal data was involved (`tenant-data-exposure.md`). A wrong promise is corrected promptly and honestly with the owner of the matter.

## Verification
- Closed cases show a verified requester, the minimum access used, the outcome and the elevation reference where applicable.
- No ticket holds secrets, card details, OTPs or personal data beyond identifiers; canary and log scans pass (T1-AC-115).
- Escalations had complete handovers and an acknowledged owner; response and resolution times are recorded against the service levels once set.
- Refunds linked to cases went through the REQ-007 approvals; none was approved by support above its threshold or by an AI agent.
- Recurrent causes became defects, help content or policy changes.

## Escalation and communication
- **Support lead:** conflicts, complaints about support, policy gaps, repeated issues.
- **Incident commander:** several players affected, money or security at scale.
- **Security:** impersonation, takeover, suspicious requests.
- **Finance, Legal, Product:** as in the routing table; Legal approves any statement about liability, fault, data protection duties or legal consequences. Legal decides any notification to players or authorities and its timing; this runbook states no deadlines.
- **Players:** approved templates, plain Thai and English, no blame, no other person's data, no internal risk criteria.
- **Venues:** coordinate through `vendor-support-escalation.md` when a case involves both sides.

## After the event
1. Review a sample of cases regularly (proposed: monthly) for verification discipline, elevation use, tone and accuracy.
2. Track top causes, repeat contacts and time to resolve; feed them to Product and Engineering; update help content and this runbook.
3. Add tools: ticketing with restricted fields, templated handovers, a support console with elevation, alerts for repeated failed verifications.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal: a table-top with support, Finance and Security covering an impostor asking to change an account email, a charge with no booking, and a safety report; then a staging exercise with the elevation tool and synthetic players |

## Open points
- DR-16: elevation approval and maximum duration; refund and goodwill thresholds support must not exceed.
- DR-22: severity, response targets, support hours, on-call for urgent player issues.
- Channels, tooling, templates, help content and a status page (DR-18 covers notification channels only).
- Player identity verification beyond sign-in (REQ-001 OD-1 on identifiers) and how recovery works for a player who lost their phone.
- DR-17: venue-initiated cancellation and compensation that support must explain.
- ADR-011 and the minors policy; guardians' rights.
- DR-21: retention of tickets, recordings and chat; privacy rules for support data; data-request owner and process.
- Staffing: with a very small team, separation of duties and after-hours cover are hard; record that risk.
- Language coverage and accessibility of support channels.
