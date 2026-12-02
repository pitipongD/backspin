# T1-REQ-018-REVIEWS-DISPUTES

**Domain:** Reviews & Disputes  
**Priority:** P2  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Consumer-protection and defamation rules for reviews and complaint handling need legal review.  
**Business rules:** BR-014, BR-006 (refunds), BR-017, BR-001, BR-015 (notices). BR-014 defines review rules and evidence access only; the dispute workflow has no business rule yet and tournament result disputes are outside this requirement (DR-46, DR-36)  
**Decisions:** ADR-002 (chargebacks, Open), DR-16 (approval thresholds)

## 1. Purpose
Build trust in the marketplace through verified reviews and a fair, auditable process for resolving complaints between players, venues and the platform.

## 2. Actors
Player (reviews, disputes); venue (responds, disputes); platform moderators and support (decide); finance approvers (refund outcomes); system.

## 3. Scope
**In:** venue reviews tied to completed bookings; ratings and text; moderation workflow; venue responses; reporting abusive content; disputes about bookings or payments (service not provided, wrong charge, venue cancellation, no-show contest); evidence collection; decision and outcome; rating aggregation.  
**Out:** tournament result disputes (REQ-014), chargebacks processed by the payment provider beyond recording them (REQ-007), review of players or coaches (later), legal proceedings.

## 4. Preconditions
A completed booking exists for the reviewer (T1-AC-056). Moderation policy approved. Dispute window and evidence rules defined **[OD-2]**.

## 5. Main flows
**Review:** eligible booker submits one review per completed booking within the review window → automated checks → published or held for moderation → venue may respond once.  
**Report:** any user reports a review → moderation case → decision (keep, edit by removal of violating parts, remove) with reason and audit.  
**Dispute:** player or venue opens a dispute on a booking → evidence submitted with access restricted (T1-AC-057) → handler reviews → decision recorded → outcome: no action, refund or partial refund (through the REQ-007 approval path), venue notice or penalty per platform policy.  
**Aggregation:** displayed rating excludes removed reviews and states its calculation.

## 6. Alternate and failure flows
- Ineligible reviewer (no completed booking, outside window): rejected (T1-AC-056).
- Venue staff attempt to edit, delete or hide a review: denied; they can respond or report (BR-014).
- Review manipulation suspected (coordinated, incentivised, retaliatory): flagged for moderation.
- Dispute opened after the window: rejected or routed to exception **[OD-2]**.
- Evidence contains personal data of third parties: redaction guidance and restricted access.
- Duplicate or conflicting disputes on one booking: merged into one case.

## 7. Data entities
Existing: `reviews`, `reports`.  
**[PROPOSED]** `review_responses`, `moderation_cases` (target, state, decision, moderator, reason), `disputes` (booking, opener, type, state, opened_at, due_at), `dispute_evidence` (asset, uploader, visibility, scan_status), `dispute_decisions` (decider, outcome, reason, refund_request_ref). Evidence is class C3 (`DATA_CLASSIFICATION.md`).

## 8. Permissions
Players review only their own completed bookings and open disputes on their bookings. Venue staff respond and open disputes for their venue. Moderators and support handle cases; evidence access is limited to the parties and assigned handler and every access is logged. Finance approves refunds above threshold. Venue staff cannot alter review content.

## 9. Business rules
BR-014: only eligible participants or bookers submit reviews; moderation actions include reason and audit; dispute evidence access is restricted and retained under the approved retention schedule; reviews cannot be bought, suppressed or edited by venue staff outside moderation policy.

## 10. API and events
`POST /bookings/{id}/review`, `GET /venues/{id}/reviews`, `POST /reviews/{id}/response`, `POST /reports`, `POST /bookings/{id}/disputes`, `POST /disputes/{id}/evidence`, admin: `/admin/moderation/*`, `/admin/disputes/*`.  
Events: `review.published|removed`, `moderation.decided`, `dispute.opened|decided|closed`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-056
Given a user is not eligible under review policy, when submitting a venue review, then submission is rejected.

### T1-AC-057
Given a dispute is opened, when evidence is accessed, then access is restricted and all decisions are recorded.

New:

### T1-AC-208
Given a completed booking exists, when the booker submits a second review for it, then the request is rejected and the first review remains.

### T1-AC-209
Given venue staff try to edit, delete or hide a review, when the request is processed, then it is denied and audited; a response or report is the only permitted action.

### T1-AC-210
Given a moderator removes or edits a review, when the decision is saved, then reason, moderator and prior content reference are recorded and the author is notified.

### T1-AC-211
Given a dispute decision results in a refund, when it is saved, then a refund request is created in the REQ-007 flow with the normal approval rules; the dispute handler cannot bypass them.

### T1-AC-212
Given evidence is uploaded, when it fails scanning or validation, then it is not accessible, and every access to accepted evidence is logged with user and time.

### T1-AC-213
Given aggregate ratings are displayed, when a review is removed or a dispute outcome changes it, then the aggregate is recalculated and the displayed method is accurate.

### T1-AC-374
Given a booking is cancelled, expired or refunded, or the review window has passed, when its booker submits a review, then it is rejected; the window boundary follows the approved policy. **[PROPOSED]**

### T1-AC-375
Given a review is submitted, when it is validated, then the rating must be an integer within bounds, text length is limited, and content with personal data of others is rejected or sent to moderation. **[PROPOSED]**

### T1-AC-376
Given a venue has responded to a review, when it tries to respond again or edit the published response outside moderation policy, then the request is rejected. **[PROPOSED]**

### T1-AC-377
Given a user reports content, when the report is saved, then only authenticated users may report, repeated reports by one user on one item count once, and report submission is rate-limited. **[PROPOSED]**

### T1-AC-378
Given evidence is uploaded, when it is validated, then size and type limits apply, the uploader cannot delete it after submission, nothing is added after the decision, and access ends per the approved retention. **[PROPOSED]**

### T1-AC-379
Given a user requests reviews or disputes, when scope is evaluated, then players reach only their own bookings and venue staff only their own venue, and cross-tenant dispute access is denied. **[PROPOSED]**

### T1-AC-380
Given a moderation decision, dispute decision, evidence access or penalty occurs, when it commits, then an append-only audit event is persisted. **[PROPOSED]**

### T1-AC-381
Given a review, response or dispute changes state, when it commits, then the affected venue and parties are notified (BR-015). **[PROPOSED]**

### T1-AC-382
Given a dispute refund is decided, when the request is created, then the amount is an integer in minor units and cannot exceed the amount paid. **[PROPOSED]**

### T1-AC-383
Given an AI tool acts for a user, when it tries to decide a dispute or remove or edit a review, then the request is refused (BR-016). **[PROPOSED]**

## 12. Test cases
Eligibility matrix (booking status, ownership, window); duplicate review; staff edit attempts; moderation audit trail; dispute lifecycle with refund approval; evidence access logging and restriction; retaliation scenarios; aggregate recalculation; cross-tenant dispute access.

## 13. Telemetry
Review volume and removal rate, moderation turnaround, dispute rate (Master Spec §12 related), dispute resolution time and outcomes, refund amounts from disputes.

## 14. Dependencies
REQ-005, REQ-007, REQ-009, REQ-017, REQ-021, REQ-022; DR-16, DR-21.

## 15. Open decisions
- OD-1 Review window and whether anonymous or verified labels are shown.
- OD-2 Dispute window, evidence rules and deadlines for responses.
- OD-3 Moderation policy, SLA and staffing; automated pre-moderation scope.
- OD-4 Platform penalties for venues (warnings, suspension) and process (REQ-022).
- OD-5 Legal position on review content, takedown requests and venue right of reply.
