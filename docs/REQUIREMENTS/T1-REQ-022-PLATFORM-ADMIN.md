# T1-REQ-022-PLATFORM-ADMIN

**Domain:** Platform Administration  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-001 (support access), BR-006 (refund/payout approval), BR-016, BR-017, BR-018  
**Decisions:** ADR-002 (merchant model) and ADR-004 (MFA/sessions) are still Open; ADR-013 is accepted

## 1. Purpose
Give platform staff controlled tools to approve suppliers, configure marketplace fees, access tenant data in exceptional cases, suspend abusive accounts and manage runtime settings, with least privilege, approval and audit on every consequential step.

## 2. Actors
Platform reviewer (operations); support agent; finance approver; moderator (REQ-018 later); platform super admin; security reviewer. All hold platform-scoped grants (REQ-001) and MFA is mandatory.

## 3. Scope
**In:** venue and organizer review queue (decisions with reasons, notifications); commission/fee configuration with versions; time-bound support elevation; user, organization and venue suspension and reinstatement; refund and payout approval queues (execution is REQ-007); feature flags and system settings; admin navigation and access control; operational views (delivery failures, reconciliation exceptions).  
**Out:** analytics dashboards (REQ-019); moderation case tooling (REQ-018); tournament official-event verification workflow beyond a review queue entry (REQ-010); production infrastructure administration.

## 4. Preconditions
Admin identity with platform role and satisfied MFA (T1-AC-076). Audit pipeline healthy (REQ-021). Approval thresholds and role matrix approved.

## 5. Main flows
**Venue/organizer review:** queue lists `pending_review` items → reviewer opens submission and documents (access audited) → approves or rejects with a mandatory reason → status transition, owner notified (T1-AC-067).  
**Commission change:** finance drafts new configuration with effective date → approver (a different person above the threshold **[OD-2]**) activates → new version effective for future bookings only; existing bookings keep their snapshot (T1-AC-068).  
**Support elevation:** agent requests access to a tenant or resource with reason and duration → approval per policy **[OD-3]** → time-limited grant created, scoped to the named tenant → access is read-only unless the grant states otherwise → auto-expiry revokes (T1-AC-069, T1-AC-117).  
**Suspension:** authorized admin suspends a user, organization or venue with reason → sessions revoked/new holds blocked → notified → reinstatement mirrors the flow.  
**Approval queues:** refunds and payouts above the configured threshold, and any AI-proposed sensitive action (BR-016), wait for a human approver other than the requester.  
**Settings/flags:** change recorded with before/after, who and why; versioned and reversible.

## 6. Alternate and failure flows
- Reviewer conflict of interest (admin is linked to the submitting organization): blocked, routed to another reviewer (T1-AC-120).
- Approval requested by the same person who initiated: rejected where separation is required.
- Elevation expires mid-session: next request denied; open sensitive views closed.
- Concurrent decisions on the same queue item: first commit wins, second sees a conflict.
- Admin attempts a tenant write under read-only elevation: denied and audited.
- Feature flag change causing unexpected behaviour: documented rollback by reverting the version.

## 7. Data entities
Existing: `feature_flags`, `system_settings`, `audit_events`, `organizations`, `venues`.  
**[PROPOSED]** `venue_review_submissions` (shared with REQ-002), `support_elevations` (requester, approver, tenant scope, reason, access level, starts_at, expires_at, revoked_at), `commission_configs` (version, rates/fees, effective_from, approved_by), `suspensions` (target, reason, actor, lifted_at), `approval_requests` (type, subject, amount, requester, approver, decision, reason), `setting_versions`.

## 8. Permissions
| Operation | Role |
|---|---|
| Review venues/organizers | Platform reviewer |
| Change commission | Finance drafts; approver activates |
| Support elevation | Support agent requests; approver per OD-3 |
| Suspend user/org/venue | Operations; super admin for organizations (**[OD-4]**) |
| Approve refunds/payouts | Finance approver within threshold; higher amounts need a second approver (**[OD-2]**) |
| Change flags/settings | Super admin or designated role |
Platform roles are separate from tenant roles; no platform role implies tenant data access without elevation.

## 9. Business rules
BR-001 (support access exceptional, justified, time-bounded, audited); BR-006 (refund/payout approvals, verified beneficiary); BR-016 (AI-proposed sensitive actions need human approval); BR-018 (fees versioned and shown before booking); BR-017 (audit).

## 10. API and events
`GET/POST /admin/venue-reviews/*`, `GET/POST /admin/commission-configs`, `POST /admin/support-elevations`, `POST /admin/suspensions`, `GET/POST /admin/approvals/*`, `GET/PATCH /admin/feature-flags`, `GET/PATCH /admin/settings`.  
Events: `venue.approved|rejected`, `commission.activated`, `elevation.granted|expired`, `account.suspended|reinstated`, `approval.decided`, `setting.changed`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-067
Given a venue submits onboarding, when an authorized reviewer approves/rejects it, then decision and reason are recorded and owner is notified.

### T1-AC-068
Given commission configuration changes, when activated, then version, effective date and approver are recorded; existing bookings retain their agreed snapshot.

### T1-AC-069
Given a support user accesses tenant data, when access is elevated, then reason, scope and expiry are enforced and audited.

New:

### T1-AC-117
Given an elevation reaches its expiry, when the holder next requests tenant data, then access is denied and the expiry is recorded, without relying on the user signing out.

### T1-AC-118
Given an elevated support user acts within a tenant, when the action is a write and the elevation is read-only, then it is denied and audited.

### T1-AC-119
Given a user, organization or venue is suspended, when the suspension commits, then sessions are revoked or new holds blocked per scope, the party is notified, and the reason and actor are audited.

### T1-AC-120
Given an admin is linked to the organization under review, when the review decision is attempted, then it is denied and the item is routable to another reviewer.

### T1-AC-121
Given an approval is required (refund/payout above threshold, AI-proposed sensitive action), when the requester tries to approve it, then it is rejected; a different authorized approver must decide.

### T1-AC-122
Given any admin endpoint is called without a platform role and satisfied MFA, when processed, then it is denied; flag and setting changes record before/after, actor and reason.

### T1-AC-279
Given two reviewers or approvers decide the same queue item concurrently, when both commit, then the first decision is kept and the second receives a conflict. **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-280
Given a commission configuration is activated or a support elevation is approved, when the requester tries to approve it, then it is rejected; a different authorized person must decide (AUTHORIZATION_MATRIX §10 rule 2). **[PROPOSED]**

### T1-AC-281
Given a user, organization or venue is suspended or reinstated, when the action is submitted, then a reason is mandatory, repeating the same suspension has no further effect, and reinstatement is audited, notified and ends in the state the owning requirement defines. **[PROPOSED]**

### T1-AC-282
Given a feature flag or system setting was changed, when its version is reverted, then the previous value is restored and recorded; only the roles the matrix allows can change them. **[PROPOSED]**

### T1-AC-283
Given a reviewer opens a venue or organization submission or its documents, when the access happens, then an audit event is recorded. **[PROPOSED]**

### T1-AC-284
Given a user without the matrix role views delivery failures or reconciliation exceptions, when the request is made, then it is denied. **[PROPOSED]**

## 12. Test cases
Role-by-endpoint matrix for `/admin/*`; elevation expiry timing; read-only vs write elevation; cross-tenant leakage after elevation expires; separation-of-duties for commission, refunds, payouts; concurrent review decisions; suspension session revocation; setting rollback; audit event for every admin mutation.

## 13. Telemetry
Review queue depth and age, approval turnaround, elevation count and duration, suspension counts, pending approvals over SLA, admin MFA failures, setting change frequency.

## 14. Dependencies
REQ-001, REQ-002, REQ-007, REQ-017, REQ-021; ADR-002 for fee model; REQ-018 for moderation later.

## 15. Open decisions
- OD-1 ~~Role catalogue~~ **Baseline approved 2026-11-30 (DR-11):** `docs/SECURITY/AUTHORIZATION_MATRIX.md` is the working baseline; moderator, referee/scorer, coach and guardian rows are still to be added.
- OD-2 Approval thresholds and dual-control rules for commission, refund and payout.
- OD-3 Who approves support elevation and maximum duration.
- OD-4 Who may suspend organizations vs individual users.
- OD-5 Organizer verification criteria for official/sanctioned events.
- OD-6 Admin access network restrictions (IP allow-list, separate admin hostname).
