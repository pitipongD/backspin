# TENNIS ONE — Enterprise Project Documentation

**Product:** All-in-One Tennis Ecosystem  
**Release baseline:** Foundation v1.0  
**Market:** Thailand first  
**Business:** Multi-vendor court-booking marketplace  
**Clients:** Responsive web + mobile applications  
**Stack:** React + TypeScript / Go + Fiber / PostgreSQL / Redis

## Purpose
This repository is the product and engineering documentation baseline for Claude Code and OpenAI Codex. Only the Foundation scope and ADR-0001 are approved; detailed requirements are `Draft` until individually approved (see status vocabulary in `AGENTS.md`), and open decisions are tracked in `docs/ADR/ADR-0002-OPEN-DECISIONS.md`. It describes the target product, business rules, architecture, UX, quality gates and AI-agent operating rules. It is not permission to implement every module in one pass.

## Start here
1. `AGENTS.md` — mandatory cross-agent instructions.
2. `CLAUDE.md` — Claude Code entry point.
3. `docs/ENTERPRISE_MASTER_SPECIFICATION.md` — product scope and outcomes.
4. `docs/REQUIREMENTS/REQUIREMENTS_MASTER.md` — requirements index.
5. `docs/BUSINESS_RULES.md` — authoritative business invariants.
6. `docs/ARCHITECTURE/SYSTEM_ARCHITECTURE.md` — technical architecture.
7. `docs/UX_UI/UX_UI_SPECIFICATION.md` — UX and design-system rules.
8. `docs/AI_AGENT_DEVELOPMENT_GUIDE.md` — AI-assisted delivery workflow.
9. `docs/ADR/ADR-0002-OPEN-DECISIONS.md` and `docs/OPERATIONS/DECISION_REGISTER.md` — open decisions and what they block.
10. `docs/SECURITY/` — security baseline, `AUTHORIZATION_MATRIX.md`, `THREAT_MODEL.md`, `DATA_CLASSIFICATION.md` (drafts).
11. `docs/ARCHITECTURE/DATABASE_DESIGN.md` — logical data model (Draft v2).
12. `docs/QA/TRACEABILITY_MATRIX.md` — business rule → requirement → acceptance criterion → test mapping.

## Product decisions
- Thailand is the initial market; use `Asia/Bangkok` as the default display timezone, while storing timestamps in UTC.
- THB is the initial settlement/display currency. Design monetary values to support future currencies.
- Marketplace supports multiple independent court operators and locations.
- Web is the first-class responsive client. Mobile apps share API contracts and design tokens; the implementation technology for native apps is an ADR to be approved before mobile coding.
- Tournament engine is a first-class domain and supports configurable competition formats. Official/federation-sanctioned events require event-specific rule profiles and organizer verification.
- Begin as a modular monolith. Do not split into microservices without measured operational or scaling justification.
- Payments are provider-abstracted. PromptPay/Thai QR availability depends on a contracted licensed payment provider and reconciliation/webhook capability; do not assume direct access to bank rails.

## Repository layout
```text
TENNIS-ONE/
├── AGENTS.md
├── CLAUDE.md
├── README.md
├── docs/
│   ├── ENTERPRISE_MASTER_SPECIFICATION.md
│   ├── BUSINESS_RULES.md
│   ├── AI_AGENT_DEVELOPMENT_GUIDE.md
│   ├── REQUIREMENTS/
│   ├── ARCHITECTURE/
│   ├── UX_UI/
│   ├── API/
│   ├── SECURITY/
│   ├── QA/
│   ├── OPERATIONS/
│   └── ADR/
├── frontend/
├── mobile/
├── backend/
├── contracts/
├── infrastructure/
└── scripts/
```

## Definition of ready
A requirement is ready only when its user/value statement, actors, preconditions, main flow, alternate/error flows, data ownership, permissions, business rules, acceptance criteria, telemetry and test approach are specified.

## Definition of done
See `docs/QA/TEST_STRATEGY.md`. Passing compilation alone is not done.
