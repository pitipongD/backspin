# System Architecture

## 1. Architecture decision
Use a **modular monolith** for the first production releases. One deployable Go API and one worker process may share domain packages and PostgreSQL while preserving strict module boundaries. Split services only after measurable scaling, team ownership, security isolation or availability requirements justify the operational cost.

## 2. Logical context
```mermaid
flowchart TB
  Player[Player Web / Mobile]
  Owner[Venue Owner Portal]
  Organizer[Organizer Portal]
  Staff[Official / Staff App]
  Admin[Platform Admin]
  Edge[CDN / WAF / Load Balancer]
  API[Go Fiber API]
  Worker[Go Background Workers]
  PG[(PostgreSQL)]
  Redis[(Redis)]
  Store[(Object Storage)]
  Pay[Payment Provider]
  Msg[Email / SMS / Push / LINE]
  Maps[Maps / Geocoding]
  AI[LLM Provider / AI Gateway]
  Player --> Edge
  Owner --> Edge
  Organizer --> Edge
  Staff --> Edge
  Admin --> Edge
  Edge --> API
  API --> PG
  API --> Redis
  API --> Store
  API --> Pay
  API --> Maps
  API --> AI
  Pay -- webhooks --> Edge
  Worker --> PG
  Worker --> Redis
  Worker --> Pay
  Worker --> Msg
```
The API and the worker do not call each other. They communicate through the PostgreSQL transactional outbox and inbox (ADR-007). Payment provider webhooks arrive at the API through the edge and are persisted to the webhook inbox before processing (§7).

## 3. Application modules
- Identity & Access: accounts, sessions, MFA, scoped roles.
- Marketplace: organization, venue, court catalogue, search and ranking.
- Booking: availability, hold, reservation lifecycle, cancellation.
- Commerce: quotes, payment intents, webhook inbox, ledger, refunds, settlement.
- Player: profiles, privacy, skill provenance, relationships.
- Tournament: event configuration, entries, eligibility, draw, schedule, match, scoring, results.
- Club Services: membership, packages, coaching, lessons.
- Engagement: notifications, messages, reviews, moderation.
- Intelligence: reporting, analytics and AI tool gateway.
- Platform Ops: audit, support, disputes, configuration and observability.

Each module owns its domain model and application services. Avoid cross-module repository access. Use application interfaces and transactional orchestration for cross-domain use cases.

### Module mapping (proposal)
| Architecture module (§3) | Backend packages (§4) | Master Spec modules | Requirements |
|---|---|---|---|
| Identity & Access | `identity`, `organizations` (memberships) | M01 | 001 |
| Marketplace | `organizations`, `venues`, `courts`, `marketplace` | M02, M03 | 002, 003, 004 |
| Booking | `booking` | M04 | 005 |
| Commerce | `pricing`, `payments` | M05, M06 | 006, 007 |
| Player | `players` | M07, M08 | 008, 009 |
| Tournament | `tournaments`, `scheduling`, `scoring` | M09–M11 | 010–014 |
| Club Services | `memberships`, `coaching` | M12, M13 | 015, 016 |
| Engagement | `notifications` (reviews, moderation, community messaging have no package yet) | M14, M15 | 017, 018 |
| Intelligence | `analytics`, `ai` | M16, M17 | 019, 020 |
| Platform Ops | `audit`, `platform` | M18 | 021, 022, 024 |

Gaps: no package is named for reviews/disputes (REQ-018) or open matches/community (REQ-009); decide at scaffolding whether they live in `players`/`booking` or get their own packages. REQ-023 (mobile) is a client concern and has no backend package. This mapping is a proposal and must be confirmed with the requirements review.

## 4. Suggested repository structure
```text
TENNIS-ONE/
├── AGENTS.md
├── CLAUDE.md
├── docs/
├── frontend/                 # React + TypeScript web clients
├── mobile/                   # mobile client; framework ADR required
├── backend/
│   ├── cmd/api/
│   ├── cmd/worker/
│   ├── internal/
│   │   ├── identity/
│   │   ├── organizations/
│   │   ├── venues/
│   │   ├── courts/
│   │   ├── marketplace/
│   │   ├── booking/
│   │   ├── pricing/
│   │   ├── payments/
│   │   ├── players/
│   │   ├── tournaments/
│   │   ├── scheduling/
│   │   ├── scoring/
│   │   ├── memberships/
│   │   ├── coaching/
│   │   ├── notifications/
│   │   ├── analytics/
│   │   ├── ai/
│   │   ├── audit/
│   │   └── platform/
│   ├── migrations/
│   └── tests/
├── contracts/openapi/
├── infrastructure/
└── scripts/
```

## 5. Technology baseline
- Web: React, TypeScript strict mode, Vite, accessible component system, responsive CSS.
- Mobile: choose React Native/Expo or native clients through ADR; do not assume web React is automatically a native app.
- Backend: Go + Fiber; pin supported Go/Fiber versions and review Fiber v3 compatibility before adoption.
- Database: PostgreSQL; use migrations and `tstzrange`/exclusion constraints or equivalent transaction-safe design for court interval conflicts.
- Cache/coordination: Redis for cache and rate limits only; it holds no durable job state and is never the sole correctness guarantee (ADR-007, §6). PostgreSQL remains source of truth.
- Jobs: durable job/outbox pattern; retries with backoff, dead-letter visibility and idempotency.
- Realtime: WebSocket or SSE for availability, match updates and operational dashboards; clients must reconcile against API state.
- Storage: S3-compatible object storage with signed URLs, malware scanning and access controls.
- Observability: OpenTelemetry traces/metrics/log correlation; Prometheus/Grafana and centralized logs; alerting and error tracking.
- API: REST + OpenAPI 3.x; version public contracts and generate clients where practical.

## 6. Booking concurrency design
- Use half-open time intervals `[start,end)`.
- Store venue timezone and UTC start/end instants.
- Enforce overlap protection at the database boundary, not only with application pre-checks.
- A transaction inserts a hold only if no blocking interval exists for that court.
- Holds have `expires_at`; a worker expires them, but every write also checks expiry to avoid depending solely on the worker.
- Payment confirmation locks/validates the booking state and is idempotent.
- Use an exclusion constraint on court ID and time range for blocking states where the chosen schema permits it; otherwise use a proven serializable/locking strategy and concurrency tests. ADR-014 (Accepted 2026-11-30) adopts a single `court_occupancy` table as that mechanism, covering bookings, holds, blackouts, buffers and tournament court use; it supersedes a constraint on `bookings` alone.
- Never rely on Redis lock as the sole correctness guarantee.

## 7. Payment consistency
- Create payment intent with idempotency key.
- Store provider reference and expected amount/currency.
- Receive webhook into an inbox table (`payment_webhook_events`); verify signature on the raw body and provider event identity; acknowledge only after the inbox row is durably stored (API contract standards).
- Process the stored event asynchronously, in one database transaction per event: deduplicate event, validate amount/currency/reference, update payment state, post ledger entry, emit outbox event.
- Reconcile asynchronously against provider settlement.
- Browser redirect is informational only.
- Refund and payout are separate state machines with approval and audit.

## 8. Tournament engine boundaries
Separate:
1. Event/rule profile.
2. Registration and eligibility.
3. Entry freeze and seeding.
4. Draw generation.
5. Schedule optimization.
6. Match scoring and result adjudication.
7. Standings/ranking calculation.

Store rule-profile version, algorithm version, inputs and random seed for reproducibility. The scheduler must report infeasibility instead of silently violating constraints. Official event profiles require human validation against current governing regulations.

## 9. Data architecture
- UUID primary keys.
- Tenant = organization (ADR-013, Accepted 2026-11-30): `organization_id` (NOT NULL, composite foreign keys to the parent) on every tenant-owned table; service-layer authorization is the primary control and PostgreSQL row-level security is required defense in depth.
- `created_at`, `updated_at`; soft deletion only where lifecycle/legal policy supports it.
- UTC timestamps (`timestamptz`).
- Money as integer minor units and ISO currency.
- Immutable financial ledger and published-result revision history.
- Transactional outbox/inbox for reliable events.
- PII separated/logically classified; encrypt sensitive fields where warranted.
- Read models/materialized views only where justified and rebuildable.

## 10. API conventions
- Base path `/api/v1`.
- JSON, UTF-8; consistent error envelope with machine code, safe message, field errors and correlation ID.
- Cursor pagination for large/volatile collections.
- Idempotency keys for booking holds, checkout, payment/refund and registration writes.
- Optimistic concurrency (`version`/ETag) for editable resources.
- Rate limiting per identity/IP/tenant and endpoint risk.
- Never expose internal stack traces or provider secrets.

## 11. Environments and deployment
- Local, CI, staging, production are isolated.
- Secrets injected via secret manager/environment; never committed.
- Containerized API/worker; managed PostgreSQL/Redis where feasible.
- TLS end-to-end, WAF, backups, restore drills, rolling deployment and rollback plan.
- Hosting region and data residency are an explicit decision; confirm applicable obligations before selecting.
- If Windows Server hosting is required later, validate container/runtime and operational support separately; Linux containers are the default recommendation for Go services unless constraints dictate otherwise.

## 11a. Open design points and gaps (found in the architecture review)
None of these is decided; each needs a decision or an ADR before the affected code is written.
- **Tooling named without an ADR:** Vite, Prometheus/Grafana, WebSocket/SSE for realtime (live-feed mechanism is DR-39), S3-compatible object storage with malware scanning. Cover them in ADR-015 or separate ADRs; `CLAUDE.md` requires asking before introducing them.
- **Cross-tenant writes under RLS:** the scheduler's `tournament_block` rows carry the venue owner's `organization_id`, so the organizer's `app.org_ids` would not satisfy the RLS policy. A policy or controlled write path based on `tournament_court_grants` is needed (ADR-013 open point).
- **Late payment after hold expiry:** a mechanism to re-validate and confirm when the slot is still free (DR-09) is not specified in ADR-014 (open point).
- **Outbox ordering and wake-up:** per-aggregate ordering needs more than `SKIP LOCKED`, and `LISTEN/NOTIFY` needs session-level connections, which conflicts with a transaction-mode pooler (ADR-007 and ADR-015 open points).
- **Identity data model:** the session and credential tables in `DATABASE_DESIGN.md` assume custom authentication until DR-04 / ADR-004 is decided.
- **Sections not yet written:** security architecture (authentication flow, secrets and key management, encryption), deployment and disaster-recovery design tied to the RPO/RTO target (DR-22), capacity and load model, search freshness design (REQ-004, DR-19), AI gateway design (REQ-020, DR-47), feature-flag and configuration service (REQ-022).
- **API contract:** no OpenAPI draft exists yet (`contracts/openapi` has only a README); the webhook path and an error-code catalogue are not specified.

## 12. Architecture decision records required
The canonical register is `docs/ADR/ADR-0002-OPEN-DECISIONS.md`; do not define ADR IDs here. Decisions this architecture depends on: ADR-002 payments/merchant model, ADR-003 mobile, ADR-004 identity/OTP/sessions, ADR-005 hosting/data region, ADR-006 maps, ADR-007 job queue, ADR-008 tournament rule profiles, ADR-009 rating, ADR-012 search/geospatial, ADR-013 tenant isolation/RLS, ADR-014 court occupancy/booking concurrency, ADR-015 toolchain/CI/runtime versions.
