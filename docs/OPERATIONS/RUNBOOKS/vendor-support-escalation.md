# Runbook: vendor support and escalation (helping venues and organizers)

- **Owner (role):** Support lead with the platform operations lead; escalation owners are Engineering (technical), Finance (money), Security (access and fraud), Legal (disputes and obligations) and Product (policy); proposed, no named people
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There are no vendors, no support team, no ticketing tool, no support elevation tool, no contact channels and no service levels. Nothing here has been followed.
- **Related alerts, requirements and ADRs:** REQ-022 (support elevation: reason, scope, duration, read-only by default, expiry; T1-AC-069, 117, 118; suspension T1-AC-119; reviewer conflict T1-AC-120; admin endpoints need a platform role and MFA, T1-AC-122), REQ-018 (reviews and disputes: T1-AC-057, 209, 210, 211, 212), REQ-007 (refunds with approval, settlement statement T1-AC-136, chargebacks), REQ-002 and REQ-003 (venue, staff, courts), REQ-005 and REQ-006 (bookings, price rules, cancellation policy, BR-007), REQ-017 (notifications), REQ-021 (audit, DSR, T1-AC-116), `AUTHORIZATION_MATRIX.md` (role SUP: platform support, tenant data only through an elevation), DR-16 (elevation approver and maximum duration, suspension), DR-17 (venue-initiated cancellation), DR-21, DR-22, `incident-response.md`, `tenant-data-exposure.md`, `payments-webhook-backlog.md`, `provider-outage.md`, `vendor-onboarding.md`, `vendor-offboarding.md`, `access-review.md`, `audit-log-review.md`.

**Scope and interpretation.** "Vendor" means a **marketplace tenant**: an organization that owns venues and staff, or that organizes tournaments, as in the vendor onboarding and offboarding runbooks. Support for **players** is a related but separate process (shared rules apply where noted).

**Status.** Service levels, support hours, channels, tooling, who may approve what and the maximum length of an elevation are **not decided** (DR-16, DR-22) and are left blank here. Items marked **[when built]** need tools that do not exist. This file contains no personal data, account details or ticket content and must stay that way: tickets carry **identifiers** (organization, venue, booking, payment and ticket IDs), never copied personal data, documents or credentials.

## When to use this
A vendor contacts the platform, or platform staff notice a vendor-side problem, about: bookings and availability, pricing and price rules, payments and settlements, refunds and cancellations, staff access and invitations, reviews and disputes, listing and verification, tournament setup, reports and exports, technical errors, account security, or safety and conduct concerns.

## Impact and severity
Vendor problems hit players quickly (wrong prices, double bookings, blocked slots, missing payouts), and vendor staff can be targets of fraud and account takeover. **Handling must be fast but verified**: the commonest serious failure is acting on an unverified request that comes from an impostor. Proposed severity follows `incident-response.md` (not approved): anything that looks like a **platform-wide fault, money wrong at scale, tenant data exposed or an account takeover is an incident, not a ticket**.

## Principles
1. **Verify before you act.** Confirm that the requester is an authorised person for that organization through the product's verified identity, not by an email claim, caller ID or a forwarded message. The more sensitive the request (payout details, staff access, price, bank or owner changes), the stronger the check; sensitive changes are done by the vendor in the product, not by support on their behalf. **[policy needed]**
2. **Least access.** Support has no standing access to tenant data (role SUP). It uses a **time-limited, scoped, reason-recorded elevation**, read-only unless the grant says otherwise, approved per policy and audited (REQ-022). No shared accounts, no using a vendor's login, no screen sharing of credentials.
3. **Support cannot do money or policy.** Support does not approve refunds above its threshold, edit ledger or audit rows, change commission, alter settlement figures, change roles outside the supported flow, publish official results or edit or suppress reviews (REQ-007, REQ-018, REQ-022, T1-AC-209). It routes these to the owners with the approvals defined by DR-16.
4. **Identifiers, not data.** Tickets, chat and notes hold IDs and short descriptions; evidence is attached only through the approved, scanned, restricted path (T1-AC-212). Never paste secrets, documents, screenshots with personal data, or payment details.
5. **One owner per case,** a clear next step and a promised time; no case ends without the vendor knowing the outcome.
6. **Be honest about what is known.** Do not promise outcomes, payouts, refunds or fixes beyond what the approved policy and the evidence allow; do not speculate about cause.
7. **Spot patterns.** Several vendors with the same problem is an incident or a product defect, not many tickets.
8. **Protect players first** when a vendor-side problem threatens players (a safety issue, a closed court with confirmed bookings, a suspected scam); players' interests and the platform's policy take precedence over a single vendor's request.

## Intake
1. **Channels (to be decided):** in-product help, a monitored mailbox, a phone line for urgent operational problems, a dedicated channel for pilot venues. Document sharing only through the product. **[policy needed]**
2. **Record:** organization and venue IDs, requester role (verified), category, severity, affected bookings or payments (IDs), time of first report, and what the vendor wants.
3. **Verify** the requester (principle 1). If verification fails or something looks like social engineering (urgency, unusual change of bank details, a new contact asking for access, a request to bypass a control), stop and escalate to Security without revealing what is checked.
4. **Classify** the category and severity using the table below, and acknowledge to the vendor within the service level (to be set). **[policy needed]**

## Triage and routing
| Category | First response by support | Escalate to | Runbook or rule |
|---|---|---|---|
| How-to, setup help, content questions | Answer from approved guidance | none | Help articles **[when built]** |
| Court, hours, blackouts, price rules look wrong | Check with the vendor who changed what (product history); do not edit prices on their behalf | Engineering if it looks like a system fault; Product if policy | REQ-003, REQ-006, `change-management.md` |
| Booking problems (double booking, missing booking, wrong status) | Collect booking IDs and times; do not edit bookings | **Engineering immediately** if overlapping bookings or confirmed bookings missing | `incident-response.md`, ADR-014 |
| Payment, settlement, payout or chargeback questions | Explain the statement from the system view; do not promise amounts | Finance | `payments-webhook-backlog.md`, REQ-007, T1-AC-136 |
| Refund or cancellation by the venue | Explain the approved policy; open the refund request in the REQ-007 flow | Finance approver above the threshold; Product for policy gaps | DR-17, BR-007, REQ-007 |
| Staff access, invitations, role changes | The owner or manager does it in the product; support guides | Security if access looks compromised | `access-review.md`, REQ-002, T1-AC-084 |
| Suspected account takeover or leaked key | Tell the vendor to secure the account through the product; open an incident | **Security at once** | `incident-response.md`, `secret-rotation.md`, `tenant-data-exposure.md` |
| Reviews and disputes | Explain the review rules; a venue can respond or report, never edit or hide (T1-AC-209) | Moderation or dispute handler | REQ-018, T1-AC-057, 210, 211 |
| Verification, listing status, suspension | Explain the status and what is needed; do not promise approval | Operations reviewer | `vendor-onboarding.md`, REQ-002, T1-AC-119 |
| Tournament setup, results, registration | Guide on the product flows; do not publish or change results | Tournament operations | REQ-010 to REQ-014 |
| Data requests (exports, deletion, access to history) | Route to the owner of data requests; do not export | Data protection owner, Legal | `data-retention.md`, DSR flow, T1-AC-065 |
| Safety, conduct, fraud, legal threats, media | Do not engage beyond a holding reply | **Legal and Security / incident commander at once** | `incident-response.md` |
| Exit or complaint about the platform | Acknowledge; do not negotiate terms | Operations lead and Legal | `vendor-offboarding.md` |
If a case fits several rows, handle the safety and money rows first.

## Support elevation (when support must see tenant data)
**[approval]** needs the named approver; **[policy needed]** where DR-16 is undecided.
1. Try to solve it **without** tenant data: ask the vendor to share a booking ID, use the vendor's own view, or screen share where they control the content and no credentials appear.
2. If access is needed, request an elevation with: the organization or resource, the reason (a ticket reference), the minimum scope, and the shortest useful duration, **read-only** by default (T1-AC-069, 118).
3. The approver checks that the request matches a real case and the verified requester, then grants. The grant expires on its own and sensitive views close at expiry (T1-AC-117).
4. While elevated: look only at what the case needs, do not change data, do not export, do not copy data into tickets. Writes are denied under read-only elevation and audited (T1-AC-118). If a change is needed, the vendor makes it, or an authorised role with the proper approval does.
5. End the elevation early when finished; record in the ticket what was viewed in terms of IDs and the conclusion. The access is reviewed in `audit-log-review.md` (T1-AC-116).
6. **Conflicts of interest:** support staff do not work cases for organizations they have a link to; reassign (REQ-022, T1-AC-120).

## Handling and escalating (procedure)
1. **Acknowledge** to the vendor with a reference and a next-update time; use approved wording.
2. **Investigate** with IDs and correlation IDs, using the minimum access. Reproduce with a synthetic or the vendor's own view; never reproduce on another tenant's real data.
3. **Resolve at the lowest safe level;** if you need an action outside support's authority, escalate with a **complete handover**: IDs, timeline, what was tried, what the vendor expects, severity and the time of the next promised update. Do not make the vendor repeat themselves.
4. **Escalate by severity:** incidents go to the incident commander immediately; money and policy to their owners; anything involving possible exposure of another tenant's data stops all work in that area and goes to Security (`tenant-data-exposure.md`).
5. **Keep the vendor informed** at the promised cadence even when there is no news; give workarounds that are safe and approved (for example blocking a slot with a blackout, asking players to check their booking status), never workarounds that weaken controls.
6. **Close the case** only when the vendor confirms or the agreed time has passed, with the outcome and any follow-up recorded; link related tickets, incidents, change records and defects.
7. **Out of hours:** urgent categories (booking correctness, money, security, safety) follow the on-call route (`on-call-handover.md`); other cases wait for the next working period with an honest message about the delay.

## Rollback or recovery
Support actions are mostly reversible by design (a note, a ticket state, a short elevation). If an action was wrong (wrong person helped, wrong data viewed, a private detail shared), stop, tell the support lead, record what happened, and treat it as an incident if personal data or another tenant's information was involved (`tenant-data-exposure.md`). A wrong promise to a vendor is corrected promptly and honestly with the vendor, with the owner of the matter.

## Verification
- Each closed case shows a verified requester, the minimum access used, a recorded outcome and, where applicable, the elevation reference and its expiry.
- No ticket contains secrets, documents or personal data beyond identifiers; spot checks and log or canary scans pass.
- Escalations had complete handovers and were acknowledged by the owner; response and resolution times are recorded against the service levels once set.
- Sampled elevations map to tickets and are within scope and duration (`audit-log-review.md`).
- Recurrent causes were turned into defects, help content or policy changes.

## Escalation and communication
- **Support lead:** conflicts, complaints about support, unclear policy, repeated vendor issues.
- **Incident commander:** anything affecting several vendors or players, or money or security at scale.
- **Security:** impersonation attempts, account takeover, suspicious access requests, leaked credentials.
- **Finance / Legal / Product:** as in the routing table. Legal approves any statement about liability, fault or legal consequences.
- **Vendors:** use approved templates; avoid blame; do not disclose other vendors' or players' information; do not discuss internal risk criteria.
- **Players:** when a vendor issue affects players, Support and Product coordinate the player message (`incident-response.md`, `provider-outage.md`).

## After the event
1. Review a sample of cases regularly (proposed: monthly) for quality, verification discipline, elevation use and tone; coach and fix gaps.
2. Track top causes, repeat contacts and time to resolve; feed them to Product and Engineering; update help content and this runbook; add a row below.
3. Add or fix tools: a ticketing system with restricted fields, a templated handover, a support console with elevation, and alerts for repeated failed verifications.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal: a table-top with support, operations, Finance and Security covering an impostor requesting a bank-detail change, a double-booking report, and a request that needs elevation; then a staging exercise with the elevation tool and two synthetic tenants |

## Open points
- DR-16: who approves elevation, its maximum duration, who may suspend; refund and payout approval thresholds that support must not exceed.
- DR-22: severity, response targets, support hours and on-call for urgent vendor issues; service levels per severity.
- Support channels, tooling, templates, help content and a status page are not chosen (DR-18 covers notification channels).
- Identity verification for vendor contacts (DR-04) and the stronger checks for sensitive requests.
- DR-17: venue-initiated cancellation and compensation rules that support must explain.
- DR-21: retention of tickets and recordings, and the privacy rules for support data.
- Staffing: with a very small team, separation of duties, independent approval and after-hours cover are hard; record that risk.
- Language and accessibility needs (Thai and English support) and the escalation path for vendors who are individuals rather than companies.
