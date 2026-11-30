# Business Rules — Authoritative Baseline

**Document ID:** T1-BR-001  
**Status:** Approved as the working baseline for foundation work (invariants only; `CONFIGURABLE` values are not set). Approver name and date: not yet recorded; the product owner must add them. BR-004 state list frozen 2026-11-30 (DR-05).  
Rules below are mandatory invariants. Values marked `CONFIGURABLE` require an approved platform/venue/event setting; do not hard-code them.

## BR-001 Identity and tenancy
- A person has one platform identity and may belong to multiple organizations or events.
- Organization, venue, court, staff and financial data are tenant-scoped.
- Tenant context is derived from authenticated membership and resource ownership, never trusted from a client-supplied tenant ID alone.
- Platform support access is exceptional, justified, time-bounded and audited. Maximum elevation duration is **[CONFIGURABLE]** (DR-16).
- Multi-factor authentication is mandatory for all platform roles, organization owners and venue managers; other roles per later risk review (DR-11, decided 2026-11-30).
- Granting a platform role requires approval by a second person (DR-11). One login may hold several role contexts.

## BR-002 Venue and court inventory
- Every bookable court belongs to exactly one venue; every venue belongs to an organization.
- Court status: draft, active, maintenance, suspended, archived.
- Only active courts with valid operating hours and published price rules can be booked.
- Maintenance/blackout intervals block new bookings and trigger conflict handling for existing reservations.
- Venue status set (DR-12, decided 2026-11-30): `draft`, `pending_review`, `approved`, `published`, `rejected`, `suspended`, `unpublished`, `archived`. Changes to legal name, address, timezone or ownership require re-review. Allowed transitions are specified in T1-REQ-002 (draft, pending approval).

## BR-003 Availability and time
- Persist timestamps in UTC; retain the venue IANA timezone for display and local recurrence.
- Booking intervals are half-open `[start, end)` to allow adjacent bookings.
- A booking is unavailable if it overlaps another blocking reservation or maintenance interval for the same court.
- Availability shown to the user is advisory until a server-side hold is successfully created.
- Duration, slot increments, buffer/turnover time and booking horizon are **[CONFIGURABLE]** by venue/platform policy (DR-25).

## BR-004 Booking lifecycle
State machine (frozen 2026-11-30, decision DR-05; changes need a documented change record):
`draft → held → awaiting_payment → confirmed → checked_in → completed`
Alternative terminal/intermediate states: `expired`, `cancelled`, `rejected`, `no_show`, `disputed`.
- Blocking states (reserve the court interval): `held`, `awaiting_payment`, `confirmed`, `checked_in`. All other states release it.
- The booking owns its status. Hold expiry is an attribute of the court occupancy row (ADR-014), not a second status.
- A hold has an expiry timestamp and cannot be extended indefinitely. Hold duration and check-in window are **[CONFIGURABLE]** (DR-25); hold duration must exceed the payment provider's payment window.
- Hold creation and overlap validation must be atomic.
- Confirmation requires verified payment or an explicitly approved pay-later/comped policy. Staff-entered walk-in, cash, pay-later and comped bookings are in launch scope (DR-10, decided 2026-11-30), but the policy that governs them (who may enter or comp, pay-later deadline, how cash is recorded in the ledger, limits, approval and audit) is **not yet defined**; until it is, no such booking may confirm without verified payment.
- A payment that arrives after the hold expired is re-validated: the booking confirms only if the court interval is still free; otherwise the payment is refunded automatically through the approved refund path. The platform bears the provider fee on that refund; the refund is pre-approved by policy, to be confirmed against DR-16 (DR-09, decided 2026-11-30).
- Booking confirmation is idempotent.
- Cancellation/refund eligibility is evaluated against the policy snapshot attached to that booking, not today's policy.
- Staff overrides require permission, reason and audit event.

## BR-005 Pricing
- Server calculates price; client-submitted totals are informational only.
- Price quote is itemized: base court price, duration, peak/off-peak, member discount, promotion, taxes/fees and total.
- Price rules are versioned and a booking stores an immutable quote snapshot.
- Currency uses integer minor units; no floating point.
- Discounts cannot create negative totals. Stacking rules are explicit.
- Price-rule precedence (DR-28, decided 2026-11-30): the most specific rule wins (court rule over venue rule; explicit date range over weekly pattern). Equal-specificity overlaps are rejected when the rule set is published. Price-rule and policy definitions use a typed, versioned schema.
- An unexpired quote is honoured exactly as issued. After expiry, or when any input changes, a new quote is issued and the user must accept it before payment. A venue price change alone does not invalidate an unexpired quote (DR-08, option A, decided 2026-11-30). A quote's lifetime is bound to the hold duration and is never longer (**[CONFIGURABLE]** through DR-25).
- Percentage amounts (fees, discounts) are rounded per line item with one documented rule (DR-07, partly decided 2026-11-30). The rounding mode and who bears any remainder are **not yet decided** (finance).
- A price that differs from the quote because the quote expired or an input changed requires re-acceptance before payment (see the DR-08 rule above).

## BR-006 Payments and refunds
- Payment states are separate from booking states.
- A provider webhook is verified, deduplicated and processed idempotently.
- Never mark payment paid from a browser redirect alone.
- Maintain immutable transaction/ledger entries; corrections use compensating entries.
- Refunds are policy-driven, traceable and require approval based on amount/risk threshold (threshold **[CONFIGURABLE]**, DR-16).
- Reconcile provider settlement against internal ledger and venue payable.
- Payment provider outages must not create duplicate charges or phantom confirmations.
- Payouts require verified beneficiary, settlement eligibility and finance approval.
- Provider capabilities and legal merchant model must be confirmed before production.

## BR-007 Cancellation, reschedule and no-show
- Policy is snapshotted at booking time and clearly shown before payment.
- Cancellation windows, fees, refund percentages, reschedule limits and no-show rules are **[CONFIGURABLE]** (DR-17, DR-25).
- Weather closure and venue cancellation use separately configured policy paths.
- Refund calculation must be deterministic and explainable.
- No-show marking requires check-in window expiry and authorized venue action or approved automation.

## BR-008 Membership and packages
- Membership benefits are scoped to organization/venue or platform according to plan.
- Priority booking, discount, included hours, blackout dates and expiry are explicit plan rules.
- Package usage is ledgered; corrections are auditable.
- Subscription renewal/cancellation and failed payment states must be explicit.

## BR-009 Player profiles and matching
- Skill ratings are labeled as platform-estimated, self-declared or externally verified.
- Never present platform rating as official UTR/association rating unless authorized source integration verifies it.
- Matching uses consented profile fields and **[CONFIGURABLE]** filters (DR-40, DR-43).
- Block/report/privacy settings override discovery and messaging.
- Junior profiles require approved guardian and safeguarding workflow.

## BR-010 Tournament configuration
- Each event has a versioned rule profile: governing rules, event format, scoring, eligibility, tie-break criteria, walkover/retirement/default rules and dispute process.
- Event configuration is frozen at publication/registration opening, except controlled amendment with participant notification and audit.
- Target capability of the format engine (the formats available in the first release are decided in DR-35/ADR-008; anything not yet supported is rejected, not approximated): singles, doubles, mixed doubles, team events, round robin, single elimination, double elimination, group-to-knockout, consolation and configurable draw structures.
- Unsupported/ambiguous formats must be rejected, not approximated silently.
- Bye allocation, seeding, lucky-loser, withdrawal and replacement rules are explicit per event.
- Draw generation must be deterministic from recorded inputs and seed; retain version and audit.
- Re-draw after publication requires authorized approval, reason, impact analysis and notification.

## BR-011 Tournament registration and eligibility
- Registration capacity is enforced atomically.
- Entry requires category eligibility and required participant/partner details.
- Doubles entries have exactly the configured number of players and a defined captain/contact.
- Payment/entry status is independent from eligibility status.
- Waitlist promotion follows published priority and expiry rules.
- Organizer cannot silently alter eligibility after entries are accepted.

## BR-012 Scheduling and court allocation
- A player/team cannot have overlapping scheduled matches.
- Minimum rest interval is **[CONFIGURABLE]** per event/rule profile (DR-38).
- Court availability, surface, capacity, maintenance, lighting and event constraints are considered.
- Scheduler produces a proposal; organizer/director approves publication.
- Rescheduling records old/new time, reason, actor and affected participants.
- Weather delays and suspension support resume/restart policy.

## BR-013 Scoring and results
- Scoring engine supports standard advantage games, no-ad, standard tie-break, match tie-break and configured set formats.
- Rule profile determines scoring; do not infer from tournament label.
- Score entry validates legal transitions and match completion.
- Result statuses include completed, walkover, retired, default, abandoned, postponed and disputed.
- Published results are immutable to ordinary users; correction requires authorized workflow, reason, prior value and audit.
- ITF Rules of Tennis are a reference baseline; event regulations and approved alternatives may override where permitted. Verify current rulebook for each sanctioned event.

## BR-014 Reviews, moderation and disputes
- Only eligible participants/bookers can submit a review under configured policy.
- Moderation actions include reason and audit.
- Dispute evidence access is restricted and retained under approved retention schedule.
- Reviews cannot be bought, suppressed or edited by venue staff outside moderation policy.

## BR-015 Notifications
- Critical transactional notifications are generated from committed domain events.
- Delivery retries do not duplicate business actions.
- Users manage non-essential preferences; mandatory transactional notices follow legal/product policy.
- Notifications avoid exposing sensitive personal or payment data.

## BR-016 AI actions
- AI outputs are suggestions unless an explicit low-risk action is allowlisted.
- AI cannot bypass permissions or query data beyond the invoking user's authorization.
- AI-generated tournament draw/schedule is a draft until approved.
- Refund, payout, price change, official result publication, eligibility override, user suspension and destructive actions require human approval.
- Every AI tool call is authenticated, authorized, validated, logged and bounded.
- AI must disclose uncertainty and cite internal records used for factual operational answers.

## BR-017 Audit and retention
- Audit records are append-only to application roles; protect integrity at storage/backup level.
- Record actor, action, target, timestamp, tenant, request/correlation ID, reason and before/after references where appropriate.
- Retention periods are **[CONFIGURABLE]** by data class and approved legal policy (DR-21).
- Support data export/correction/deletion workflows consistent with applicable law and retention obligations.

## BR-018 Marketplace ranking and fees
- Search ranking inputs and paid placement are disclosed.
- Fees and commission are versioned and shown before booking/registration.
- Venue payout statement explains gross amount, discounts, fees, refunds, chargebacks and net payable.

## Register of CONFIGURABLE values
Every value marked **[CONFIGURABLE]** above. No owner has set an initial value yet; the decision row says where it will be decided (Phase 0 item 13). Do not hard-code any of these.

| Rule | Value | Decision row |
|---|---|---|
| BR-001 | Maximum support-elevation duration | DR-16 |
| BR-003 | Booking duration, slot increment, buffer/turnover, booking horizon: platform defaults; venues may override within platform-set limits (values not set) | DR-25 |
| BR-004 | Hold duration: one platform-wide value, must exceed the provider payment window, set after DR-13 (not set); check-in window (not set); maximum active holds per user (not set) | DR-25 |
| BR-005 | Quote lifetime: never longer than the hold duration (not set separately) | DR-08, DR-25 |
| BR-006 | Refund approval amount/risk threshold | DR-16 |
| BR-007 | Cancellation windows, fees, refund percentages, reschedule limits, no-show rules | DR-17, DR-25 |
| BR-009 | Matching filters | DR-40, DR-43 |
| BR-012 | Minimum rest interval | DR-38 |
| BR-017 | Retention periods per data class | DR-21 |

## Known gaps (no rule yet; decision or new requirement needed first)
These are listed so they are not mistaken for omissions of intent. No rule has been drafted for them.
- Rounding mode and remainder owner (per-line rounding is decided; finance decides the rest) (DR-07).
- Late payment after hold expiry: rule decided (DR-09); ADR-014 still needs the re-claim step (DR-55) and the pre-approval needs DR-16.
- Policy for staff-entered walk-in, cash, pay-later and comped bookings, now in launch scope but not written (DR-10, G-04).
- Tax and receipt treatment (DR-14, ADR-010).
- Chargeback handling (DR-13, DR-16, G-05).
- Organizer use of another organization's courts (ADR-013 `tournament_court_grants`) is not yet reflected in BR-012.
- Coaching and lessons rules (DR-45).
- Privacy-rights handling, consent categories and retention (DR-21; BR-017 holds only the baseline).
- Rescheduling rules (BR-004, BR-007; G-03).

## Change log
- 2026-11-30: Added status line, decisions DR-05 (BR-004), DR-11 (BR-001), DR-12 (BR-002) and DR-28 (BR-005), CONFIGURABLE markers and register, BR-010 wording (target capability, DR-35), known-gaps list. Approver name and date still to be recorded.
- 2026-11-30: DR-07 (per-line rounding), DR-08, DR-09 and DR-10 recorded in BR-004/005 and the register after the chat session; DR-25 approach recorded in the CONFIGURABLE register (no values). Approver name still to be entered.
