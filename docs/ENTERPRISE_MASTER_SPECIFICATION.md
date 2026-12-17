# Enterprise Master Specification

**Document ID:** T1-MASTER-001  
**Version:** 1.0 baseline  
**Status:** Approved (foundation scope and intent only); detailed requirements are `Draft` and require review  
**Approver / approval date:** Not yet recorded. The product owner must enter the named approver and date here (decisions to date were given via chat; see `docs/OPERATIONS/DECISION_REGISTER.md`).  
**Product:** BACKSPIN

## 1. Executive summary
BACKSPIN is a multi-vendor tennis ecosystem connecting players, court operators, tournament organizers, officials/coaches and platform administrators. The platform combines court discovery and booking, secure payments, player/community features, tournament operations, match scoring, club management and analytics through a shared identity, API and data platform.

## 2. Vision and value
**Vision:** Make it simple to find a court, play with the right people, compete in well-run events and operate tennis facilities profitably.

**Value by stakeholder**
- Player: reliable availability, transparent prices and policies, easy booking, player discovery, competition history.
- Venue owner: utilization, revenue, inventory, staff, customer and event management.
- Organizer: registration, eligibility, draw, scheduling, scoring and communications in one workflow.
- Official/staff: controlled access to check-in, court operations, scoring and incident handling.
- Platform: trusted marketplace, transaction visibility, quality control and scalable partner network.

## 3. Product principles
1. Trust before convenience: availability, prices, payment and results must be accurate.
2. One source of truth: shared identity, booking, player and tournament records.
3. Mobile-first player experience; operationally efficient web portals.
4. Transparent marketplace ranking, fees, cancellation and refund policies.
5. Configurable competition rules; never assume every event follows the same format.
6. Privacy and tenant isolation by design.
7. Human accountability for consequential actions.
8. Accessible, bilingual-ready, observable and testable.

## 4. Market and localization
- Initial market: Thailand.
- Initial locale: `th-TH`; English `en` supported in architecture and content model.
- Default timezone: `Asia/Bangkok`; venue/event timezone is authoritative for local schedules.
- Initial currency: THB, represented as integer satang.
- Thai payment methods: integrate through a contracted provider that supports the required payment methods and verifiable callbacks. PromptPay/Thai QR must not be represented as confirmed until provider, merchant onboarding and reconciliation design are approved.
- Address, phone, tax and receipt fields must be localization-aware.
- PDPA compliance is a legal workstream requiring qualified review; this specification is not legal advice.

## 5. Platforms and product surfaces
### 5.1 Player experience
Responsive web is the only client; native mobile apps are out of scope (decision of 2026-12-14, ADR-003 Dropped). "Mobile-first" in §3 refers to design priority (small-screen layouts, touch targets) on the web client. Experience scope: discovery, search, venue details, availability, booking, payment, cancellation, community, open matches, tournament discovery/registration, live scores, profile and notifications.

### 5.2 Venue owner portal
Organization onboarding, venue/court inventory, operating hours, price rules, blackout periods, bookings, members, staff, services, event hosting, payout/reconciliation reports and analytics.

### 5.3 Organizer portal
Tournament creation, event rules, categories, registration, eligibility, seeding, draws, scheduling, court allocation, officials, scoring oversight, publication and financial reports.

### 5.4 Official/staff tools
Check-in, participant validation, match queue, court assignment, score entry, incident recording and controlled correction workflows.

### 5.5 Platform administration
KYC/business review, venue/organizer approval, marketplace configuration, commissions, payment operations, disputes, moderation, support, audit and platform analytics.

## 6. Scope and modules
- M01 Identity, authentication and authorization
- M02 Organization, club, venue and court management
- M03 Marketplace discovery and search
- M04 Availability and booking engine
- M05 Pricing, promotions and cancellation policies
- M06 Payment, refunds, ledger, settlement and reconciliation
- M07 Player profile, skill level, friends and community
- M08 Open matches and player matching
- M09 Tournament management
- M10 Draw, seeding and competition formats
- M11 Match scheduling, court allocation and scoring
- M12 Coaching, lessons and academy
- M13 Membership, packages and loyalty
- M14 Notifications and messaging
- M15 Reviews, moderation and dispute handling
- M16 Analytics and reporting
- M17 AI assistant and controlled automation
- M18 Audit, security, operations and platform administration

### 6.1 Module to requirement mapping
| Module | Requirements |
|---|---|
| M01 | T1-REQ-001 |
| M02 | T1-REQ-002, 003 |
| M03 | T1-REQ-004 |
| M04 | T1-REQ-005 |
| M05 | T1-REQ-006 |
| M06 | T1-REQ-007 |
| M07 | T1-REQ-008 |
| M08 | T1-REQ-009 |
| M09 | T1-REQ-010, 011 |
| M10 | T1-REQ-012 |
| M11 | T1-REQ-013, 014 |
| M12 | T1-REQ-016 |
| M13 | T1-REQ-015 |
| M14 | T1-REQ-017 |
| M15 | T1-REQ-018 |
| M16 | T1-REQ-019 |
| M17 | T1-REQ-020 |
| M18 | T1-REQ-021, 022, 024 |
| Cross-cutting (client surface) | T1-REQ-023 Mobile Experience |

This mapping is a proposal derived from requirement titles; confirm it at requirements review. Official/staff tools (§5.4) are covered only indirectly (check-in in REQ-005, scoring in REQ-014); a dedicated requirement or an explicit decision on their placement (responsive web, since native apps are dropped) is still needed.

## 7. Out of scope for initial launch unless separately approved
- Hardware gate/lighting/IoT control.
- Automated camera line-calling or AI video officiating.
- Native smartwatch integrations.
- Native mobile apps (iOS/Android), app-store release, push tokens, device registry and app version gating (dropped 2026-12-14).
- Federation-certified rating or ranking without an approved governing-body integration.
- Cross-border settlement and multi-currency payout.
- Betting, gambling or prize pools that trigger regulated activity.
- Autonomous AI refund, payout, result correction or production administration.

## 8. Roles and authorization
A user may hold multiple roles. Roles are scoped to resources:
- Platform Super Admin
- Platform Operations / Support / Finance / Moderator
- Organization Owner
- Venue Manager
- Venue Staff / Front Desk
- Tournament Organizer
- Tournament Director
- Referee / Chair Umpire / Scorer
- Coach
- Player
- Guardian (for approved junior workflows)

Authorization matrix coverage (`docs/SECURITY/AUTHORIZATION_MATRIX.md`) currently excludes Guardian, Referee/Scorer, Coach, Moderator and Tournament Director; those rows are added when their requirements are rewritten.

Role membership is not global by default. A venue manager of Club A must not access Club B. Tournament roles are scoped to a specific event. Sensitive support access requires reason, time-bounded elevation and audit.

## 9. Key user journeys
### Player booking
Discover → select venue/court → select local date/time/duration → see full price and policy → temporary hold → payment → verified confirmation → check-in → completion/review.

### Venue onboarding
Create organization → verify business/contact → create venue → add courts and surface/facilities → set hours, pricing and policies → submit for review → publish → manage bookings and settlement.

### Tournament lifecycle
Draft → configure event/rules/categories → publish registration → verify entries/payment → close entries → seed/draw → publish schedule → check-in → play/score → verify results → finalize standings → close financials/archive.

## 10. Marketplace model
- Multiple independent venue operators list bookable inventory.
- Platform can charge subscription, booking commission, service fee or combinations, configured transparently and versioned.
- Search ranking must be explainable and must not silently favor paid listings without disclosure.
- Venue owners control their inventory, hours and approved pricing within platform policy.
- Platform provides the marketplace-level user experience. Ownership of transaction orchestration and the dispute process depends on the merchant/settlement model (ADR-002, DR-13), which is not yet decided.
- Settlement timing, reserve/chargeback handling and legal merchant-of-record model require finance/legal/provider approval.

## 11. Non-functional objectives
Initial targets are proposed engineering objectives, not measured guarantees:
- Availability: 99.9% monthly for production core APIs after launch maturity.
- Booking write API: p95 under 500 ms excluding external payment-provider latency under normal load.
- Read/search API: p95 under 800 ms under agreed baseline load.
- No overlapping blocking reservations (BR-004 blocking states: `held`, `awaiting_payment`, `confirmed`, `checked_in`) or maintenance/blackout intervals for the same court and interval.
- Payment processing is idempotent and reconciled.
- RPO target 15 minutes; RTO target 4 hours, subject to infrastructure budget and validation.
- WCAG 2.2 AA target for key user journeys.
- Full traceability for privileged, financial and competition-result changes.
- Load targets to be finalized from expected venue count, concurrency and campaign peaks.

## 12. Success metrics
- Search-to-booking conversion.
- Booking completion and payment success rates.
- Court utilization by venue/daypart.
- Cancellation/no-show rate.
- Repeat booking and 30/90-day player retention.
- Organizer event setup time.
- Registration conversion and event completion rate.
- Score correction/dispute rate.
- Settlement/reconciliation variance.
- Support contact rate and resolution time.
- Platform uptime and incident recovery time.

## 13. Dependencies and decisions still required
- Payment provider(s), merchant model, settlement and refund contract.
- Identity verification/KYC provider and level by role.
- SMS/OTP, email, push and LINE providers.
- Map/geocoding provider and commercial terms.
- Official tournament rules and sanctioning requirements per event.
- Tax invoice/receipt scope and accounting integration.
- Hosting region, data residency, RPO/RTO budget and expected scale.
- Minor/guardian consent and safeguarding policy.
- Marketplace commission, cancellation, refund, no-show and dispute policies.

## 14. Release strategy
Release by vertical slices:
1. Foundation and internal admin.
2. Venue onboarding and inventory.
3. Player discovery and reliable booking.
4. Payments and reconciliation.
5. Tournament lifecycle and scoring.
6. Community, coaching and memberships.
7. AI-assisted operations and advanced analytics.

Sequencing notes:
- Booking confirmation requires verified payment (BR-004), so slice 3 uses the mock payment adapter and webhook simulation until slice 4 integrates a real provider (ADR-002). `REQUIREMENTS_MASTER.md` groups REQ-007 under Foundation for the ledger and adapter; real provider integration stays in slice 4.
- Release grouping in `REQUIREMENTS_MASTER.md` (e.g. REQ-008 and REQ-019 as P1) and these slices must be reconciled at requirements review; where they differ, the priority and decisions in the requirements index govern until reconciled.
- Native mobile delivery is out of scope (dropped 2026-12-14).

Each release must pass its own security, data migration, observability, acceptance and rollback gates.
