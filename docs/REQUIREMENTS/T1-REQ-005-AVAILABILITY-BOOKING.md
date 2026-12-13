# T1-REQ-005-AVAILABILITY-BOOKING

**Domain:** Availability & Booking  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-003, BR-004, BR-005, BR-006, BR-007  
**Decisions:** ADR-014 (occupancy/concurrency), ADR-007 (job queue) and ADR-013 are accepted; ADR-002 (payments) is still Open

## 1. Purpose
Show advisory availability, create atomic holds, and take a booking through confirmation, check-in, completion or termination, with no overlapping blocking reservation for a court and no duplicate charge.

## 2. Actors
Player (books, cancels); venue staff (check-in, no-show, overrides); system worker (expiry); payments module (confirmation signal); platform support (disputes).

## 3. Scope
**In:** availability query; hold creation; booking state machine; confirmation on verified payment; cancellation and reschedule under the stored policy snapshot; check-in; no-show; staff overrides with audit; hold expiry.  
**Out of launch scope (DR-10, decided 2026-11-30):** recurring bookings, split payment among participants (`booking_participants.payment_share_minor` exists in the logical model; the schema must not preclude it) and a court waitlist. **In launch scope (DR-10):** bookings entered by venue staff on behalf of players (walk-in, cash, pay-later, comped); their policy is **not yet written** (BR-004's "approved pay-later/comped policy") **[OD-8]**. Tournament use of courts (REQ-013).

## 4. Preconditions
Court is bookable (REQ-003). A valid, unexpired quote exists (REQ-006). The actor is authenticated (REQ-001). The `Idempotency-Key` header is supplied for hold and confirmation writes.

## 5. Main flows
**Availability (advisory):** derive free intervals from operating hours minus blocking occupancy within the booking horizon; show venue timezone. Availability is never a guarantee (BR-003).  
**Hold:** request with quote ID and idempotency key → single transaction: verify court bookable, quote valid, interval satisfies slot/duration/horizon/buffer rules, no blocking overlap → insert hold with `expires_at` → return booking in `held`.  
**Payment:** create payment intent (REQ-007) → booking `awaiting_payment` → verified provider event → confirmation transaction re-validates state and expiry → `confirmed`.  
**Check-in/completion:** within the check-in window → `checked_in` → `completed` after end.  
**Cancellation:** evaluate refund/fee against the stored policy snapshot (BR-007) → refund flow via REQ-007.

**State machine (BR-004, frozen 2026-11-30, DR-05):** `draft → held → awaiting_payment → confirmed → checked_in → completed`; side states `expired`, `cancelled`, `rejected`, `no_show`, `disputed`. Blocking states (reserve the court interval via `court_occupancy`, ADR-014): `held`, `awaiting_payment`, `confirmed`, `checked_in`. All others free the interval. The booking owns its status; hold expiry is an attribute of the occupancy row, not a second status. Changes to the list need a documented change record.

**[PROPOSED] allowed transitions** (draft; the list of states is frozen, the transitions below still need approval; any pair not listed is invalid and rejected by the domain service and, where practical, by a database check):

| From | To | Trigger / guard |
|---|---|---|
| `draft` | `held` | Hold created atomically with an occupancy row (valid unexpired quote, no overlap) |
| `draft` | `cancelled` | Customer abandons before a hold exists |
| `held` | `awaiting_payment` | Payment intent created (REQ-007) before `hold_expires_at` |
| `held` | `expired` | `hold_expires_at` passed (worker or write-time check); occupancy released |
| `held` | `cancelled` | Customer cancels; occupancy released |
| `awaiting_payment` | `confirmed` | Verified, deduplicated provider event; confirmation transaction re-validates state and expiry (BR-004, OD-2 for late payment) |
| `awaiting_payment` | `expired` | `hold_expires_at` passed without verified payment |
| `awaiting_payment` | `cancelled` | Customer cancels before payment completes |
| `awaiting_payment` | `rejected` | Venue/court becomes unbookable before confirmation (suspension, blackout); refund path if money was received |
| `confirmed` | `checked_in` | Within check-in window, authorized actor |
| `confirmed` | `cancelled` | Customer or venue cancellation; refund per policy snapshot (BR-007) |
| `confirmed` | `no_show` | Check-in window expired; authorized venue action or approved automation |
| `checked_in` | `completed` | After booked end time |
| `completed`, `no_show`, `cancelled` | `disputed` | Dispute opened (REQ-018) after the booked interval has ended or the booking is already released. `disputed` is non-blocking (BR-004: all states outside the four blocking states release the court), so a dispute must never move an upcoming `confirmed` or in-progress `checked_in` booking to `disputed`; disputes raised earlier are tracked on the dispute record only. Outcome states are not defined yet **[OD-7]** |

Terminal states: `expired`, `rejected`, and (apart from `disputed`) `cancelled`, `completed`, `no_show`. Every transition writes a `booking_events` row (actor, reason, time). Staff overrides need permission, reason and an audit event. Rescheduling is not a state; its rules are open **[OD-6]**.

## 6. Alternate and failure flows
- Overlap or invalid interval: conflict response (`BOOKING_SLOT_UNAVAILABLE`), no state change.
- Duplicate hold/confirmation request: same result returned (T1-AC-017). Same key with a different payload: rejected (T1-AC-093).
- Hold expires: worker transitions to `expired`; every write also checks expiry so correctness never depends on the worker (architecture §6).
- **Payment succeeds after expiry:** never silently confirms a conflicting slot. Per DR-09 (decided 2026-11-30): re-validate; confirm only if the court interval is still free, otherwise refund automatically (the platform bears the provider fee; pre-approved by policy, to be confirmed against DR-16). The re-claim mechanism in ADR-014 is open (DR-55).
- Payment provider outage/timeout: booking stays `awaiting_payment` until expiry; no phantom confirmation, no duplicate charge.
- Venue suspended or court blocked between hold and payment: confirmation fails safely and triggers refund path.
- Network drop at checkout: client re-fetches authoritative state without resubmitting (REQ-023 T1-AC-071).

## 7. Data entities
Per ADR-014 (Accepted 2026-11-30) and `DATABASE_DESIGN.md`: `bookings` (policy_snapshot, quote_snapshot, status owner), `court_occupancy` (single blocking mechanism for bookings, blackouts, buffers and tournament court use; exclusion constraint on `(court_id, during)`; `hold_expires_at` holds the hold expiry), `booking_participants` and `waitlist_entries` (both out of launch scope until DR-10). `booking_holds` is no longer a status owner. Because an exclusion constraint cannot evaluate expiry, expired holds are cleared in the same transaction as any new hold insert.  
**[PROPOSED]** `booking_events` (state-transition log), `idempotency_keys` (scope, key hash, request hash, response, expiry).

## 8. Permissions
Player: own bookings only. Venue staff: bookings of their venue with function grants; overrides need explicit permission, reason and audit (BR-004). Platform support: audited elevation only (REQ-022). Client-supplied price, status, tenant or payment state is never trusted.

## 9. Business rules
BR-003 (UTC, half-open `[start,end)`, advisory availability, configurable duration/increments/buffer/horizon); BR-004 (atomic hold, non-extendable expiry, confirmation requires verified payment, idempotent confirmation, policy snapshot, audited overrides); BR-005, BR-006, BR-007 as referenced.

## 10. API and events
`GET /courts/{id}/availability`, `POST /booking-holds`, `POST/GET /bookings`, `GET /bookings/{id}`, `POST /bookings/{id}/confirm|cancel|check-in`.  
Events: `booking.held`, `booking.expired`, `booking.confirmed`, `booking.cancelled`, `booking.checked_in`, `booking.no_show`, `booking.completed`, `booking.override_applied`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-015
Given two users attempt overlapping reservations for the same court concurrently, when both submit a hold, then at most one blocking hold/booking succeeds.

### T1-AC-016
Given a hold expires without valid payment, when expiry processing runs, then inventory becomes available and the expired hold cannot be confirmed.

### T1-AC-017
Given a confirmed booking exists, when a duplicate confirmation request is received, then the same booking result is returned without duplicate booking or charge.

### T1-AC-018
Given a booking interval ends exactly when the next begins, when overlap is checked using half-open intervals, then the adjacent bookings are allowed unless a configured buffer blocks them.

### T1-AC-019
Given a player cancels, when the booking policy snapshot is evaluated, then the displayed refund/fee matches the stored policy version.

New:

### T1-AC-091
Given a hold's `expires_at` has passed but the worker has not run, when a new hold or confirmation is attempted for that interval, then the expired hold is treated as non-blocking and cannot be confirmed.

### T1-AC-092
Given a verified payment arrives after hold expiry, when it is processed, then the outcome follows the approved late-payment policy (OD-2) and never creates an overlapping confirmed booking.

### T1-AC-093
Given an idempotency key is reused with a different request payload, when the request is received, then it is rejected without side effects.

### T1-AC-094
Given a request violates configured duration, slot increment, buffer or booking-horizon rules, when validated server-side, then it is rejected regardless of client checks.

### T1-AC-095
Given staff apply an override (for example, manual cancellation or status correction), when it commits, then permission, reason and an audit event are required and recorded (BR-004).

### T1-AC-096
Given check-in or no-show is attempted outside its configured window or by an unauthorized actor, when processed, then it is rejected; no-show requires the window to have expired (BR-007).

### T1-AC-097
Given availability or booking times are returned, when displayed, then UTC instants are accompanied by the venue timezone identifier and render in venue-local time.

### T1-AC-243
Given a booking status change is requested, when the pair of statuses is not in the §5 transition table, then it is rejected and the status is unchanged; and every accepted transition writes a `booking_events` row with actor, reason and time. **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-244
Given a duplicate hold request arrives with the same idempotency key and payload, when processed, then the same hold is returned, no second hold or occupancy row is created, and the per-user hold cap is not counted twice. **[PROPOSED]**

### T1-AC-245
Given a customer cancels a booking in `awaiting_payment` while a verified payment for it arrives, when both are processed, then the booking is never both cancelled and confirmed, and any money received goes to the refund path (BR-006). **[PROPOSED]**

### T1-AC-246
Given the venue or court becomes unbookable between hold and payment, when payment is verified, then the booking is not confirmed, moves to `rejected` per §5, and money received follows the refund path. **[PROPOSED]**

### T1-AC-247
Given a player requests a booking they do not own, or staff of another venue request a booking, when processed, then access is denied and audited; staff see only bookings of venues for which they hold a function grant. **[PROPOSED]**

### T1-AC-248
Given a booking is entered by staff as walk-in, cash, pay-later or comped, when no verified payment exists, then it cannot reach `confirmed` until the policy of OD-8 is approved and applied (BR-004). Interim rule, to be replaced when OD-8 is written. **[PROPOSED]**

### T1-AC-249
Given a booking has stored its quote and policy snapshots, when prices, rules, policies or fees change afterwards, then the booking's snapshots, price and refund outcome do not change and no role can edit them. **[PROPOSED]**

### T1-AC-250
Given the availability endpoint is called, when it returns intervals, then they exclude all blocking occupancy and treat expired holds as free (T1-AC-235), and every instant carries the venue timezone (T1-AC-097). **[PROPOSED]**

## 12. Test cases
From `docs/QA/TEST_STRATEGY.md` booking suite: simultaneous overlapping holds; adjacent intervals and buffers; hold-expiry vs payment race; duplicate booking/checkout; timezone boundaries; maintenance conflict; policy snapshot. Plus: expiry-on-write without worker; late payment per OD-2; idempotency payload mismatch; state-transition table (all valid/invalid pairs); load test of popular evening slots; availability-query latency against p95 target; cross-tenant booking access.

## 13. Telemetry
Hold creation success/conflict rate, hold-to-confirmation conversion, expiry rate, late-payment count, confirmation latency, override count, availability query latency, occupancy constraint violations (expected zero).

## 14. Dependencies
REQ-003, REQ-006, REQ-007, REQ-017, REQ-021, REQ-023; ADR-014, ADR-007, ADR-002.

## 15. Open decisions
- OD-1 ~~Final state list~~ **Resolved 2026-11-30 (DR-05):** BR-004 list frozen. A draft transition table is in §5 and needs approval.
- OD-2 ~~Late payment after expiry~~ **Resolved 2026-11-30 (DR-09):** re-validate and confirm only if the interval is still free, otherwise refund automatically; the platform bears the provider fee; pre-approved by policy, to be confirmed against DR-16.
- OD-3 Hold duration, check-in window, booking horizon, slot increments, buffers. **Approach decided 2026-11-30 (DR-25); no values set:** one platform-wide hold duration set after DR-13 (at least the provider payment window plus a margin); a per-user cap on active holds; platform defaults with venue overrides inside platform limits for horizon, increments, durations and buffer; check-in window and no-show per BR-007. Values and owners are still needed. *Note 2026-12-17: slice 5 on branch `phase1-slice5-checkin-noshow` builds the window as venue data with placeholder test values only; OD-3 is still open (`docs/OPERATIONS/PHASE_1_SLICE_5_HANDOFF.md`).*
- OD-4 ~~Booking variants in launch scope~~ **Resolved 2026-11-30 (DR-10):** staff-entered walk-in, cash, pay-later and comped bookings are in; recurring, split payment and waitlist are out. The policy for the staff-entered bookings is new OD-8.
- OD-5 ~~Single status source~~ **Resolved 2026-11-30 (DR-05):** the booking owns status; hold expiry lives on the occupancy row (ADR-014).
- OD-6 Reschedule rules and limits (BR-007 mentions configurable limits). **Deferred 2026-11-30 (DR-25):** reschedule is a later release; at launch a player cancels and rebooks. *Note 2026-12-16: a Troops-only build of reschedule exists on branch `phase1-slice4-reschedule` at the product owner's request (`docs/OPERATIONS/PHASE_1_SLICE_4_HANDOFF.md`); this decision is unchanged.*
- OD-7 Outcome states or resolution of `disputed` bookings (return to prior state, refunded, upheld), owned jointly with REQ-018. Also open: whether a dispute raised before play should block the slot, which would need a decision on BR-004 and ADR-014 (see ADR-014 open points).
- OD-8 Policy for staff-entered walk-in, cash, pay-later and comped bookings: who may enter or comp (function and approval), pay-later deadline and what happens when it passes, how cash is recorded in the ledger (DR-13, DR-14), limits, audit, and which states they use under the frozen BR-004 list. No such booking may confirm without verified payment until this is written.
