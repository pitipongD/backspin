# T1-REQ-016-COACHING-LESSONS

**Domain:** Coaching & Lessons  
**Priority:** P2  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Whether coaches are independent payees or employees of the venue changes the payment and legal model and is unresolved.  
**Business rules:** BR-004, BR-005, BR-006, BR-007, BR-009 (profile and junior rules; minors also follow DATA_CLASSIFICATION and ADR-011), BR-015, BR-017, BR-001. No coaching business rule exists yet (DR-45)  
**Decisions:** ADR-002 (payee model, Open), ADR-011 (minors, Open), ADR-014 (occupancy, accepted; coach occupancy is only proposed)

## 1. Purpose
Let players book coaches and lessons with atomic coach and court allocation, consistent pricing and cancellation, and clear payment split between coach, venue and platform.

## 2. Actors
Coach (profile, availability, lessons); player or guardian (books); venue (hosts, employs or contracts coaches); platform; academy operator (later).

## 3. Scope
**In:** coach profiles and verification display; availability; lesson types (private, semi-private, group) with capacity; booking that reserves coach and court (and optionally equipment) together; pricing and cancellation per lesson policy; payment split; attendance and completion.  
**Out until decided:** academy programmes and term-based enrolments; coach payroll; background checks and child-safeguarding vetting (ADR-011, legal); video analysis.

## 4. Preconditions
Coach has a verified identity and an approved relationship with a venue or the platform **[OD-1]**; the court is bookable (REQ-003); pricing for lessons published (REQ-006).

## 5. Main flows
**Coach availability:** coach publishes weekly windows and exceptions in their timezone; stored as occupancy for coaches analogous to court occupancy **[PROPOSED]** (`coach_occupancy` with an exclusion constraint, ADR-014 pattern).  
**Book lesson:** player selects coach, time, court → one transaction creates coach and court holds (T1-AC-051) → quote → payment → confirmation.  
**Group lesson:** capacity enforced atomically; lesson confirms at minimum enrolment or per policy **[OD-3]**.  
**Cancel:** policy snapshot evaluated for the player refund and for coach payment consistently (T1-AC-052).  
**Complete:** attendance recorded; settlement lines generated for coach, venue and platform from versioned terms.

## 6. Alternate and failure flows
- Coach or court conflict at hold time: whole booking fails, nothing partial.
- Coach cancels: lesson cancelled under the venue/coach-initiated policy path (BR-007); player refunded in full unless policy states otherwise.
- Court maintenance after booking: conflict workflow like court bookings (REQ-003).
- Coach unverified: no "certified" or "verified" claim is displayed.
- Lesson with a minor before ADR-011: blocked.
- No-show by coach or player: per policy with audit.

## 7. Data entities
**[PROPOSED]** `coach_profiles` (user, organization/venue link, verification_status, bio, languages), `coach_availability`, `coach_occupancy`, `lesson_types` (price rule ref, capacity, duration), `lesson_bookings` (booking, coach, court booking ref, status), `lesson_enrolments` (group), `payment_split_terms` (versioned coach/venue/platform shares). Lesson bookings reuse the booking and order flow so quotes, holds and ledgers behave identically.

## 8. Permissions
Coach manages own profile and availability; venue manager approves coaches for their venue; players book and cancel own lessons; coach sees their lessons and attendee names only as needed. Platform admin verifies identity levels per policy.

## 9. Business rules
BR-004 (atomic holds, confirmation by verified payment), BR-005 (server quote), BR-006 (ledgered payments and refunds), BR-007 (cancellation snapshot, venue-/coach-initiated path), BR-009 (junior safeguarding).

## 10. API and events
`GET /coaches`, `GET/PUT /me/coach-profile`, `PUT /me/coach-availability`, `POST /lesson-holds`, `POST /lesson-bookings`, `POST /lesson-bookings/{id}/cancel|complete`.  
Events: `lesson.held|confirmed|cancelled|completed`, `coach.verified`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-051
Given a coach publishes availability, when a lesson is booked, then coach and court/resource conflicts are checked atomically.

### T1-AC-052
Given a lesson is cancelled, when policy is applied, then coach payment and player refund outcomes are calculated consistently.

New:

### T1-AC-203
Given a lesson hold needs a coach and a court, when one of them is unavailable, then neither is held and the response states which resource conflicted.

### T1-AC-204
Given a group lesson reaches capacity concurrently, when enrolments commit, then capacity is never exceeded.

### T1-AC-205
Given a lesson is completed, when settlement lines are produced, then coach, venue and platform shares equal the versioned split terms in force at booking and sum to the amount paid, net of refunds and fees.

### T1-AC-206
Given a coach has not completed the required verification, when their profile is shown, then no verified or certified label appears.

### T1-AC-207
Given a lesson involves a participant under the approved age threshold, when booking is attempted, then it is blocked until the minors policy (ADR-011) is accepted and its safeguarding steps are satisfied.

### T1-AC-365
Given a lesson hold exists, when payment is verified, expires, or arrives after the hold lapsed, then the lesson is confirmed only after verified payment, a late payment follows REQ-005 AC-092 and REQ-007 AC-137, and neither coach nor court stays held after expiry. **[PROPOSED]**

### T1-AC-366
Given a lesson booking or cancel request is repeated, when it is processed, then it is idempotent. **[PROPOSED]**

### T1-AC-367
Given a coach removes an availability window, when confirmed lessons exist in it, then they are not silently cancelled or changed and the conflict is flagged for handling. **[PROPOSED]**

### T1-AC-368
Given a coach and a venue are in different timezones or cross a daylight-saving boundary, when availability and lessons are stored and shown, then times are correct in both zones. **[PROPOSED]**

### T1-AC-369
Given a coach's verification expires or is revoked, when the profile is shown, then the label is removed at once and future lessons are flagged. **[PROPOSED]**

### T1-AC-370
Given a coach or venue manager reads lessons or coaches, when the request is processed, then a coach sees only their own lessons and a venue manager only coaches approved for their venue. **[PROPOSED]**

### T1-AC-371
Given a coach is approved or revoked, verification changes, split terms change, or staff cancel a lesson, when the action commits, then an append-only audit event is persisted. **[PROPOSED]**

### T1-AC-372
Given lesson prices and split terms are saved, when they are validated, then amounts are integer minor units with a currency and a free lesson is stated explicitly. **[PROPOSED]**

### T1-AC-373
Given a lesson is confirmed or cancelled, when it commits, then the player and the coach are notified (BR-015). **[PROPOSED]**

## 12. Test cases
Concurrent coach and court holds; partial-failure rollback; group capacity; cancellation by coach vs player; split settlement arithmetic and rounding; coach availability across timezones; verification label rules; maintenance conflict; cross-tenant coach data.

## 13. Telemetry
Lessons booked, coach utilisation, cancellation by party, conflict rate, split settlement variance.

## 14. Dependencies
REQ-003, REQ-005, REQ-006, REQ-007, REQ-008, REQ-017; ADR-002, ADR-011, ADR-014.

## 15. Open decisions
- OD-1 Coach relationship: venue employee, independent contractor via platform, or both (affects payee, tax, liability; legal and finance).
- OD-2 Verification levels and what the platform may claim.
- OD-3 Group lesson minimum enrolment and cancellation rules.
- OD-4 Coach cancellation penalties and replacement rules.
- OD-5 Safeguarding requirements for lessons with minors (ADR-011).
