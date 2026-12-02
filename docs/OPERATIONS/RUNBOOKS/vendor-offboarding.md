# Runbook: vendor offboarding (venue or organizer leaves the marketplace)

- **Owner (role):** Platform operations lead, with Finance operations for money, Legal for obligations, and Support for players (proposed; no named owners)
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. No vendor exists, there is no venue or booking data, no settlement or payout code, no admin tooling, and no offboarding policy. Nothing here has been followed.
- **Related alerts, requirements and ADRs:** REQ-002 (venue statuses and transitions, DR-12), REQ-003 (archive allowed only with no future active bookings; history stays readable, T1-AC-011), REQ-005, REQ-006, REQ-007 (settlement, refunds, chargebacks, T1-AC-136), REQ-010 to REQ-014 (tournaments run by organizers and court grants, ADR-013), REQ-015 (memberships and packages), REQ-018 (reviews), REQ-019 (reports and exports), REQ-021 (audit, DSR, retention, legal hold), REQ-022 (suspension T1-AC-119, support elevation), BR-002, BR-007, BR-017, BR-018, DR-13 and ADR-002 (settlement and payout model), DR-16 (approvals), DR-17 (venue-initiated cancellation, notice, compensation, refund path), DR-21 (retention), DR-23 (verification and KYC), `data-retention.md`, `incident-response.md`, `tenant-data-exposure.md`, `secret-rotation.md`.

**Scope and interpretation.** "Vendor" here means a **marketplace tenant**: an organization that owns venues (and their staff) or that organizes tournaments, and that is leaving, being removed, or closing. If you meant ending the relationship with a **third-party provider** (payments, SMS, hosting and so on), that is a different procedure not covered here; see `provider-outage.md` and `secret-rotation.md` for the pieces that exist, and tell me if you want a separate runbook.

**Status.** There is **no approved offboarding policy**. Notice periods, whether the platform may refuse or delay an exit, fees and clawbacks, who holds funds, compensation to players and the contract terms with vendors are **not decided** (DR-13, DR-16, DR-17, DR-21) and some are legal matters. Steps that depend on them are marked **[policy needed]**. Items marked **[when built]** need tools that do not exist. This file contains no personal data, contract terms or account details and must stay that way.

## When to use this
- A vendor asks to leave, close a venue or stop organizing events.
- The platform ends a vendor for cause (fraud, safety, repeated policy breach, failed re-verification) or after a legal order.
- A vendor is acquired, changes legal entity or transfers ownership (treat as re-review, BR-002; may be an exit of the old entity).
- A vendor becomes unreachable, insolvent or disappears with bookings pending.
For a suspected exposure or abuse by the vendor use `incident-response.md` and `tenant-data-exposure.md` first; suspension (REQ-022) is the immediate containment, and offboarding follows.

## Impact and severity
Players with future bookings, organizers with registered participants, money in flight, and data held about the vendor's customers and staff are all affected. An orderly exit is normally planned work; an **uncontrolled exit** with paid bookings, unpaid settlements or exposed data is an incident (proposed severity per `incident-response.md`). The cardinal rules: **no player loses a paid booking or money silently, no ledger or audit record is deleted, and no one keeps access they should not have.**

## Principles
1. **Decide the exit type first:** voluntary and planned, for cause, urgent safety or legal, or abandonment. The type sets notice, approvals and what may be forced. **[policy needed]**
2. **Player and participant protection comes first.** Future bookings, memberships, lessons and tournament entries are honoured, transferred, or refunded through the **approved refund path**; nothing is cancelled quietly (DR-17, BR-007).
3. **Money moves only through the ledger and approvals.** Final settlement, payouts, chargebacks and clawbacks follow REQ-007 and the approval thresholds; no manual balance edits; AI cannot approve (BR-016).
4. **History is kept.** Archival is soft: bookings, ledger, audit, published results and reviews remain readable per retention (BR-017, AGENTS.md); personal data is minimised per `data-retention.md`, not hard-deleted.
5. **Access ends cleanly and on time:** staff, API credentials, sessions, court grants, exports and support elevation are all revoked, in the right order.
6. **Every step is audited and approved by a named person;** a vendor's own claims of authority are verified before any action.

## Preconditions and checks (before touching anything)
1. **Authority and identity:** confirm the request comes from an owner or an authorised representative through the approved verification path, not from an email alone. For disputes over who controls the organization, stop and involve Legal. **[policy needed]**
2. **Inventory what the vendor has,** with counts and identifiers only:
   - venues, courts and their statuses; open blackouts and maintenance
   - future bookings by state (`held`, `awaiting_payment`, `confirmed`, `checked_in`), including recurring or pay-later ones in launch scope (DR-10)
   - memberships, packages and entitlements with remaining balances (REQ-015), and coach lessons (REQ-016)
   - tournaments, registered participants, paid entries, schedules, and court grants given to or received from other organizations (ADR-013)
   - open disputes, reviews, refund requests and chargebacks
   - settlement periods not yet closed or paid; balances owed either way; held reserves
   - staff accounts and roles, API keys or integrations, webhooks, feature flags, exports, documents and verification files
   - notifications and communications scheduled
3. **Check holds and obligations:** active legal holds, regulatory or tax duties, open DSRs, and incidents involving the vendor. A hold may block deletion or transfer. **[approval]**
4. **Decide the target date and sequence** with Finance, Support and Legal, and write the plan down with owners.

## Procedure
**[approval]** needs a named approver recorded in the timeline; **[destructive]** cannot be undone; **[policy needed]** depends on an undecided rule.

### 1. Freeze new exposure
1. Stop new inflow without hurting existing customers: unpublish or suspend the venue for new holds (`published` to `unpublished`/`suspended`, REQ-002, T1-AC-119), close registration for the vendor's events, stop selling memberships and packages. Existing confirmed items are not touched yet. **[approval]**
2. Remove the vendor from search and ranking within the freshness bound; verify it is gone from results (T1-AC-123).
3. Preserve evidence if the exit is for cause (logs, audit events, communications) before further changes.

### 2. Resolve future bookings, entries and entitlements
For each category, choose one of: **honour** (the vendor serves them until a stated end date), **transfer** (to another venue or organizer with the customer's consent), or **cancel and refund** through the approved path. **[policy needed]** (DR-17: notice, compensation, who bears fees).
- **Bookings:** notify players with clear wording, the options and a date; process cancellations as venue-initiated with the approved refund route and no player fee; check that late payments for expired holds are refunded (DR-09). Never double book while transferring (ADR-014).
- **Memberships and packages:** compute remaining entitlements from the ledger (REQ-015); honour, transfer or refund by the stored policy snapshot (T1-AC-202); do not forfeit by default. **[policy needed]**
- **Lessons:** reconcile coach, court and payment shares by the versioned split terms (T1-AC-205).
- **Tournaments:** the organizer's event follows its cancellation path: every paid entry is routed to the approved refund path and participants are notified (T1-AC-153); alternatively transfer the event to another verified organizer with approval. Court grants to or from other organizations end as of the exit date.
- **Courts:** archive only when no future blocking bookings remain (REQ-003 archive rule); history stays readable (T1-AC-011).

### 3. Money: final settlement and payouts
1. **Close the settlement period** and produce the itemised statement: gross, discounts, fees, refunds, chargebacks and net payable, equal to ledger balances (T1-AC-136). **[when built]**
2. **Decide reserves:** whether to hold back an amount for refunds or chargebacks that may still arrive, for how long, and under which agreement. **[policy needed]** (DR-13, Legal)
3. **Pay out or recover:** execute the final payout, or collect amounts owed by the vendor, only through the approved REQ-007 flow with dual control where required (DR-16). Payout execution and beneficiary verification are not decided (ADR-002). **[approval]**
4. **Chargebacks and disputes after exit:** keep a process and owner for items that arrive later; the vendor remains reachable for them contractually. **[policy needed]**
5. Provide the vendor a final statement and tax documents as Finance and Legal require (DR-14). No manual edits of ledger rows; corrections are compensating entries only.

### 4. Data, access and integrations
1. **Revoke access in this order:** active sessions and refresh families, staff memberships and grants (T1-AC-077: effective within the propagation bound), API keys and webhooks issued to or by the vendor, support elevations, scheduled exports and export links (T1-AC-182). Rotate any shared secret per `secret-rotation.md`. Keep one named contact for settlement and disputes with a restricted, time-boxed role. **[approval]**
2. **Data return:** offer the vendor an export of **their own** tenant data (reports, customer lists they are entitled to, statements) through the approved, audited export path, scoped by tenant and with an expiring link; never include other tenants' data (T1-AC-184). **[policy needed]** on what a vendor may take (customer data belongs to its own privacy roles, DR-21).
3. **Customer data:** players' bookings and history remain with the platform per retention; vendor staff and personal data about the vendor's own individuals are minimised or pseudonymised per `data-retention.md`. Records under legal hold, financial or audit categories are kept. **[approval]**
4. **Public content:** remove or archive the venue page, photos and public tournament pages per policy; keep published results and reviews that the rules require to stay (REQ-018). Reviews cannot be edited or suppressed by the vendor (T1-AC-209).
5. **Verification files and documents** (C3): restrict access, retain per schedule, delete only when the schedule allows. **[approval]**

### 5. Close the organization
1. Set final statuses (`archived` for venues and courts after all conditions hold; the organization marked closed in the supported way) **[when built]**; verify no future blocking occupancy, open payment or open dispute remains, or that each has an owner.
2. Confirm notifications to the vendor, players and, where required, other organizers were sent and recorded.
3. Record the offboarding: exit type, dates, approvers, counts (bookings, entries, entitlements honoured, transferred and refunded), final settlement reference, access revoked, data retained and why. Use identifiers, not names or amounts that identify individuals.

## Rollback or recovery
Offboarding steps are mostly not reversible once refunds or payouts are made. Before irreversible steps, check the plan with the approver. If an exit was started in error, **reinstate** through the supported path (REQ-022 reinstatement), restore the venue statuses, tell affected players and re-open sales only after Finance and Support confirm nothing was lost. Do not recreate deleted data; use backup restore only as a last resort (`database-restore-drill.md`) and with approval.

## Verification
- No future blocking booking, paid entry or active entitlement is left without an outcome, and every affected player has a recorded outcome and a notification.
- Ledger balances; the final statement equals the ledger; payouts or recoveries are recorded; no unexplained balance remains.
- All vendor access, keys, webhooks, grants and links are revoked (negative checks with synthetic or test accounts, never with real credentials), and the time of revocation is recorded.
- Search and public pages no longer show the vendor; archived history remains readable by those entitled to it.
- Retention and legal-hold rules were applied; no protected record was deleted; the data export contained only the vendor's own data.

## Escalation and communication
Escalate to Legal for disputes, insolvency, legal orders or fraud; to Finance for reserves, payouts and chargebacks; to the incident commander if players or money are at risk. Communicate with players, organizers and the vendor using wording approved by Product and Legal: what changes, what the person should do, by when and where to get help. Never disclose the vendor's commercial terms or reasons for a termination for cause to players.

## After the event
1. Offboarding record kept with the vendor's closing documents (not in public places), and an incident record if it was one.
2. Review what the exit exposed: missing tooling, unclear policy, orphaned data, slow approvals. Add tests for the status transitions and access revocation (REQ-002, REQ-022) and tag them with the relevant T1-AC IDs.
3. Update this runbook and the policy documents; add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs a staging environment with two synthetic vendors, bookings in several states, a membership and a tournament, the mock payment adapter and the settlement report: offboard one vendor end to end and check the verification list |

## Open points
- **Offboarding policy and contract terms:** notice periods, exit for cause, reserves and clawbacks, rights over customer data, liability and who bears refund fees (DR-16, DR-17, DR-21; Legal and Finance).
- ADR-002 and DR-13: settlement, payout, beneficiary verification and chargeback liability.
- DR-17: venue-initiated cancellation, notice, compensation and the refund route (workshop `WORKSHOP_DR-17.md`).
- DR-23: verification and KYC, including re-verification and what removal means for official events.
- Whether memberships and packages purchased from a leaving vendor can be transferred or must be refunded (REQ-015, DR-44).
- A tool for offboarding, an organization-level close status and reinstatement flow are not designed; the venue status set exists in REQ-002 but no organization-level close is specified.
- Handling an unresponsive or insolvent vendor with funds in flight is a legal question.
