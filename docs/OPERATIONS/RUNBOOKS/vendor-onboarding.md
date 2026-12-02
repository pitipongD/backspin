# Runbook: vendor onboarding (venue or organizer joins the marketplace)

- **Owner (role):** Platform operations lead, with Finance operations (payouts), Legal (terms and verification) and Support (venue success); proposed, no named people
- **Last rehearsed (date, environment, result):** **Never.** Draft written 2026-12-02. There is no venue or organization data, no identity system (DR-04), no review queue, no admin tooling, no document upload with malware scanning, no payment provider and no payout path. Nothing here has been followed. The venue statuses are decided (DR-12) but the transition table is still a proposal.
- **Related alerts, requirements and ADRs:** REQ-002 (onboarding flow; venue statuses `draft`, `pending_review`, `approved`, `published`, `rejected`, `suspended`, `unpublished`, `archived`; T1-AC-006, 007, 008, 081, 082, 083, 084, 085; OD-2 required documents and KYC level), REQ-003 (courts and hours; discoverable only with at least one bookable court), REQ-006 (price rules and cancellation policy), REQ-007 (payments, payouts, beneficiary verification, ADR-002), REQ-001 (identity, MFA for owners and managers, T1-AC-076), REQ-022 (T1-AC-067 decision and reason recorded and owner notified; T1-AC-120 reviewer conflict of interest; reviewer queue), REQ-021 (audit, consent), BR-001, BR-002, BR-018 (fees and commission versioned and shown before booking), DR-12, DR-13, DR-16, DR-23 (verification and KYC), `AUTHORIZATION_MATRIX.md`, `vendor-offboarding.md`, `access-review.md`, `audit-log-review.md`, `change-management.md`, `data-retention.md`, `tenant-data-exposure.md`.

**Scope and interpretation.** "Vendor" means a **marketplace tenant**: an organization that owns venues and their staff, or that organizes tournaments. This runbook covers the **operational process around the platform review**; the product behaviour is defined in the requirements. It is the counterpart of `vendor-offboarding.md`.

**Status.** What documents and which verification level are required for a Thai business is **not decided and is a legal question** (REQ-002 OD-2, DR-23); this runbook does **not** list them. Commercial terms, commission values, payout rules, review service levels and fraud criteria are likewise undecided (DR-13, DR-16, BR-018). Steps marked **[policy needed]** wait for those decisions; **[when built]** means the tool does not exist. This file contains no personal data, contract terms or account details and must stay that way: record **identifiers, statuses and decisions**, never document contents.

## When to use this
- A new organization applies to list a venue or to organize events.
- An existing organization adds a venue, changes legal name, address, timezone or ownership (these trigger **re-review**, DR-12), or is reinstated after suspension.
- A venue is migrated or bulk-imported by the platform team.
- Before launch, to run the **pilot onboarding** with the first venues.

## Impact and severity
Onboarding is where fraud, impersonation, unsafe venues, tax and licence problems, and mis-set prices enter the platform; mistakes surface later as chargebacks, disputes, safety incidents and payout errors. A wrongly approved vendor is hard to unwind (`vendor-offboarding.md`). A delay costs growth but does not endanger players, so **the review favours correctness over speed**.

## Principles
1. **Independent review.** The reviewer is never the venue's owner or linked to the organization under review, and the owner can never approve their own venue (T1-AC-083, T1-AC-120). If there is a link, the item is routed to another reviewer.
2. **Verified identity and authority.** The applicant has a verified identity (REQ-001) and the right to bind the organization; confirm authority, not just identity. Ownership changes are re-reviewed.
3. **Evidence of what was checked.** Each decision records reviewer, date, reason and the checks done, with document identifiers only (T1-AC-067). A rejection gives an actionable reason.
4. **Data minimisation.** Collect only what the approved verification level needs; uploaded documents are scanned, access-restricted and retained per policy (T1-AC-085, DR-21). Documents are C3 data (`DATA_CLASSIFICATION.md`).
5. **Nothing is published until approved and complete:** approved status, at least one active court with valid hours and a **published** price rule, and a cancellation policy (BR-002, REQ-003, REQ-006).
6. **Fees and terms are visible before commitment:** commission and fees are versioned and shown before booking (BR-018); the vendor accepts the terms through the recorded acceptance path.
7. **Least privilege for the vendor's own staff,** with MFA for owners and venue managers (DR-11, T1-AC-076) and function-scoped grants for staff (T1-AC-008).
8. **Fair and consistent.** The same criteria for every applicant; no side deals outside the recorded terms; no discrimination; decisions can be explained.

## Preparation
1. **Intake channel and queue:** applications come through the product, not by email attachments with documents; the review queue shows submitted items with age. **[when built]** For the pilot, a controlled manual process with an owner, a private tracker and a restricted storage location, with no documents in chat or open email.
2. **Reviewer access:** reviewers hold the operations role with MFA, time-boxed read access to the submitted information only (REQ-022); their reads are audited.
3. **Checklist and criteria** (to be approved): what documents and checks apply, what counts as a reject, an unclear case and a refer-to-Legal case. **[policy needed]**
4. **Templates:** approval, rejection with reasons, request for more information, welcome message; approved wording by Product and Legal.
5. **Commercial setup:** the commission configuration and its version for new vendors, who may set exceptions and how they are approved (BR-018, REQ-022). **[policy needed]**

## Procedure
**[approval]** needs a named approver recorded in the case; **[destructive]** cannot be undone; **[policy needed]** waits for a decision.
### 1. Application
1. The owner creates the organization, supplies legal and business details and the verification documents, creates one or more venues in `draft` and completes the required fields; submission is blocked until required fields are valid (T1-AC-006). Documents that fail scanning or validation are not retrievable and the owner sees an actionable error (T1-AC-085).
2. The system or the operator checks for **duplicates and conflicts**: the same legal entity or address already present, a rejected or suspended former vendor re-applying, a conflict of interest with a reviewer.

### 2. Review (`pending_review`)
1. **Assign** to a reviewer with no link to the applicant. If a link is found later, reassign and record it (T1-AC-120).
2. **Verify identity and authority** of the signatory and the existence of the business through the approved method, and verify the venue address and ownership or operating right. **[policy needed]** (documents and KYC level: REQ-002 OD-2, DR-23)
3. **Screen for risk:** consistency of names, addresses and contacts; unusual patterns (many venues, mismatched accounts, previously suspended parties); sanctions or prohibited-business rules if Legal defines any. **[policy needed]**
4. **Check venue basics:** timezone is a valid IANA identifier (T1-AC-082); contact details work; facilities and photos are genuine and do not contain other people's personal data; public description follows content rules; safety or licence requirements as defined by Legal. **[policy needed]**
5. **Decide:** `approved`, `rejected` with reasons, or **more information needed** (stays `pending_review`, with a clock). Each decision is recorded with reason and actor and the owner is notified (T1-AC-067). **[approval]** for approvals outside the standard criteria. Escalate unclear or legally sensitive cases to Legal.
6. A rejected applicant may correct and resubmit through `rejected` to `draft` (REQ-002); repeated rejections or suspected fraud go to Security and are not discussed in detail with the applicant.

### 3. Commercial and payment setup (after approval, before go-live)
1. **Terms acceptance:** the owner accepts the marketplace terms and the fee schedule in force, recorded with version and time. **[policy needed]** (contract content is Legal's)
2. **Payout setup:** beneficiary details are collected and verified only through the payment provider or approved path; the platform never stores bank or card numbers in this process or in tickets (AGENTS.md). Payout method, beneficiary verification and who holds funds are undecided (DR-13, ADR-002). **[policy needed]**
3. **Commission and price terms:** the commission configuration is created by an authorised role, versioned, and requires the approval defined by DR-16; **dual control** applies where defined. **[approval]**
4. **Tax and invoicing information:** collected as Finance and Legal define (DR-14). **[policy needed]**

### 4. Venue readiness (before the owner can publish)
1. **Courts and hours** exist, are `active`, have valid operating hours and **published price rules** (BR-002, REQ-003, REQ-006); the cancellation policy is set within platform limits (REQ-006, DR-17).
2. **Staff:** the owner invites staff by verified identifier; staff accept; grants are scoped to the venue and functions needed; owners and managers have MFA (REQ-001). Invitation, acceptance and revocation are audited and revocation takes effect within the propagation bound (T1-AC-084, T1-AC-077).
3. **Operational test:** a synthetic booking or the staging equivalent is walked through end to end with the owner (search, quote, hold, mock payment, confirmation, check-in, cancellation policy) to catch mis-set prices and hours. In production, any live test uses a controlled, agreed small booking and is refunded through the normal path, with Finance aware. **[approval]**
4. **Training and contacts:** the owner knows the support route, how disputes and refunds work, how to block time for maintenance, and whom to call for payments or safety problems.

### 5. Go-live
1. The owner publishes (`approved` to `published`); the venue becomes discoverable only with at least one bookable court (T1-AC-007). Publishing a venue that is not approved or not ready is rejected.
2. Verify the venue appears in search within the freshness bound and that a test search shows correct data, timezone and prices.
3. **Hold on risk:** for early vendors, consider limits (lower exposure, delayed first payout, enhanced monitoring) as decided by Finance and Operations. **[policy needed]**
4. Send the welcome message and the support contact; record the go-live date and approvers.

### 6. After go-live (first period)
1. **Monitor** the vendor's first bookings, cancellations, disputes, refunds and chargebacks, price and availability anomalies, response times and review content (REQ-018 rules apply; venue staff cannot edit or suppress reviews, T1-AC-209).
2. **Follow-up** at an agreed interval to fix setup problems and confirm settlement statements are understood (T1-AC-136).
3. **Re-review triggers:** legal name, address, timezone or ownership changes send the venue back to `pending_review`; the listing behaviour during re-review is open (REQ-002 OD-7). **[policy needed]**
4. **Periodic checks:** include the vendor in access reviews (`access-review.md`) and, if risk warrants, in a re-verification cycle (DR-23). **[policy needed]**

## Rollback or recovery
- **Approved by mistake:** suspend (new holds blocked, T1-AC-081), investigate, and move to rejection or `vendor-offboarding.md`; honour or refund existing bookings through the approved paths; record the error and fix the checklist.
- **Rejected by mistake:** reopen through the supported path (`rejected` to `draft`, resubmit), review again with a different reviewer, apologise through approved wording.
- **Wrong commission or price terms:** a corrected version is created; past bookings keep the terms in force at booking (snapshots); communicate to the vendor and correct settlements through compensating entries only.
- **Documents mishandled or exposed:** treat as a possible personal-data exposure and follow `tenant-data-exposure.md` and `incident-response.md`.

## Verification
- Every onboarded vendor has: a recorded decision with reviewer, date and reason; reviewer independence confirmed; terms acceptance with version; fee configuration with approver; verified payout setup; staff grants with MFA where mandatory; at least one active court with published price rule before publish.
- No document is stored outside the approved location, and no document appears in tickets, chat or logs (canary and log scans, T1-AC-066).
- Search results and public pages match the approved content.
- The first settlement statement for the vendor reconciles with the ledger (T1-AC-136).
- Sampled cases pass an independent re-check (periodically, by someone who was not the reviewer).

## Escalation and communication
Escalate to Legal for unclear verification, suspected fraud, sanctions questions or contract disputes; to Finance for payout, reserve and commission questions; to Security for identity fraud and account takeover suspicion; to Product for policy conflicts. Tell applicants only what the approved templates allow; do not disclose internal risk criteria; do not share one applicant's information with another. Tell Support about new vendors and known first-period issues.

## After the event
1. Periodically review time to decision, rejection and reversal rates, reasons, and post-go-live problems per vendor cohort; update the checklist.
2. Record process or tooling gaps and decisions needed (`change-management.md`); update the authorization matrix if reviewer roles or functions change.
3. Update this runbook and add a row below.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal needs staging with identity, the review queue, document upload with scanning, the mock payment adapter and the venue and court setup: onboard two synthetic vendors (one clean, one with a conflict of interest and a document that fails scanning), run go-live and the first settlement statement |

## Open points
- REQ-002 OD-2 and DR-23: required documents, KYC level, re-verification, criteria for official events; **legal input needed**.
- DR-13 and ADR-002: payment provider, who holds funds, payout method, beneficiary verification, chargeback liability.
- DR-16, BR-018: commission approval, exceptions, dual control.
- DR-17: cancellation policy limits that venues may set; notice and compensation.
- REQ-002 OD-4, OD-5, OD-7: effect of suspension on confirmed bookings, timezone change after bookings exist, listing during re-review.
- Review service level, queue ownership and staffing; reviewer independence in a very small team.
- DR-14: tax and invoicing data; DR-21: retention of verification documents.
- Contract and terms content, vendor onboarding agreement and dispute process are Legal's and do not exist yet.
