# Phase 0 — Discovery and Readiness Backlog

## Goal
Turn the foundation baseline into implementation-ready, approved requirements and resolve decisions that materially affect architecture or legal/payment operations.

## How to read this backlog
Owner and target date are **unassigned for every item**: a named person and date must be entered by the product owner (item 17 is itself an exit criterion). "Status" records only what exists in the repository; nothing here is complete until an approver is recorded in a change record (`docs/OPERATIONS/CHANGE_RECORDS/`). Decisions are tracked in `docs/OPERATIONS/DECISION_REGISTER.md` (56 decisions, DR-01 to DR-56) and ADR IDs follow `docs/ADR/ADR-0002-OPEN-DECISIONS.md`.

## Work items
| # | Item | Related decisions | Owner | Target date | Status (from the repository) | Depends on |
|---|---|---|---|---|---|---|
| 1 | Product owner workshop: validate roles, business model, commission and marketplace operating model | DR-16, DR-20, DR-25, DR-08, DR-07, DR-09, DR-17, DR-10 | unassigned | — | Pack drafted (`PRODUCT_WORKSHOP_PACK.md`) covering booking, pricing and cancellation policy only; business-model and commission material not drafted; session not held | — |
| 2 | Venue interviews: booking policies, operating hours, pricing, maintenance, walk-in and staff workflows | DR-10, DR-25, DR-17 | unassigned | — | Interview guide drafted; not held | — |
| 3 | Player interviews: search, booking, split payment, cancellation, partner matching and tournament discovery | DR-10, DR-17 | unassigned | — | Interview guide drafted; not held | — |
| 4 | Organizer/official interviews: formats, draw policies, scheduling, scoring, dispute and weather workflows | DR-32, DR-35–DR-39 | unassigned | — | Not started; no preparation material | — |
| 5 | Payment discovery: provider capabilities, PromptPay/Thai QR, card, refund, split settlement, webhook, chargeback and payout | DR-13, DR-14, DR-16 | unassigned | — | Not started | — |
| 6 | Legal/privacy review: PDPA, minors, consumer terms, tax, marketplace/merchant model | DR-13, DR-14, DR-15, DR-21, DR-34 | unassigned | — | Not started | — |
| 7 | UX research: task flows and prototype usability | DR-48–DR-50 | unassigned | — | Not started; screen inventory and UX specification drafted, no prototype or design tokens | 1–3 |
| 8 | Data model review: tenant boundaries, booking overlap, payment ledger, tournament data | DR-01, DR-02 | unassigned | — | Logical model Draft v2 and P0 ERD drafted; schema review checklist in `DATABASE_DESIGN.md` §14; review not held | — |
| 9 | Architecture ADRs | ADR-002 to ADR-006, ADR-008 to ADR-012, ADR-015 | unassigned | — | ADR-007, 013, 014 Accepted 2026-11-30; all others Open | 5, 6 for ADR-002, 005 |
| 10 | Quality plan: load model, SLO, backup/restore, security test and acceptance ownership | DR-22, DR-52 | unassigned | — | `TEST_STRATEGY.md` expanded with suites and release gates; load model, SLO values and acceptance owners not set | DR-22 |
| 11 | Rewrite P0 requirements (001, 002, 003, 005, 006, 017, 021, 022, then 007, 004) with domain-specific actors, data, permissions, API/events and thresholds; add acceptance criteria and a BR→REQ→AC→test traceability matrix | all P0 ODs | unassigned | — | All 24 requirements are Draft v2 with 220 acceptance criteria; traceability matrix re-verified for AC coverage, 104 ACs not yet mapped to a BR row; no requirement approved | 1, 12 |
| 12 | Decide and document: late payment after hold expiry, quote validity vs re-acceptance (BR-005 vs T1-AC-022), maintenance-vs-confirmed-booking resolution, hold TTL vs provider payment window, fee rounding rule | DR-07, DR-08, DR-09, DR-17, DR-25 | unassigned | — | DR-08, 09, 10 decided, DR-07 (per line) and DR-25 (approach) partly, in a chat session on 2026-11-30 with the product owner only; DR-17 not yet | 1 |
| 13 | Register of `CONFIGURABLE` values (owner, initial value) referenced by `BUSINESS_RULES.md` | DR-08, DR-16, DR-17, DR-21, DR-25, DR-38, DR-40, DR-43 | unassigned | — | Values listed in `BUSINESS_RULES.md`; owners and initial values missing | 12 |
| 14 | Security artefacts: authorization matrix, threat model, data classification, retention schedule | DR-11, DR-21, DR-24, DR-51 | unassigned | — | Authorization matrix approved as working baseline; threat model and data classification Draft; retention schedule not started (needs DR-21); candidate threats T-38 to T-42 unrated | 6 |
| 15 | Add missing logical entities and an ERD; draft initial OpenAPI | DR-04, DR-13 | unassigned | — | Logical model and P0 ERD drafted; OpenAPI not started | 8, 9 |
| 16 | Work through `docs/OPERATIONS/DECISION_REGISTER.md` | all | unassigned | — | Register has 56 decisions; 7 decided 2026-11-30 (DR-01, 02, 05, 06, 11, 12, 28), approver names still to be recorded | — |
| 17 | Assign named owners and target dates to every item above and to each ADR | — | unassigned | — | Not started | — |
| 18 | Notification provider discovery: email, SMS/OTP, push, LINE | DR-18, DR-04, DR-15 | unassigned | — | Not started (added by the operations review; was in Master Spec §13 but not in this backlog) | 6 |
| 19 | Verification and KYC discovery for organizations and organizers | DR-23 | unassigned | — | Not started (added by the operations review) | 6 |
| 20 | Security governance: security owner, ASVS level, penetration-test cadence, incident response and breach-notification process | DR-51 | unassigned | — | Not started; open items listed in `SECURITY_AND_PRIVACY.md` | 6 |
| 21 | Engineering governance: toolchain, CI platform, test tooling, coverage expectations, acceptance owners | DR-03, DR-52 | unassigned | — | Not started | — |

## Exit criteria
- P0 requirements reviewed and approved.
- Business Rules values requiring configuration have owners and initial values.
- Payment provider and merchant/settlement model selected or a documented launch constraint accepted.
- Hosting decisions recorded (mobile framework dropped 2026-12-14).
- UX prototypes tested with representative users (a test plan with participants per role and pass criteria is written before testing).
- ERD and API contracts reviewed.
- Test environments and CI approach agreed (ADR-015 accepted; environments and test-data rules in `TEST_STRATEGY.md` reviewed and a named owner for each).
- Delivery roadmap and release acceptance owners assigned (no roadmap document exists yet; Phase 1 backlog is `PHASE_1_BACKLOG.md`, later slices follow Master Spec §14).
- Every decision recorded as decided has a change record naming the approver.
