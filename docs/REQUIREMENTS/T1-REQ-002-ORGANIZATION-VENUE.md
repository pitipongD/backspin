# T1-REQ-002-ORGANIZATION-VENUE

**Domain:** Organization & Venue  
**Priority:** P0  
**Status:** Draft v2 — items tagged **[PROPOSED]** are drafting suggestions; **[OD-n]** are open decisions (section 15)  
**Business rules:** BR-001, BR-002  
**Decisions:** ADR-013 (tenant isolation, accepted); ADR-005 (address/data region) and ADR-006 (maps/geocoding) are still Open, not decisions

## 1. Purpose
Let court operators onboard as marketplace suppliers: create an organization and venues, submit them for platform review, and publish only approved venues.

## 2. Actors
Organization owner; venue manager; venue staff (limited functions); platform reviewer (operations role, REQ-022); player (consumes published venue profile).

## 3. Scope
**In:** organization creation and business details; venue creation (name, address, geo, IANA timezone, contact, facilities, photos); staff invitation and venue-scoped assignment; submission for review; publish/unpublish; suspension and archival; venue-level policy references (cancellation policy is defined in REQ-006).  
**Out:** court details (REQ-003); pricing (REQ-006); KYC provider selection and review tooling (REQ-022); payout beneficiary verification (REQ-007).

## 4. Preconditions
Owner has a verified identity (REQ-001). Document upload storage with malware scanning is available **[OD-2]**.

## 5. Main flows
**Onboarding:** create organization → provide legal/business details and verification documents → create venue(s) → status `draft` → complete required fields → submit (`pending_review`) → reviewer approves or rejects with reason → owner notified (T1-AC-067) → owner publishes → venue discoverable only if it has at least one bookable court (REQ-003).  
**Staff assignment:** owner/manager invites by verified identifier → invitee accepts → grant scoped to venue and function set → revoke at any time.  
**Suspension:** platform or owner suspends → venue removed from search and new holds blocked (T1-AC-081).

**Venue statuses (decided 2026-11-30, DR-12):** `draft`, `pending_review`, `approved`, `published`, `rejected`, `suspended`, `unpublished`, `archived`. Re-review is triggered by changes to legal name, address, timezone or ownership.

**[PROPOSED] allowed transitions** (draft; the status set is decided, the transitions need approval; unlisted pairs are invalid):

| From | To | Trigger / guard |
|---|---|---|
| `draft` | `pending_review` | Owner/manager submits with all required fields (T1-AC-006) |
| `pending_review` | `approved` / `rejected` | Platform reviewer decides, reason recorded; never the venue's own owner |
| `rejected` | `draft` | Owner corrects and resubmits later |
| `approved` | `published` | Owner publishes; venue becomes discoverable only with at least one bookable court (REQ-003) |
| `published` | `unpublished` | Owner or platform unpublishes |
| `unpublished` | `published` | Owner republishes (no re-review unless a trigger applies) |
| `approved`, `published`, `unpublished` | `suspended` | Platform operations; new holds blocked (T1-AC-081); effect on confirmed bookings per **[OD-4]** |
| `suspended` | `unpublished` | Platform lifts suspension; owner then republishes |
| `approved`, `published`, `unpublished` | `pending_review` | Re-review trigger above; listing behaviour during re-review is open **[OD-7]** |
| any except `suspended` | `archived` | No future blocking bookings; archival is soft (BR-017 retention) |

## 6. Alternate and failure flows
- Incomplete required details: submission blocked with field errors.
- Rejection: reason recorded; owner may correct and resubmit.
- Edit of approved venue's sensitive fields (legal name, address, timezone): re-review required **[OD-3]**.
- Duplicate organization (same legal entity): flagged for reviewer, not silently merged.
- Document fails malware scan: rejected, never stored as accessible.
- Staff invitation to an identifier that later registers: invitation expires after configured period.

## 7. Data entities
Existing: `organizations`, `organization_memberships`, `venues`, `venue_staff`.  
**[PROPOSED]**: `venue_review_submissions` (submitted_by, status, reviewer, reason, decided_at), `organization_documents` (asset id, type, scan status), `staff_invitations` (expiry, status). `venues.timezone` is a validated IANA identifier. Every venue row is reachable to its organization for tenant checks and RLS (ADR-013).

## 8. Permissions
| Operation | Allowed |
|---|---|
| Create organization | Any verified user (becomes owner) |
| Edit organization/venue | Owner; venue manager for their venue |
| Assign staff | Owner; venue manager within their venue |
| Approve/reject venue | Platform reviewer only; an owner can never approve their own venue |
| Suspend | Platform operations; owner may unpublish |

## 9. Business rules
BR-001 tenant scoping; BR-002 every court belongs to one venue and every venue to one organization. BR-018 (fees and commission shown before booking) is not tested here; it is covered by REQ-004, 006, 007 and 022.

## 10. API and events
`POST/GET /organizations`, `GET /organizations/{id}`, `POST/GET/PATCH /venues`, `GET/PATCH /venues/{id}`, `POST /venues/{id}/submit`, `/publish`, `/unpublish`, `POST /venues/{id}/staff` **[PROPOSED]**; `/admin/venue-reviews/*` (REQ-022).  
Events: `venue.submitted`, `venue.approved`, `venue.rejected`, `venue.published`, `venue.suspended`, `staff.assigned`, `staff.revoked`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-006
Given an owner creates an organization and venue, when required details are valid, then the venue is saved as `draft`, becomes `pending_review` only when the owner submits it (§5), and is not publicly bookable until approved and published.

### T1-AC-007
Given a venue is approved, when the owner publishes its profile, then only active and approved inventory is discoverable.

### T1-AC-008
Given staff are assigned to a venue, when they sign in, then they see only the venues and functions granted to them.

New:

### T1-AC-081
Given a venue is suspended or unpublished, when a new hold is requested for its courts, then it is rejected; handling of existing confirmed bookings follows the approved policy (OD-4).

### T1-AC-082
Given a venue timezone is saved, when it is not a valid IANA identifier, then the save is rejected; changing the timezone after bookings exist follows the approved rule (OD-5).

### T1-AC-083
Given an owner submits their own venue for review, when they attempt to approve it, then the action is denied. The same applies to any platform user linked to that venue's organization (AUTHORIZATION_MATRIX §8 rule 2).

### T1-AC-084
Given a staff invitation or assignment is created, accepted or revoked, when it commits, then an audit event is recorded and revoked access ends per REQ-001 T1-AC-077.

### T1-AC-085
Given an uploaded verification document fails scanning or type/size validation, when processing completes, then it is not retrievable and the owner sees an actionable error.

### T1-AC-224
Given an approved or published venue, when its legal name, address, timezone or ownership is changed, then the venue moves to `pending_review` and a review submission is recorded (DR-12). Whether the venue stays listed during re-review is open (OD-7, DR-56). **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-225
Given a venue status change is requested, when the pair of statuses is not in the §5 transition table, then the change is rejected, the status is unchanged, and no event is emitted. **[PROPOSED]**

### T1-AC-226
Given a new hold is requested for a court, when its venue is in any status other than `published` (including `draft`, `pending_review`, `approved`, `rejected`, `suspended`, `unpublished` and `archived`), then the hold is rejected (BR-002; extends T1-AC-081). **[PROPOSED]**

### T1-AC-227
Given an organization is submitted that appears to match an existing legal entity, when the reviewer opens it, then it is flagged as a possible duplicate and is not merged or approved automatically. **[PROPOSED]**

### T1-AC-228
Given two users edit the same organization or venue, when the second save carries a stale version, then it is rejected with a conflict and the first change is kept. **[PROPOSED]**

## 12. Test cases
Cross-organization access via venue/staff IDs; self-approval attempt; status-transition table (valid and invalid transitions); publish with zero active courts; timezone validation; invitation expiry and replay; concurrent edits (ETag/version conflict); document scan failure.

## 13. Telemetry
Onboarding funnel (created → submitted → approved → published), review turnaround time, rejection reasons, staff assignment counts. No document contents or personal data in logs.

## 14. Dependencies
REQ-001, REQ-003, REQ-006, REQ-021, REQ-022; storage and malware scanning; ADR-006 for geocoding.

## 15. Open decisions
- OD-1 ~~Venue status set~~ **Resolved 2026-11-30 (DR-12):** draft, pending_review, approved, published, rejected, suspended, unpublished, archived; a draft transition table is in §5 and needs approval.
- OD-2 Required verification documents and KYC level for Thai organisations (legal input).
- OD-3 ~~Re-review triggers~~ **Resolved 2026-11-30 (DR-12):** legal name, address, timezone or ownership changes require re-review.
- OD-4 Effect of suspension on existing confirmed bookings (cancel/refund path via BR-007 venue-cancellation policy, or honour).
- OD-5 Timezone change rule once bookings exist.
- OD-6 Can one organization hold venues in multiple timezones (assumed yes).
- OD-7 Whether a venue stays published and bookable while a re-review is pending.
