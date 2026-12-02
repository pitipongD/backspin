# T1-REQ-003-COURT-INVENTORY

**Domain:** Court Inventory  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-002, BR-003, BR-007 (venue-cancellation path)  
**Decisions:** ADR-014 (court occupancy/booking concurrency), ADR-013

## 1. Purpose
Maintain accurate, bookable court inventory: attributes, operating hours, blackouts and maintenance, with safe handling of conflicts against existing reservations.

## 2. Actors
Venue manager and venue staff (granted function); organization owner; platform reviewer (read); system (conflict detection). Players only see published, active inventory.

## 3. Scope
**In:** court CRUD and lifecycle; surface, indoor/outdoor, lighting, capacity, facilities; weekly operating hours with effective dates in venue-local time; blackouts and maintenance intervals; conflict detection against existing bookings; archival preserving history.  
**Out:** price rules (REQ-006); booking holds (REQ-005); tournament court allocation (REQ-013), though both must share the blocking mechanism decided in ADR-014.

## 4. Preconditions
Venue exists and belongs to the actor's tenant (REQ-002). A court becomes bookable only when it is `active`, has valid operating hours, and has published price rules (BR-002).

## 5. Main flows
**Create:** manager creates court as `draft` → enters attributes → defines operating hours → price rules published (REQ-006) → activates (T1-AC-009).  
**Operating hours:** weekly windows stored as local open/close with effective-from/to, interpreted in the venue timezone; changes apply to future availability only.  
**Maintenance/blackout:** manager creates an interval with reason → system detects overlapping bookings in any blocking state (`held`, `awaiting_payment`, `confirmed`, `checked_in`; BR-004) → interval is blocked for new bookings immediately → conflicting bookings enter the resolution workflow (T1-AC-010).  
**Archive:** allowed only when no future active bookings exist; history stays readable (T1-AC-011).

**Court statuses (BR-002):** `draft`, `active`, `maintenance`, `suspended`, `archived`. **[PROPOSED]** transitions: draft→active; active↔maintenance; active→suspended→active; any non-archived→archived (subject to the future-bookings rule); archived is terminal.

## 6. Alternate and failure flows
- Active court missing hours or price rules: activation rejected with field errors.
- Overlapping or inverted hour windows (open ≥ close, overlapping windows same day): rejected. Overnight windows crossing midnight **[OD-3]**.
- Blackout overlaps existing bookings: see resolution workflow **[OD-1]**.
- Concurrent blackout creation and new hold for the same interval: exactly one outcome per the ADR-014 mechanism, never both silently (T1-AC-087).
- Venue suspended: all its courts unbookable regardless of court status.

## 7. Data entities
Existing: `courts`, `court_operating_hours`, `court_blackouts`.  
**[PROPOSED]** `court_facilities` (or attribute set), `court_status_history` (status, actor, reason, at). Blackouts and bookings share one occupancy structure (ADR-014, accepted, DR-02): a blackout is stored as `blackout` occupancy rows for the free sub-ranges of its interval. Surface/lighting enumerations are catalogue data **[OD-4]**.

## 8. Permissions
Venue manager: full court management within own venue. Venue staff: only functions granted (for example, create a blackout but not archive). Owner: all within organization. Tenant isolation enforced per REQ-001.

## 9. Business rules
BR-002 (status model, bookable preconditions, blackouts trigger conflict handling); BR-003 (UTC persistence, half-open intervals, venue timezone retained); BR-007 (venue-cancellation policy path for maintenance-driven cancellations).

## 10. API and events
`GET/POST /venues/{id}/courts`, `GET/PATCH /courts/{id}`, `PUT /courts/{id}/operating-hours`, `POST/GET /courts/{id}/blackouts`, `POST /courts/{id}/status`.  
Events: `court.activated`, `court.status_changed`, `court.blackout_created`, `booking.conflict_detected`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-009
Given a court is active, when surface, facilities, capacity and operating hours are saved, then validation prevents incomplete bookable inventory.

### T1-AC-010
Given a court enters maintenance for an interval, when availability is queried, then that interval is blocked and overlapping bookings in a blocking state (BR-004) are flagged and enter the resolution workflow once it is approved (OD-1; until then they are flagged and not modified).

### T1-AC-011
Given a court is archived, when historical bookings are viewed, then historical references remain intact.

New:

### T1-AC-086
Given operating hours are saved, when windows overlap, are inverted, or contain invalid local times, then the save is rejected and nothing is persisted.

### T1-AC-087
Given a blackout and a new hold target overlapping intervals concurrently, when both are submitted, then they cannot both succeed; the loser receives a conflict.

### T1-AC-088
Given operating hours or blackouts change, when existing bookings in a blocking state (BR-004) fall outside them, then those bookings are not silently modified; they surface in the resolution workflow.

### T1-AC-089
Given a court has future bookings in a blocking state (BR-004), when archival is requested, then it is rejected with the list of blocking bookings; otherwise it succeeds and history is retained.

### T1-AC-090
Given a court status or hours change commits, when the audit log is read, then actor, reason, before/after references and timestamp are present.

### T1-AC-229
Given operating hours with effective-from and effective-to dates, when availability is queried for a date inside, on the boundary of, or outside a window, then the window applies only to dates in its range, evaluated in the venue timezone, and a change never alters availability already in the past. **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-230
Given a court is set to `active`, when it lacks valid operating hours or a published price rule, then activation is rejected with field errors and the status is unchanged (BR-002; closes G-01 once REQ-006 defines "published"). **[PROPOSED]**

### T1-AC-231
Given a court status change is requested, when the pair of statuses is not in the §5 transition list, then the change is rejected and the status is unchanged. **[PROPOSED]**

### T1-AC-232
Given a blackout is created, changed or removed, when the change commits, then actor, reason, before/after interval and timestamp are recorded in the audit log. **[PROPOSED]**

### T1-AC-233
Given a blackout is shortened or removed, when the change commits, then only intervals no other booking, hold or tournament use occupies become free again, and the freed interval is available to new holds immediately (ADR-014). **[PROPOSED]**

### T1-AC-234
Given a staff member without the `courts.manage`, `hours.manage` or `blackouts.manage` function on a venue, when they attempt the matching operation, then it is denied and recorded; only an owner or venue manager can archive a court (AUTHORIZATION_MATRIX §5). **[PROPOSED]**

## 12. Test cases
Hours validation matrix (adjacent, overlapping, midnight); effective-date transitions; maintenance over confirmed, held and awaiting-payment bookings; concurrent blackout vs hold; archive with and without future bookings; venue-local vs UTC boundary around midnight; cross-tenant court access; status-transition table.

## 13. Telemetry
Courts by status per venue, blackout counts, conflicts detected and resolved, time-to-resolution of maintenance conflicts, availability-query latency.

## 14. Dependencies
REQ-002, REQ-005, REQ-006, REQ-013, REQ-017 (conflict notifications), REQ-021; ADR-014.

## 15. Open decisions
- OD-1 Resolution workflow for confirmed bookings hit by maintenance: manager reschedules with player consent, or cancels under the venue-cancellation policy with full refund. Who approves and what notice applies?
- OD-2 Minimum notice and compensation for venue-initiated cancellation.
- OD-3 Support for overnight operating windows.
- OD-4 Surface, lighting and facility catalogue values.
- OD-5 Are courts ever combined or shared (for example, a pickleball overlay)? Assumed no for launch.
