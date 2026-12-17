# ADR-0002: Open Architecture Decisions (register)

**Numbering rule (canonical):** `ADR-NNN` IDs below are the only valid decision IDs project-wide. ADR-001 is `ADR-0001-FOUNDATION-STACK.md`. Other documents must reference these IDs and must not define their own. When a decision is made, create `ADR-00NN-<TITLE>.md` for it, set Status here, and keep the ID.

These decisions block implementation of the relevant integration, not documentation or isolated prototypes.

Status values: `Open` · `In review` · `Accepted` · `Superseded`.

| ID | Decision | Options to evaluate | Owner (role) | Status | Blocks |
|---|---|---|---|---|---|
| ADR-002 | Payment provider/merchant model | Thai provider(s), marketplace split settlement, merchant of record | Product + Finance + Legal | Open | Real payments, ledger/settlement design, REQ-007 |
| ADR-003 | Mobile framework | React Native/Expo vs native | Product + Engineering | Dropped 2026-12-14 (no native app) | Nothing; REQ-023 app ACs removed |
| ADR-004 | Identity/OTP | Managed identity vs custom auth; SMS providers; session/refresh strategy | Security + Engineering | Open | `/auth/*` endpoints, REQ-001 |
| ADR-005 | Hosting/data region | Thai/ASEAN cloud region; managed services | DevOps + Legal | Open | Staging/production, RPO/RTO validation |
| ADR-006 | Maps | Google Maps/Mapbox/other | Product | Open | Map search UI |
| ADR-007 | Job queue | PostgreSQL outbox + worker, Redis queue, managed queue | Architecture | Accepted 2026-11-30 (ADR-0007) | Notifications (REQ-017), hold expiry worker |
| ADR-008 | Tournament rule profiles | ITF baseline, event-specific rules, national association requirements | Tournament Product Owner | Open | REQ-010–014 |
| ADR-009 | Rating model | Platform rating vs external licensed rating | Product + Legal | Open | Rating display, REQ-008 |
| ADR-010 | Tax/accounting | Receipt/tax invoice workflow and integrations | Finance + Legal | Open | Itemised quote tax lines (BR-005), receipts |
| ADR-011 | Minor participation | Age thresholds, guardian consent, safeguarding | Legal + Product | Open | All junior features |
| ADR-012 | Search/geospatial | PostgreSQL PostGIS vs external search engine | Architecture | Open | REQ-004 availability-aware search |
| ADR-013 | Tenant isolation / RLS | Service-layer checks only vs PostgreSQL RLS as defense in depth; `organization_id` denormalisation; cross-tenant event/court use | Architecture + Security | Accepted 2026-11-30 (ADR-0013) | Physical schema, every tenant-owned table |
| ADR-014 | Court occupancy / booking concurrency model | Single occupancy table with exclusion constraint vs trigger-assisted constraints; how holds, bookings, blackouts, buffers and tournament court use share one blocking mechanism; hold-expiry handling | Architecture | Accepted 2026-11-30 (ADR-0014) | Booking schema, REQ-005, REQ-003 |
| ADR-015 | Toolchain, CI and runtime versions | Go/Fiber (v2 vs v3), Node LTS and package manager, PostgreSQL/Redis majors, CI platform (GitLab CI or other), container baseline | Engineering + DevOps | In review (draft `ADR-0015-TOOLCHAIN-CI-RUNTIME.md`, 2026-11-30) | Phase 1 repo scaffolding |

## Notes
- File naming: this file (`ADR-0002-OPEN-DECISIONS.md`) is the register, not the decision ADR-002 (payment provider/merchant model). When ADR-002 is decided, name its file so it cannot be confused with this one (for example `ADR-0002-PAYMENT-MERCHANT-MODEL.md` after renaming this register).
- `docs/ARCHITECTURE/SYSTEM_ARCHITECTURE.md` §12 previously used a different numbering; it now points here.
- Owners are roles; named individuals must be assigned in the Phase 0 plan.
- ADR-013 to ADR-015 were added after the documentation readiness audit (see `docs/OPERATIONS/PHASE_0_BACKLOG.md`).
