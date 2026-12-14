# Decision Register — Phase 0

Consolidates every open decision (OD-n) from the Draft v2 P0 requirements (T1-REQ-001–007, 017, 021, 022, 024) and, in the "Tier P1" and "Tier P2" sections, the P1 requirements (008, 010–014, 019, 023) and P2 requirements (009, 015, 016, 018, 020) and the ADR register (`docs/ADR/ADR-0002-OPEN-DECISIONS.md`) into one list of decisions a human must make. Status of every row is **Open**, except DR-01, DR-02, DR-05, DR-06, DR-11, DR-12 and DR-28, which were **Decided 2026-11-30** by the product owner (accepting the recommendations as drafted): ADR-013 `ADR-0013-TENANT-ISOLATION-RLS.md`, ADR-014 `ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`, ADR-007 `ADR-0007-JOB-QUEUE-OUTBOX.md`, the BR-004 state list, the authorization matrix baseline, the venue status set and the price-rule precedence/schema rule. The approver's name is to be recorded in a change record (`docs/OPERATIONS/CHANGE_RECORDS/`) for each decided row; none has been written yet. DR-48 to DR-50 (UX) and DR-51 to DR-56 (governance and review follow-ups) were added after the P0/P1/P2 consolidation; all are Open. A "Recommendation" is a drafting suggestion for the decider, not an approved decision; "—" means no recommendation without business, legal or vendor input.

**Booking-policy session (2026-11-30, chat, product owner only, no venue or finance input):** DR-08, DR-09 and DR-10 are decided; DR-07 is partly decided (per-line rounding; mode and remainder owner deferred to finance); DR-25 has its approach decided but no values. Details are in `WORKSHOP_DR-07-08-09-10-25.md` §10 and the draft change records. DR-10's outcome differs from the recommendation below.

**How decisions are recorded:** when decided, write a change record with a named approver (`docs/OPERATIONS/CHANGE_RECORDS/TEMPLATE.md`) and write an ADR (`docs/ADR/ADR-00NN-*.md`) for architecture/vendor choices, or update the affected `BUSINESS_RULES.md` section and requirement for policy choices, then mark the row `Decided` here with date and approver. Source references use `REQ-nnn/OD-n`.

**Tiers:** **A** blocks the Phase 1 foundation slice (any code beyond scaffolding); **B** blocks integration, staging or production use; **C** configuration or detail that can be set after A/B but needs an owner and an initial value before release (Phase 0 exit criterion). **D** is not P0 and is deferred until its feature starts.  
**Legal flag (⚖):** needs qualified Thai legal/finance review; engineering must not decide it.

## Tier A — blocks foundation slice

| ID | Decision | Sources | Owner (role) | Recommendation |
|---|---|---|---|---|
| DR-01 ✔ Decided 2026-11-30 | Tenant isolation: service-layer checks only, or PostgreSQL RLS as defense in depth; denormalise `organization_id`; cross-tenant event use of venue courts | ADR-013; REQ-001 | Architecture + Security | Service-layer authorization plus RLS as defense in depth, `organization_id` on tenant-owned tables; define explicit cross-tenant grant for organizer use of another organization's courts |
| DR-02 ✔ Decided 2026-11-30 | Court occupancy model: one structure that blocks bookings, holds, blackouts, buffers and tournament court use; hold-expiry handling | ADR-014; REQ-003, REQ-005 | Architecture | One occupancy table with an exclusion constraint on `(court_id, tstzrange [))`; expired holds are cleared in the same transaction as any new hold insert; buffers widen the stored range |
| DR-03 | Toolchain and CI: Go/Fiber (v2 vs v3), Node LTS and package manager, PostgreSQL/Redis majors, CI platform, container baseline | ADR-015 | Engineering + DevOps | Pin after checking official compatibility; Linux containers; no version chosen until that check is done. Also cover tooling the architecture names without an ADR (Vite, Prometheus/Grafana, WebSocket/SSE, object storage) and the connection pooler (see DR-54) |
| DR-04 | Identity: managed vs custom auth; primary identifier (email, phone, both); session/refresh model; token lifetime and permission propagation bound | ADR-004; REQ-001/OD-1,2,5 | Security + Engineering | **Decided in part 2026-12-24** (owner's answers, `CHANGE_RECORDS/2026-12-24-dr-04-identity-decision.md`): built into the monolith, email and phone both, opaque session with rotating refresh, local stand-in channel, PBKDF2. Open: MFA factor, DR-29 values, providers, security sign-off |
| DR-05 ✔ Decided 2026-11-30 | Booking state machine final list and transitions; single status source for holds vs bookings | REQ-005/OD-1,5; BR-004 | Product + Architecture | Adopt the BR-004 list; blocking states `held`, `awaiting_payment`, `confirmed`, `checked_in`; one status owner (booking), hold is its expiry attribute |
| DR-06 ✔ Decided 2026-11-30 | Job queue and outbox | ADR-007 | Architecture | PostgreSQL transactional outbox plus worker for launch (matches the architecture doc); revisit on measured need |
| DR-07 ◐ Partly decided 2026-11-30 | Money rounding mode and who absorbs remainders | REQ-006/OD-2; REQ-007/OD-8 | Finance + Product ⚖ | Round per line in satang with a documented, deterministic rule; finance chooses the remainder owner |
| DR-08 ✔ Decided 2026-11-30 | Quote validity vs re-acceptance (BR-005 vs T1-AC-022) and quote TTL | REQ-006/OD-1 | Product | Honour an unexpired quote as issued; expired or changed input requires a new quote with explicit acceptance |
| DR-09 ✔ Decided 2026-11-30 | Payment received after hold expiry | REQ-005/OD-2; T1-AC-092, T1-AC-137 | Product + Finance | Re-validate; confirm only if the slot is still free, otherwise refund via the approved refund path |
| DR-10 ✔ Decided 2026-11-30 | Booking variants in launch scope: recurring, split payment, court waitlist, walk-in/cash/pay-later/comped | REQ-005/OD-4 | Product | Defer all to post-launch unless a venue interview shows a launch blocker; schema must not preclude them |
| DR-11 ✔ Decided 2026-11-30 | Authorization model: platform role catalogue and permissions matrix; which roles are "privileged" (MFA); dual control for super-admin grants; one login with multiple role contexts | REQ-001/OD-4,6,7; REQ-022/OD-1 | Security + Product | Produce the role × resource × action matrix as a Phase 0 artefact before schema (draft: `docs/SECURITY/AUTHORIZATION_MATRIX.md`, awaiting approval) |
| DR-12 ✔ Decided 2026-11-30 | Venue status set, transitions and which edits trigger re-review | REQ-002/OD-1,3 | Product | Statuses as drafted in REQ-002 §5; re-review on legal name, address, timezone, ownership changes |

## Tier B — blocks integration, staging or production

| ID | Decision | Sources | Owner (role) | Recommendation |
|---|---|---|---|---|
| DR-13 ⚖ | Payment provider, merchant model, who holds marketplace funds, settlement timing/reserves, payout method and beneficiary verification, chargeback liability | ADR-002; REQ-007/OD-2,3,5 | Product + Finance + Legal | — Build against the mock adapter until decided; do not assume PromptPay/Thai QR availability |
| DR-14 ⚖ | Tax and receipts: VAT treatment in quotes, tax invoice/receipt flow, accounting integration | ADR-010; REQ-006/OD-5; REQ-007/OD-6 | Finance + Legal | — |
| DR-15 ⚖ | Hosting and data region, cross-border transfer limits for providers, observability hosting | ADR-005; REQ-021/OD-7; REQ-024/OD-6 | DevOps + Legal | — Choose with confirmed support for PITR and the RPO/RTO in DR-22 |
| DR-16 | Refund and payout approval thresholds, dual control, commission change approval, who approves support elevation (and maximum duration), who may suspend organizations vs users | REQ-007/OD-4; REQ-022/OD-2,3,4 | Finance + Security + Operations | — (needs expected volumes and risk appetite) |
| DR-17 | Venue-initiated cancellation, maintenance conflicts, venue suspension and weather policy: notice, compensation, refund path, platform limits on venue-configured tiers | REQ-003/OD-1,2; REQ-002/OD-4; REQ-006/OD-6,7; BR-007 | Product + Legal ⚖ | Venue-initiated cancellations default to full refund with player notice; exact notice and compensation to be set by product |
| DR-18 | Notification channels and providers (email, push, LINE, SMS), retry/backoff/dead-letter, quiet hours, in-app inbox scope | REQ-017/OD-1,2,4,5; ADR-004 | Product + Engineering + Legal ⚖ | Start with the channels needed for booking and OTP; add the rest by priority |
| DR-19 | Search and maps: PostGIS vs external engine, map provider vs district fallback, freshness bound, max availability date range | ADR-006, ADR-012; REQ-004/OD-1,2,3,6 | Architecture + Product | PostGIS first if venue count and filter cost allow; confirm with a load estimate |
| DR-20 | Ranking inputs, weights, disclosure wording, and whether sponsored placement exists at launch | REQ-004/OD-4,5; BR-018 | Product + Legal | Launch without sponsored placement unless commercially required |
| DR-21 ⚖ | Privacy programme: data protection owner and DSR SLA, supported request types and timelines, pseudonymisation vs crypto-shredding, retention per data class (including financial, notifications, search logs, webhooks, minors), consent text and categories | REQ-021/OD-1,2,3,6; REQ-017/OD-3,6; REQ-004/OD-7; REQ-007/OD-7 | Legal + Product + Security | — Counsel review before any real personal data is processed |
| DR-22 | Reliability targets and operations: final RPO/RTO, alert thresholds and error budgets, load model inputs, on-call and severity, telemetry retention | REQ-024/OD-1–5 | DevOps + Product | Keep 15 min / 4 h as working targets; set alerts after a baseline load test |
| DR-23 ⚖ | Verification and KYC: required documents/levels for organizations, organizer criteria for official events | REQ-002/OD-2; REQ-022/OD-5 | Legal + Operations | — |
| DR-24 | Audit integrity and visibility: hash chaining or external immutable storage, tenant-visible audit scope, admin access network restrictions | REQ-021/OD-4,5; REQ-022/OD-6 | Security | Database permissions plus backup-level protection first; add hash chaining if security review requires |

## Tier C — configuration and detail (owner and initial value needed before release)

| ID | Decision | Sources | Owner (role) |
|---|---|---|---|
| DR-25 ◐ Approach decided 2026-11-30 | Operational parameters: hold TTL (must exceed provider payment window), check-in window, booking horizon, slot increments, buffers, reschedule limits | REQ-005/OD-3,6 | Product + Venue operations |
| DR-26 | Time and hours rules: timezone change once bookings exist, multiple timezones per organization, overnight operating windows | REQ-002/OD-5,6; REQ-003/OD-3 | Product |
| DR-27 | Catalogue values and shared courts: surface, lighting, facilities; whether courts are ever combined | REQ-003/OD-4,5 | Product |
| DR-28 ✔ Decided 2026-11-30 | Price rule precedence and typed schema for price-rule and policy JSON | REQ-006/OD-3,4 | Architecture + Product |
| DR-29 | Rate-limit/lockout thresholds, OTP length/expiry | REQ-001/OD-3 | Security |
| DR-30 | Final payment/refund state lists | REQ-007/OD-1 | Architecture + Finance |

## Tier D — deferred (not P0; decide before the feature starts)

| ID | Decision | Source | Blocks |
|---|---|---|---|
| DR-31 | Mobile framework | ADR-003 | Any mobile code; REQ-023 |
| DR-32 | Tournament rule profiles | ADR-008 | REQ-010–014 |
| DR-33 | Rating model | ADR-009 | Rating display; REQ-008 |
| DR-34 | Minor participation: age thresholds, guardian consent, safeguarding | ADR-011 | All junior features |

## Tier P1 — decisions raised by the P1 requirement rewrite (Draft v2: 008, 010–014, 019, 023)

Most depend on ADR-008 (tournament rule profiles, DR-32) and ADR-003 (mobile, DR-31). They are not needed for the foundation slice.

| ID | Decision | Sources | Owner (role) |
|---|---|---|---|
| DR-35 | Tournament engine scope for first release: rule profiles available, formats supported, scoring profiles, seeding/bye policies, PRNG algorithm and version pinning | REQ-010/OD-1; REQ-012/OD-1,2,3; REQ-014/OD-1; ADR-008 | Tournament Product Owner + Architecture |
| DR-36 | Event governance: state list, post-freeze amendment approval, post-publication re-draw and result-correction approval, dispute window and adjudication, official-event organizer verification | REQ-010/OD-2,4,5; REQ-012/OD-5; REQ-014/OD-3,4; REQ-022/OD-5 | Tournament Product Owner + Operations ⚠ |
| DR-37 | Registration policy: eligibility inputs and verification, waitlist defaults and promotion window, invitation expiry and capacity hold, refund/substitution rules by withdrawal timing, team events beyond doubles, rating use in eligibility | REQ-011/OD-1–6; ADR-009 | Tournament Product Owner |
| DR-38 | Scheduling approach and constraints: solver approach (spike), soft preferences, player/official availability model, weather policy parameters, court-use charges between organizer and venue, multi-venue events | REQ-013/OD-1–6; REQ-010/OD-3 | Architecture + Tournament Product Owner |
| DR-39 | Live scoring: one active scorer vs arbitration, live-feed mechanism, standings/tie-break ownership | REQ-014/OD-2,5,6 | Architecture + Tournament Product Owner |
| DR-40 | Player profile policy: default visibility, rating model at launch (ADR-009), date of birth collection and age verification, friends model, profile retention | REQ-008/OD-1–5; ADR-009, ADR-011 | Product + Legal ⚖ |
| DR-41 | Analytics: metric catalogue and definitions, freshness targets, small-count suppression, export formats/retention, separate analytics store | REQ-019/OD-1–5 | Product + Architecture |
| DR-42 | Mobile delivery: framework (ADR-003), minimum OS/browser versions, store accounts and release ownership, device-integrity policy, staff tools placement | REQ-023/OD-1–5 | Product + Engineering |

## Tier P2 — decisions raised by the P2 requirement rewrite (Draft v2: 009, 015, 016, 018, 020)

Not needed for the foundation slice or for the first booking release.

| ID | Decision | Sources | Owner (role) |
|---|---|---|---|
| DR-43 | Community scope: messaging at launch and retention, request expiry, level criteria when rating unknown, moderation policy and staffing | REQ-009/OD-1,2,3,5 | Product + Operations |
| DR-44 | Membership model: recurring billing support, grace and failed-renewal states, cancellation/refund effect, platform-funded discounts, tax and revenue recognition ⚖ | REQ-015/OD-1–5; ADR-002, ADR-010 | Product + Finance + Legal |
| DR-45 | Coaching model: coach relationship (employee, contractor, platform payee), verification levels and claims, group lesson rules, cancellation penalties, safeguarding for minors ⚖ | REQ-016/OD-1–5; ADR-002, ADR-011 | Product + Finance + Legal |
| DR-46 | Reviews and disputes policy: review window and labels, dispute window and evidence rules, moderation SLA, venue penalties, legal position on review content and takedown ⚖ | REQ-018/OD-1–5 | Product + Operations + Legal |
| DR-47 | AI assistant: allow-listed low-risk actions, provider/region/retention/no-training terms ⚖, first personas and tools, disclosure wording, cost budget | REQ-020/OD-1–5; DR-15, DR-21 | Product + Security + Legal |

## Tier UX — decisions raised by the UX/UI review
Not needed for the foundation slice; needed before the affected screens are designed. Status of every row is Open.

| ID | Decision | Sources | Owner (role) |
|---|---|---|---|
| DR-48 | Date and year display: Gregorian vs Buddhist Era, format by locale (storage stays UTC/Gregorian) | UX spec §6 | Product + UX |
| DR-49 | Themes: whether a dark theme ships at launch, and the readability-outdoors criteria for the default theme | UX spec §4 | Product + UX |
| DR-50 | Thai address, phone and tax-field layouts for forms and receipts; check-in method (QR scanned by staff vs manual lookup); list of mobile "urgent actions" for owners and organizers | Master Spec §4; UX spec §3, §5 | Product + UX + Legal ⚖ (tax fields) |

## Tier G — governance and follow-ups raised by the documentation reviews
All rows are Open. "Blocks" says which work waits for the answer. No recommendation is given where it needs a person or legal input.

| ID | Decision | Sources | Owner (role) | Blocks |
|---|---|---|---|---|
| DR-51 ⚖ | Security governance: security owner who rates threats and accepts residual risk, target OWASP ASVS level, penetration-test cadence, incident response plan and severity model, breach-notification process, patch policy | `THREAT_MODEL.md` §9; `SECURITY_AND_PRIVACY.md` open items | Security + Legal ⚖ | Threat-model approval; production use |
| DR-52 | QA governance: minimum coverage expectations, test tooling per layer, assertable performance targets, named acceptance owner for each release slice | `TEST_STRATEGY.md` open QA decisions; TRACEABILITY_MATRIX G-15 | Engineering + Product | Phase 1 CI and test scaffolding; release gates |
| DR-53 | Booking dispute and occupancy semantics: whether `completed` keeps its `court_occupancy` row; whether a dispute before play blocks the slot; outcome states of `disputed` | REQ-005 OD-7; ADR-014 open points; BR-004 | Product + Architecture | The `completed` question blocks the occupancy consistency job (Phase 1 item 7); dispute outcomes can wait for REQ-018 |
| DR-54 | Outbox mechanics: how per-aggregate ordering is guaranteed with `SKIP LOCKED` (a draft implementation exists and is tested, see ADR-007 implementation notes; still needs approval), whether `LISTEN/NOTIFY` is used given the connection pooler, polling interval and batch size, and whether a `dead` event blocks later events of its aggregate | ADR-007 open points; ADR-013 pooler point | Architecture | Phase 1 item 10 (outbox and notifications) |
| DR-55 | Cross-tenant court use under RLS: the policy or controlled write path for `tournament_block` rows, and the re-claim step for late payment after hold expiry (depends on DR-09) | ADR-013 and ADR-014 open points | Architecture + Security | Tournament scheduler (REQ-013); late-payment handling in Phase 1 item 9 |
| DR-56 | Whether a venue stays published and bookable while a re-review is pending | REQ-002 OD-7 | Product | Venue status transitions |

## Suggested order of decision
1. **Engineering-owned, no external dependency:** DR-01, DR-02, DR-05, DR-06, DR-11, DR-12, DR-28 — decide these first; they unblock the schema and the foundation slice.
2. **Product-owned policy:** DR-08, DR-09, DR-10, DR-17, DR-25 — a short product workshop (Phase 0 item 1).
3. **Needs vendor or legal input (start early because lead time is long):** DR-13, DR-14, DR-15, DR-21, DR-23 — these gate production use.
4. **Then:** DR-03, DR-04 (after the SMS/identity options are known), DR-16, DR-18–DR-20, DR-22, DR-24.

## Traceability
Each OD in the eleven Draft v2 P0 requirements maps to exactly one DR row above (a few ODs are combined where they are the same question, such as rounding in REQ-006 and REQ-007). Open decisions added after the consolidation map as follows: REQ-005 OD-7 to DR-53, REQ-002 OD-7 to DR-56. When a DR is decided, the corresponding OD entries in the requirement files must be updated or removed in the same change.
