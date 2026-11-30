# Product Workshop Pack — Booking, Pricing and Cancellation Policy

**Purpose:** settle the product-owned policy decisions that block the booking and pricing schema (Phase 0 backlog item 1, `DECISION_REGISTER.md` DR-07, DR-08, DR-09, DR-10, DR-17, DR-25). This pack is preparation material. Recommendations are drafting suggestions; any numeric values shown are **illustrative starting points for discussion and must be validated with venue and player input**, not facts about the market.  
**Outcome required:** a signed-off answer (or a dated deferral with an owner) for each decision in §4, recorded in `DECISION_REGISTER.md`, `BUSINESS_RULES.md` and the affected requirements.  
**Session brief:** a narrower brief for DR-07, 08, 09, 10 and 25 only, with pre-work, worked examples and a closing checklist, is in `WORKSHOP_DR-07-08-09-10-25.md`; DR-17 would then be a separate session with its own brief in `WORKSHOP_DR-17.md`.  
**Scope note:** Phase 0 backlog item 1 also covers roles, business model, commission and marketplace operating model; this pack does not. Draft that material separately (commission and fee versions are `DR-16`/BR-018; ranking and sponsored placement are DR-20). Two related decisions are not on this agenda and should be scheduled with the same people: DR-16 (refund approval thresholds, which DR-09 depends on) and DR-26 (timezone change once bookings exist, overnight operating windows).  
**Not in scope:** payment provider and merchant model (DR-13), tax (DR-14), privacy and retention (DR-21), tournament rule profiles (ADR-008). Those need finance or legal input and are handled separately.

## 1. Suggested attendees and roles
| Role | Why needed |
|---|---|
| Product owner (decision maker) | Final call on policy |
| Finance representative | Rounding, refunds, fees, remainder ownership |
| Venue operations representative(s) (2–3 venues of different sizes) | Reality check on hold times, buffers, maintenance, walk-ins |
| Customer support or operations lead | Dispute and refund experience |
| Engineering lead | Feasibility and consequences |
| Legal observer (optional, for DR-17) | Consumer-facing cancellation and refund wording |

Name the people before the session; owners in the register are currently roles only.

## 2. Pre-reads (30 minutes)
1. `docs/BUSINESS_RULES.md` BR-003 to BR-007.
2. `docs/REQUIREMENTS/T1-REQ-005-AVAILABILITY-BOOKING.md` and `T1-REQ-006-PRICING-POLICY.md` (flows and open decisions).
3. `docs/ADR/ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md` (summary section only).
4. This pack §4.

## 3. Agenda (about 3 hours, with a break)
| Time | Item | Decision |
|---|---|---|
| 0:00 | Goals, rules of the session, what is already decided (booking states, occupancy model) | none |
| 0:15 | Operating parameters: hold, buffer, horizon, increments, check-in | DR-25 |
| 0:50 | Quote validity and re-acceptance | DR-08 |
| 1:10 | Money rounding and remainders | DR-07 |
| 1:30 | Break | |
| 1:40 | Late payment after hold expiry | DR-09 |
| 2:00 | Venue-initiated cancellation, maintenance, weather | DR-17 |
| 2:30 | Launch scope of booking variants | DR-10 |
| 2:50 | Review decisions, owners, follow-ups | all |

## 4. Decision sheets
Each sheet gives context, options, a recommendation, and what it affects. Mark the outcome in the capture table (§5).

### 4.1 DR-25 Operating parameters
**Context:** the system needs configurable defaults and venue-level limits before availability, holds and quotes can be implemented (BR-003, BR-004).  
**Question set (per parameter: platform default, venue may override within limits?, who owns):**
| Parameter | Considerations | Illustrative options for discussion |
|---|---|---|
| Hold TTL | Must exceed the payment provider's payment window (unknown until DR-13); too long invites hoarding (threat T-13), too short fails QR payments | Short (minutes) with one fixed value for all venues vs per-payment-method TTL |
| Booking horizon | Venue planning vs fairness | Fixed platform maximum with venue override down only |
| Slot increments and durations | Venue scheduling patterns | Venue-defined from a short list (for example 30-minute or 60-minute increments) |
| Turnover buffer | Cleaning or changeover; applied as trailing pad (ADR-014) | Venue-defined, platform maximum |
| Check-in window and no-show timing | Staff workload, fairness | Window relative to start time; no-show only after window ends |
| Reschedule limits | BR-007 | Number and notice period per booking |
| Active holds per user | Controls hold hoarding | Small cap per user, per venue |

**Recommendation:** platform defaults with venue overrides inside platform-set limits; keep every value configurable (never hard-coded); pick conservative defaults and measure.  
**Affects:** REQ-005 T1-AC-094, REQ-003, search availability, T-13 abuse controls.  
**Evidence to bring:** current practice at 2–3 venues (booking increments, buffers, no-show rate, how long customers take to pay).

### 4.2 DR-08 Quote validity and re-acceptance
**Context:** BR-005 requires re-acceptance when price changes after a quote; T1-AC-022 allows honouring the old quote.  
**Options:** (A) honour an unexpired quote exactly as issued; after expiry or any input change, issue a new quote that the user must accept (recommended). (B) always re-quote at checkout. (C) honour quote only until the venue changes pricing.  
**Questions:** what quote lifetime (tie to hold TTL)? may a venue price change invalidate outstanding quotes?  
**Affects:** REQ-006 T1-AC-022, 103; conversion and support load.

### 4.3 DR-07 Money rounding and remainders
**Context:** percentage fees, discounts and splits produce fractions of a satang.  
**Options:** round per line item, or compute on the total and allocate; choose a rounding mode (half-up or half-even); decide who absorbs any remainder (platform, venue, or allocated to the largest line).  
**Recommendation (engineering view):** round per line with one documented rule so every line is reproducible and statements add up; finance decides the mode and remainder owner.  
**Affects:** REQ-006, REQ-007, ledger tests, settlement statements.  
**Bring:** two or three real examples (a discounted peak slot with a platform fee) so finance can check the arithmetic.

### 4.4 DR-09 Payment received after hold expiry
**Context:** a payment can succeed after the hold has expired (provider delay, user pays late).  
**Options:** (A) re-validate: confirm only if the slot is still free, otherwise refund automatically via the approved refund path (recommended). (B) always refund. (C) extend the hold when a payment is in progress (rejected earlier: holds must not be extendable indefinitely, BR-004).  
**Questions:** who bears the provider fee on automatic refunds? Is an automatic refund within the approval thresholds (DR-16), or pre-approved by policy?  
**Affects:** REQ-005 T1-AC-092, REQ-007 T1-AC-137, support workload.

### 4.5 DR-17 Venue-initiated cancellation, maintenance and weather
**Context:** maintenance may overlap confirmed bookings; weather closures differ from other venue cancellations (BR-007).  
**Options:** (A) venue may reschedule only with the player's consent, otherwise cancel with full refund and notice (recommended default); (B) add compensation (credit) for short-notice venue cancellations; (C) weather policy configurable per venue with platform minimum.  
**Questions:** minimum notice for maintenance? Who approves? Are outdoor weather closures refunded in full or credited? What limits do venues have on the refund tiers they configure for player-initiated cancellations?  
**Affects:** REQ-003 resolution workflow, REQ-006 policy limits, REQ-007 refunds, notification templates.  
**Note:** wording shown to consumers may need legal review.

### 4.6 DR-10 Launch scope for booking variants
**Context:** the logical model contains participants, waitlist and similar structures, but no requirement defines them.  
**Items to decide in or out for launch:** recurring bookings, split payment among players, court waitlist, walk-in/cash/pay-later or comped bookings entered by staff.  
**Recommendation:** out of launch scope; keep the data model able to add them. Ask venues whether any is a launch blocker (especially walk-ins and cash).  
**Affects:** REQ-005 scope, authorization matrix ("create booking on behalf"), payments (cash flows outside the provider).

## 5. Decision capture template
Copy one row per decision. Do not leave a decision without an owner and date.

| DR | Decision (final wording) | Chosen option | Parameter values (if any) | Decided by | Date | Follow-ups (owner, due) | Docs to update |
|---|---|---|---|---|---|---|---|
| DR-25 | | | | | | | REQ-005, REQ-003, BR-003 |
| DR-08 | | | | | | | REQ-006, BR-005 |
| DR-07 | | | | | | | REQ-006, REQ-007 |
| DR-09 | | | | | | | REQ-005, REQ-007 |
| DR-17 | | | | | | | REQ-003, REQ-006, BR-007 |
| DR-10 | | | | | | | REQ-005, matrix |

## 6. After the workshop
1. Write a change record with the named approver for each decision (`docs/OPERATIONS/CHANGE_RECORDS/TEMPLATE.md`); update the decision register, `BUSINESS_RULES.md` and affected requirements; resolve the matching OD entries.
2. Fill in the owner and initial value for each parameter decided in the "Register of CONFIGURABLE values" in `BUSINESS_RULES.md` (backlog item 13).
3. Re-check `docs/QA/TRACEABILITY_MATRIX.md` gaps G-01 to G-06.
4. Hand deferred items to named owners with dates.

## 7. Companion interview guides (backlog items 2 and 3)
Short guides so venue and player interviews feed this workshop. Record answers without personal data in notes; store raw recordings only with consent.

**Venue interview (30–45 minutes)**
- How are courts booked today (phone, chat, walk-in, an existing system)? Share of each.
- Operating hours, peak periods, price structure, member pricing.
- Slot lengths, turnover time, how far ahead bookings open.
- Cancellation, no-show and refund rules today; how often they are applied; disputes.
- Maintenance and weather closures: frequency, notice given, what customers get.
- How do customers pay (cash, transfer, QR, card)? Timing relative to booking.
- Staff roles and who needs access to what.
- How and when do you expect to be paid out; what business documents would you be able to provide to verify your organization (input to DR-13, DR-23).
- What would make you list courts on a marketplace, and what would stop you?

**Player interview (30 minutes)**
- How do you find and book courts now? What fails?
- How far ahead do you book? How long does payment take you?
- What cancellation terms feel fair? What happened the last time a venue cancelled on you?
- Do you split costs with others? How?
- What would you need to see before paying (price breakdown, policy)?

Questions for both: what information do you want in a booking confirmation? Which language and notification channel do you use?
