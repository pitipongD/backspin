# Requirements Master Index

Priority: **P0** launch blocker; **P1** core release; **P2** growth; **P3** advanced.
Status at foundation: `Draft` for product-owner review. Approval of Foundation does not imply every detailed requirement is accepted. Status vocabulary: `Draft` → `In review` → `Approved` → `Superseded`. A requirement becomes `Approved` only when it meets the Definition of Ready in `README.md` and a named approver records the approval. Currently all T1-REQ-001–024 are `Draft`. All 24 requirements (P0, P1 and P2) have been rewritten with domain-specific content (Draft v2; new acceptance criteria T1-AC-075 to 220; open decisions listed per file). None is approved. The tournament requirements (010–014) contain no tournament rules: they depend on approved, versioned rule profiles (ADR-008, open). New acceptance-criteria IDs continue from T1-AC-220.

| ID | Domain | Priority | Primary outcome |
|---|---|---:|---|
| T1-REQ-001 | Identity & Access | P0 | Secure accounts, roles, scoped permissions |
| T1-REQ-002 | Organization & Venue | P0 | Onboard marketplace suppliers |
| T1-REQ-003 | Court Inventory | P0 | Maintain accurate bookable courts |
| T1-REQ-004 | Discovery & Search | P0 | Find suitable venues and courts |
| T1-REQ-005 | Availability & Booking | P0 | Prevent overlap and confirm bookings |
| T1-REQ-006 | Pricing & Policy | P0 | Quote transparent price and policy |
| T1-REQ-007 | Payments & Ledger | P0 | Verify, reconcile and refund transactions |
| T1-REQ-008 | Player Profile | P1 | Manage player identity and preferences |
| T1-REQ-009 | Open Match & Community | P2 | Find partners and organize casual play |
| T1-REQ-010 | Tournament Setup | P1 | Configure and publish events |
| T1-REQ-011 | Registration & Eligibility | P1 | Accept valid entries and manage capacity |
| T1-REQ-012 | Draw & Seeding | P1 | Generate auditable competition draws |
| T1-REQ-013 | Scheduling & Court Allocation | P1 | Produce feasible match schedules |
| T1-REQ-014 | Scoring & Results | P1 | Record valid scores and results |
| T1-REQ-015 | Membership & Packages | P2 | Sell and administer club benefits |
| T1-REQ-016 | Coaching & Lessons | P2 | Book coaches and lessons |
| T1-REQ-017 | Notifications | P0 | Communicate transactional events |
| T1-REQ-018 | Reviews & Disputes | P2 | Build trust and resolve complaints |
| T1-REQ-019 | Analytics & Reporting | P1 | Operate venue and marketplace |
| T1-REQ-020 | AI Agent | P2 | Assist with controlled operations |
| T1-REQ-021 | Audit & Compliance | P0 | Trace sensitive actions and protect data |
| T1-REQ-022 | Platform Administration | P0 | Operate marketplace safely |
| T1-REQ-023 | Mobile Experience | P1 | Deliver mobile-first player workflows on responsive web (native app dropped 2026-12-14) |
| T1-REQ-024 | Reliability & Observability | P0 | Operate production service |

## Standard requirement template
Every requirement file must include: purpose, actors, scope, preconditions, main flow, alternate/error flows, data entities, permissions, business rules, API/events, acceptance criteria, test cases, telemetry, dependencies, open decisions.

## Release grouping
- Foundation: 001–007, 017, 021, 022, 024.
- Marketplace core: 002–006, 008, 023.
- Competition core: 010–014.
- Growth: 009, 015, 016, 018, 019, 020.

See individual `T1-REQ-*.md` files for detailed acceptance criteria.
