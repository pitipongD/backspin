# Quality Engineering & Test Strategy

## Test pyramid
1. Unit: domain rules, price calculations, score transitions, eligibility, draw algorithms.
2. Integration: PostgreSQL constraints/transactions, Redis, outbox/inbox, payment adapters.
3. Contract: OpenAPI validation, generated client compatibility, provider webhook fixtures.
4. E2E: player booking, owner inventory, organizer tournament lifecycle, staff scoring.
5. Non-functional: concurrency, load, security, accessibility, backup/restore and resilience.

## Critical mandatory test suites
### Booking
- Simultaneous overlapping holds for one court.
- Adjacent half-open intervals and configured buffers.
- Hold expiry racing with payment callback.
- Duplicate booking/checkout request.
- Venue-local time boundaries: local midnight, UTC date rollover, overnight windows (DR-26), and a venue timezone change once bookings exist (REQ-002 OD-5). Thailand (`Asia/Bangkok`) has no daylight saving; DST cases are only needed if a venue in another timezone is allowed. Recurring bookings are outside the launch scope (DR-10), so recurring-schedule tests are added only when that decision changes.
- Maintenance conflict with confirmed booking.
- Cancellation policy snapshot.

### Payment
- Invalid signature, duplicate webhook, out-of-order webhook.
- Amount/currency/reference mismatch.
- Provider timeout and retry.
- Browser redirect without webhook.
- Partial/full refund, refund retry and reconciliation mismatch.
- Ledger balancing and immutable correction.

### Tournament
- Draw sizes 2, 3, 4, 5, 8, 16, 32 and irregular entry counts.
- Byes and seed placement under each approved policy.
- Withdrawals before/after draw publication.
- Round robin tie-break ordering and tied standings.
- Doubles identity/partner validation.
- Schedule conflict: player, court, official, rest period.
- Weather suspension and reschedule.
- Score transition/property-based tests for each scoring profile.
- Result correction audit and notification.

### Additional mandatory suites (from the Draft v2 requirements and security drafts)
- **Authorization and tenant isolation:** generated from `docs/SECURITY/AUTHORIZATION_MATRIX.md`; each endpoint called as every role against own, other-tenant and expired-grant resources; run once with RLS only and once with service checks only (ADR-013).
- **Occupancy and holds:** concurrent holds, blackout vs hold, expiry without the worker, consistency job (ADR-014).
- **Outbox and idempotency:** crash between commit and publish, duplicate delivery, per-aggregate ordering (ADR-007).
- **Ledger and reconciliation:** balanced transactions, immutability, settlement equals ledger (REQ-007, REQ-019).
- **Determinism:** golden-file draw reproduction across releases (REQ-012); schedule reproducibility (REQ-013).
- **Entitlements:** ledger-reproducible balances and last-hour concurrency (REQ-015).
- **Privacy and logs:** canary values through representative flows; log, trace and notification scans (REQ-021, `DATA_CLASSIFICATION.md`).
- **AI safety:** tool authorization parity, prompt-injection corpus, approval flow, kill switch (REQ-020).
- **Accessibility:** WCAG 2.2 AA checks on key journeys (REQ-023).
- **Traceability:** every acceptance-criterion ID has a tagged test once its requirement is Approved and implemented (`docs/QA/TRACEABILITY_MATRIX.md`).

### Suites referenced by requirements but not defined above
Each suite is tied to the acceptance criteria that already exist; no new thresholds are set here.
- **Reliability and recovery (REQ-024):** database restart, Redis down, provider timeout and slow-query injection while checking invariants (no double booking, no phantom confirmation, no duplicate charge); scheduled restore drill into an isolated environment that measures achieved RPO and RTO (T1-AC-073, 139); readiness behaviour under dependency failure.
- **Mobile and resilience (REQ-023):** viewport matrix; network loss and airplane mode during hold, payment and confirmation; resume after the browser tab is killed in the background; deep-link authorization (T1-AC-070, 071, 187, 189, 190, 349, 352). Native-app checks (secure store, version gate, push tokens) are dropped.
- **Offline scoring (REQ-014):** offline score entry, sync reconciliation and conflict handling (T1-AC-177, 179).
- **Registration capacity (REQ-011):** concurrent entries to the last slot, waitlist promotion, doubles partner validation, entry payment independent of eligibility (T1-AC-155–160).
- **Retention and data-subject requests (REQ-021):** retention jobs honour class and legal hold; export, correction and deletion workflows keep ledger and audit rows (T1-AC-112, 114).
- **Search (REQ-004):** result freshness against the published bound, ranking disclosure, rate limits, and latency against the target once DR-19 and DR-22 set it (T1-AC-123–128).
- **Pricing (REQ-006):** property-based tests for money (no floats, non-negative totals, rule precedence per DR-28); rounding cases once DR-07 is decided.
- **Injection and XSS (THREAT_MODEL T-38):** stored and reflected XSS in user-supplied text, SQL injection probes, content-security-policy and secure-header checks. Not yet backed by a requirement; add when T-38 is rated.

## Release gates per slice
`ENTERPRISE_MASTER_SPECIFICATION.md` §14 requires each slice to pass its own security, data migration, observability, acceptance and rollback gates. Every slice must show all five below; the right-hand column lists the slice-specific evidence drawn from the suites above. A gate is met only by actual test or review output, never by a claim.

| Gate | Evidence required for every slice |
|---|---|
| Security | Authorization matrix tests and tenant-escape suite for new endpoints; secret, dependency and SAST scans clean of critical/high findings |
| Data migration | Migration reviewed; forward and recovery path rehearsed on a copy with synthetic data; destructive steps approved by a human |
| Observability | Logs, metrics, traces and the alerts required by the slice exist; canary scan shows no secrets or personal data in logs |
| Acceptance | Acceptance criteria of the slice's requirements pass with tagged tests; named acceptance owner signs off |
| Rollback | Feature flag or documented rollback tested in staging; runbook updated (`docs/OPERATIONS/RUNBOOKS/`) |

| Slice (Master §14) | Slice-specific evidence |
|---|---|
| 1 Foundation and internal admin | Tenant-escape on both layers (RLS only, service only); audit append-only; outbox crash and duplicate tests; first restore drill |
| 2 Venue onboarding and inventory | Venue review separation of duties; upload scanning; court, hours and blackout constraints |
| 3 Player discovery and booking | Occupancy concurrency; hold expiry without the worker; idempotency; local-time boundaries; policy and quote snapshots; mock payment adapter only |
| 4 Payments and reconciliation | Webhook spoof, replay and out-of-order; amount mismatch; ledger balance and immutability; reconciliation; refund and payout separation of duties |
| 5 Tournament lifecycle and scoring | Determinism golden files; scoring property tests per approved profile; schedule conflicts; result correction audit (blocked until ADR-008) |
| 6 Community, coaching, memberships | Block and report enforcement; moderation access audit; entitlement ledger balances; junior features stay disabled until ADR-011 |
| 7 AI-assisted operations and analytics | Tool authorization parity; prompt-injection corpus; approval flow and kill switch; report tenant scoping and export audit |

## Test data and environments
- Local and CI use synthetic data only; staging uses test provider credentials and synthetic or masked data; production data is never copied down (`DATA_CLASSIFICATION.md` §2, AGENTS.md).
- CI creates an ephemeral database per run with deterministic fixtures; tests must not depend on execution order or wall-clock time (inject a clock).
- Tests that fail intermittently are treated as defects: quarantine only with an owner and a ticket, and report them in the handoff note.

## Definition of Done
- Acceptance criteria pass.
- Unit, integration and relevant E2E tests pass.
- Lint, formatting, type checks and build pass.
- Security and authorization tests pass.
- No unresolved critical/high defects.
- Migration and rollback/recovery plan reviewed.
- OpenAPI and documentation updated.
- Monitoring/alerts/runbook updated for operational feature.
- Human sign-off for release and high-risk workflows.
- Tests are tagged with the acceptance-criterion IDs they verify; `CHANGELOG.md` and the traceability matrix are updated in the same change.
- The slice's release gates (above) are met when the change completes a slice.

## Open QA decisions (need an owner; none set here)
- Minimum coverage expectations and whether they gate merges.
- Performance targets that tests can assert (TRACEABILITY_MATRIX G-15; depends on DR-22).
- Test tooling per layer (depends on ADR-015) and CI platform.
- Named acceptance owner for each release slice.
- Severity definitions and on-call model used to decide "no unresolved critical/high defects" (DR-22).

## Performance/load test design
Model realistic venue, court, search and booking distribution. Test burst concurrency at popular evening/weekend slots, not just uniform traffic. Agree capacity targets and SLOs before launch. Record p50/p95/p99, error rate, database saturation, queue lag and provider latency.

## Security testing
Use threat modeling, dependency scanning, SAST, secret scanning, DAST in staging, authorization matrix tests, tenant escape tests, webhook replay tests and OWASP ASVS-aligned review. Penetration test before public launch and after material changes.
