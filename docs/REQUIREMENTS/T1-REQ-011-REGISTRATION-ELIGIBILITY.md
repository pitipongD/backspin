# T1-REQ-011-REGISTRATION-ELIGIBILITY

**Domain:** Registration & Eligibility  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Eligibility criteria come from the event's rule profile (ADR-008, open), not from this document.  
**Business rules:** BR-011, BR-010, BR-001, BR-006 (entry payment), BR-015 (notices)  
**Decisions:** ADR-008, ADR-009 (rating use in eligibility), ADR-011 (minors); all three are Open

## 1. Purpose
Accept valid tournament entries, enforce capacity atomically, verify eligibility and doubles partner details, manage waitlists and withdrawals, and keep payment status independent from eligibility status.

## 2. Actors
Player (enters, withdraws); doubles partner; team captain/contact; organizer and director (review, exceptions); system (capacity, waitlist promotion); payments module (entry fee).

## 3. Scope
**In:** entry creation; category and eligibility checks (age, category, skill band per rule profile); partner invitation and confirmation; capacity and waitlist; entry payment via `orders`; withdrawal and substitution rules; eligibility exceptions with approval; entry list visibility.  
**Out:** draw generation (REQ-012); rating calculation (ADR-009); junior consent flows (ADR-011); team events beyond the doubles case until the rule profile defines them **[OD-5]**.

## 4. Preconditions
Event is `registration_open` with a frozen configuration (REQ-010). Player has a verified profile with the data the rule profile requires (REQ-008). Entry writes carry an `Idempotency-Key`.

## 5. Main flows
**Singles entry:** select category → server evaluates eligibility using profile data and rule profile → creates entry (`pending`) → payment → entry confirmed or waitlisted if capacity is full.  
**Doubles entry:** captain submits partner → partner receives invitation → partner accepts → entry has exactly the configured number of players and a defined captain/contact (BR-011) → duplicates and conflicts checked (T1-AC-038).  
**Capacity:** the last slot is allocated in one transaction; concurrent attempts cannot exceed capacity (T1-AC-036).  
**Waitlist:** when a slot frees, promotion follows the published priority and expiry rules; promoted entrant has a limited window to pay.  
**Withdrawal:** before and after draw handled per rule profile (replacement, lucky loser, walkover); effects on payment per event cancellation terms.  
**Exception:** out-of-eligibility entry is rejected or routed to an authorised exception process with reason and audit (T1-AC-037).

**[PROPOSED] entry statuses:** `pending`, `waitlisted`, `confirmed`, `withdrawn`, `rejected`, `expired` (payment or hold lapsed), `awaiting_partner` (doubles entry waiting for the partner). `eligibility_status` (`eligible`, `ineligible`, `exception_approved`, `under_review`) and `payment_status` are separate fields (BR-011).

## 6. Alternate and failure flows
- Capacity reached: waitlist if enabled, else clear rejection.
- Partner declines or invitation expires: entry stays incomplete; no capacity held beyond the configured window **[OD-2]**.
- Same player entered twice in conflicting categories: blocked where the rule profile forbids.
- Payment fails or expires: entry returns to pending/expired; slot released per policy.
- Organizer edits eligibility after entries are accepted: requires reason, audit and notification; cannot be silent (BR-011).
- Eligibility data missing or unverifiable: entry under review, not auto-approved.

## 7. Data entities
Existing: `tournament_entries`, `tournament_entry_players`, `tournaments`, `tournament_categories`.  
**[PROPOSED]** `tournament_waitlist`, `entry_invitations`, `eligibility_decisions` (entry, rule, result, actor, reason), `entry_withdrawals`. Entry payments link through `orders` (not a free `payment_status` column alone). Unique constraints per category and player where policy requires.

## 8. Permissions
Players create and withdraw their own entries. Organizers review entries and approve exceptions for their event. Venue staff see none unless also organizers. Cross-event access denied. Entry lists shown publicly follow profile visibility (T1-AC-147).

## 9. Business rules
BR-011: capacity enforced atomically; category eligibility and partner details required; doubles with exactly the configured players and a captain; payment/entry status independent from eligibility; waitlist promotion follows published priority and expiry; organizer cannot silently alter eligibility after acceptance.

## 10. API and events
`POST/GET /tournaments/{id}/entries`, `POST /entries/{id}/withdraw`, `POST /entries/{id}/partner/accept`, `POST /entries/{id}/eligibility-decision`, `GET /tournaments/{id}/waitlist`.  
Events: `entry.created|confirmed|waitlisted|withdrawn`, `entry.promoted`, `eligibility.decided`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-036
Given the last available entry slot is requested concurrently, when registrations commit, then capacity is never exceeded.

### T1-AC-037
Given an entry is outside age/category/skill eligibility, when submitted, then it is rejected or routed to an authorized exception process.

### T1-AC-038
Given a doubles entry is submitted, when partner details are incomplete or duplicated contrary to event policy, then registration is blocked.

New:

### T1-AC-155
Given an entry is unpaid or payment is pending, when eligibility is evaluated, then eligibility status is computed and stored independently of payment status.

### T1-AC-156
Given a slot becomes free, when waitlist promotion runs, then the next entrant by the published priority is promoted, their payment window is recorded, and an unpaid promotion expires per the rule.

### T1-AC-157
Given an organizer changes the eligibility of an accepted entry, when the change is submitted, then a reason is required, the previous value is retained, an audit event is written, and the entrant is notified.

### T1-AC-158
Given a registration request is repeated with the same idempotency key, when processed, then one entry results and the same response is returned.

### T1-AC-159
Given a withdrawal occurs before or after draw publication, when processed, then the outcome follows the event's rule profile and any paid fee follows the event's cancellation terms.

### T1-AC-160
Given a doubles invitation is not accepted before its expiry, when the expiry passes, then the entry does not hold capacity beyond the configured window.

### T1-AC-307
Given the data an eligibility rule needs is missing, when eligibility is evaluated, then the entry goes to `under_review` and is never auto-approved, and evaluation uses stored server data, never client claims. **[PROPOSED]**

### T1-AC-308
Given an entry request repeats an idempotency key with a different payload, when it is processed, then it is rejected as a conflict and no entry is created or changed. **[PROPOSED]**

### T1-AC-309
Given a player or organizer acts on an entry, when the request is processed, then players reach only their own entries and organizers only entries of their own event. **[PROPOSED]**

### T1-AC-310
Given an eligibility decision, exception or withdrawal is made, when it commits, then actor, reason and time are recorded in an append-only audit event. **[PROPOSED]**

## 12. Test cases
Concurrent last-slot registration; waitlist ordering and expiry; doubles invitation lifecycle; duplicate and conflicting-category entries; eligibility matrix (age, category, skill) per rule profile; payment-independent eligibility; withdrawal before and after draw; exception workflow audit; idempotent entry writes.

## 13. Telemetry
Registration conversion and drop-off by step, waitlist length and promotion time, eligibility rejection reasons, exception counts.

## 14. Dependencies
REQ-001, REQ-007, REQ-008, REQ-010, REQ-012, REQ-017, REQ-021; ADR-008, ADR-009, ADR-011.

## 15. Open decisions
- OD-1 Eligibility inputs available at launch (age band, category, rating) and verification method.
- OD-2 Invitation expiry and capacity-hold window.
- OD-3 Waitlist enabled by default or per event; promotion payment window.
- OD-4 Refund and substitution rules by withdrawal timing (set per event within platform limits).
- OD-5 Team events beyond doubles.
- OD-6 Use of platform-estimated rating in eligibility (ADR-009).
