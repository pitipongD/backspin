# Phase 1 — Foundation Vertical Slice Backlog

**Status:** Draft proposal. Nothing here is approved; no item may start until its entry gate is met and a human approves the plan (`AGENTS.md` workflow).

## Goal
Deliver the smallest end-to-end slice that proves tenancy, authorization, atomic booking and audit with a mock payment adapter. No real payment provider, no mobile, no tournament code.

## Entry gates (Phase 0 outputs required)
- P0 requirements reviewed and approved (T1-REQ-001–007, 017, 021, 022, 024), or an explicit written waiver per requirement.
- DR-03 / ADR-015 toolchain and CI decided.
- DR-04 / ADR-004 identity decided (needed for auth endpoints).
- Accepted already: ADR-007 (outbox), ADR-013 (tenant isolation/RLS), ADR-014 (court occupancy), DR-05, DR-11, DR-12, DR-28.
- Product workshop decisions DR-08, 09, 10, 25 recorded (hold TTL, quote validity, late payment). Status 2026-11-30: decided in a chat session with the product owner only; DR-25 has no values and DR-10 adds an unwritten staff-entered booking policy (see `PHASE_1_GATE_STATUS.md`).

## Work items (suggested order)
| # | Item | Requirements | Depends on |
|---|---|---|---|
| 1 | Repository, toolchain pinning, CI, lint/format/test skeleton | ADR-015 | DR-03 |
| 2 | Migration framework, base schema, RLS scaffolding, `organization_id` conventions | REQ-001, ADR-013 | 1 |
| 3 | Identity, sessions, scoped roles, MFA for privileged roles, authorization middleware | REQ-001, AUTHORIZATION_MATRIX | DR-04, 2 |
| 4 | Audit log (append-only) and correlation IDs | REQ-021 | 2 |
| 5 | Organization, venue and court CRUD with status sets; admin review flow | REQ-002, REQ-003, REQ-022 | 3, 4 |
| 6 | Operating hours, blackout/maintenance, versioned price rules and quote snapshot | REQ-003, REQ-006, DR-28 | 5 |
| 7 | `court_occupancy` exclusion constraint, hold creation, hold expiry, concurrency tests | REQ-005, ADR-014 | 5, 6 |
| 8 | Booking state machine, policy snapshot, idempotent confirmation | REQ-005, BR-004 | 7 |
| 9 | Mock payment adapter, signed webhook simulation, idempotent processing, ledger entries | REQ-007 | 8 |
| 10 | Outbox, worker, notification foundation (booking and OTP events) | REQ-017, ADR-007 | 8, 9 |
| 11 | Observability baseline: structured logs, metrics, traces, health probes | REQ-024 | 1 |
| 12 | Initial OpenAPI contract and generated client check | API standards | 3–9 |

## Exit criteria
- Concurrency test shows no overlapping blocking occupancy under parallel hold attempts.
- Cross-tenant access tests fail closed for every tenant-owned resource.
- Duplicate and replayed webhooks do not double-confirm or double-ledger.
- Audit entries exist for privileged and financial actions.
- Tests tagged with T1-AC IDs; results reported from actual runs.


## Progress (2026-11-30, under the entry-gate waiver in `CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`)
| Item | Status |
|---|---|
| 1 Repository, toolchain, CI skeleton | Mostly done: Go module with a Fiber API skeleton (`/healthz`, `/readyz`, error envelope, correlation ID) passes gofmt, vet, build and race tests; frontend skeleton builds; local PostgreSQL/Redis compose and `scripts/check.sh` pass. Database access added: pgx v5.13.0 pool, tenant-context transaction helper and a `/readyz` database check, verified by integration tests and a negative control. Not done: worker, CI platform file (platform undecided), frontend lint and unit tests, Go vulnerability and secret scans. `git init -b main` was run and the first commit `43cc12f` was made. ADR-015 remains In review. |
| 2 Migration framework, base schema, RLS scaffolding | Done for the scope below, verified by running `scripts/db.sh migrate` and `test`: roles, `app.current_*` context functions, `organizations` with RLS and tests (including a negative control). Not done: other tenant tables, composite-FK conventions beyond `organizations`, the Go migration runner. |
| 10 Outbox, worker, notification foundation | Framework only, under the waiver extension: migration 0003 (`outbox_events`, `inbox_events`, least-privilege grants), `internal/platform/outbox` (enqueue, per-aggregate ordered claiming, idempotent consumers, retry with backoff, dead status, lease fencing) and `cmd/worker`. Verified by unit and integration tests, a negative control for the ordering guard, SQL privilege tests and a worker smoke run. Not done: any real handler, notification delivery, `scheduled_jobs`, pruning, metrics. DR-54 still open. |
| 5 (data and service level), 6 (price rules, no quote), 7 | Done for the slice scope under the slice 1 extension (`CHANGE_RECORDS/2026-12-13-phase-1-slice-1-waiver-extension.md`), branch `phase1-slice1-troops`: migrations 0004 to 0007, packages `court`, `pricing`, `occupancy`, SQL tests and a dev seed. `scripts/check.sh` exit 0 on 2026-12-13; 34 new Go tests pass; concurrency and cross-tenant tests included. Not done: HTTP API, admin review flow, quote persistence, conflict resolution, consistency job. See `PHASE_1_SLICE_1_HANDOFF.md`. |
| 8, 9 (manual slip path) | Done for the slice scope under the slice 2 extension (`CHANGE_RECORDS/2026-12-14-phase-1-slice-2-waiver-extension.md`), branch `phase1-slice2-booking-slip-ledger`, verified 2026-12-14: migrations 0008 to 0010 (ledger, bookings, payments), `internal/ledger`, `internal/booking`, `internal/payment`, occupancy consistency check; booking state machine, quote and policy snapshots, idempotent create, slip intent, verification, balanced ledger, confirmation and `booking.confirmed` outbox event. Not built: mock provider webhook, refunds, cancellation of paid bookings, staff-entered cash/pay-later/comped (OD-8), late-payment re-claim, HTTP, identity. See `PHASE_1_SLICE_2_HANDOFF.md`. |
| 8, 9 (cancellation and manual refund) | Done for the slice scope under the slice 3 extension (`CHANGE_RECORDS/2026-12-15-phase-1-slice-3-waiver-extension.md`), branch `phase1-slice3-cancellation-refund`, verified 2026-12-15: migrations 0011 and 0012, `internal/cancellation`, `internal/refund`, `internal/payment/refund.go`; cancellation policy versions and snapshot, deterministic refund, second-person approval, compensating ledger posting, late-payment exception refunds. Not built: reschedule, cancellation count, provider refunds, thresholds, HTTP, identity. See `PHASE_1_SLICE_3_HANDOFF.md`. |
| 8, 9 (reschedule of a confirmed booking) | Done for the slice scope under the slice 4 extension (`CHANGE_RECORDS/2026-12-16-phase-1-slice-4-waiver-extension.md`), branch `phase1-slice4-reschedule`, verified 2026-12-16: migration 0013, `booking.Reschedule`, reschedule values in the cancellation policy snapshot, history and guard. Brings forward OD-6, which DR-25 deferred, at the product owner's request. Not built: staff override, price differences, reschedule before payment, HTTP, identity, audit. See `PHASE_1_SLICE_4_HANDOFF.md`. |
| 8, 9 (check-in, completion, no-show) | Done for the slice scope under the slice 5 extension (`CHANGE_RECORDS/2026-12-17-phase-1-slice-5-waiver-extension.md`), branch `phase1-slice5-checkin-noshow`, verified 2026-12-17: migration 0014, `booking.CheckIn`, `Complete`, `MarkNoShow`, check-in window in the policy snapshot. Not built: authorization (so T1-AC-096's unauthorized-actor part is open), automation, the money rule for a no-show, staff override, HTTP, identity, audit. See `PHASE_1_SLICE_5_HANDOFF.md`. |
| Audit events (exit criterion) | Partly met under the slice 6 extension (`CHANGE_RECORDS/2026-12-18-phase-1-slice-6-waiver-extension.md`), branch `phase1-slice6-audit-events`, verified 2026-12-18: migration 0015, `internal/audit`, one event per state-changing call of the slice 2 to 5 services, coverage test, fail-closed test. The actor is an unchecked identifier (DR-04); failed attempts, exports, role changes and everything not built yet are not covered; OD-4, OD-5 and DR-24 are open. See `PHASE_1_SLICE_6_HANDOFF.md`. |
| 11 Observability baseline (partly) | Partly done under the slice 7 extension (`CHANGE_RECORDS/2026-12-19-phase-1-slice-7-waiver-extension.md`), branch `phase1-slice7-observability`, verified 2026-12-19: correlation ID from the request context through audit, outbox and worker logs; safe access log; in-process metrics and an internal-only `/metrics`; canary test for API logs. Not built: traces, dashboards, alerts, backups and restore drills, circuit breaking, queue-lag metrics; REQ-024 and ADR-005 unapproved. See `PHASE_1_SLICE_7_HANDOFF.md`. |
| 12 Initial OpenAPI contract (partly) | Draft contract for the booking lifecycle under the slice 8 extension (`CHANGE_RECORDS/2026-12-20-phase-1-slice-8-waiver-extension.md`), branch `phase1-slice8-openapi-contract`, verified 2026-12-20: `contracts/openapi/openapi-v1.json` (JSON, not YAML) and 9 tests tying it to the error envelope, booking statuses, served probes and every service error. Not done: generated client, handlers, validator, YAML; proposal only. See `PHASE_1_SLICE_8_HANDOFF.md`. |
| 8, 9, 10 (expiry sweep, scheduled jobs) | Done for the slice scope under the slice 9 extension (`CHANGE_RECORDS/2026-12-21-phase-1-slice-9-waiver-extension.md`), branch `phase1-slice9-expiry-sweeper`, verified 2026-12-21: migration 0016 (`scheduled_jobs`, `app.orgs_with_due_holds`, worker insert on `booking_events`), `internal/platform/jobs`, `booking.Sweep`, wiring in `cmd/worker`; expired holds are freed on a schedule in every organization. Not built: customer notification or outbox event on expiry, other jobs, per-organization batch limit, job metrics, late-payment re-claim. See `PHASE_1_SLICE_9_HANDOFF.md`. |
| 5, 6, 7 (availability grid with prices) | Done for the slice scope under the slice 10 extension (`CHANGE_RECORDS/2026-12-22-phase-1-slice-10-waiver-extension.md`), branch `phase1-slice10-availability-grid`, verified 2026-12-22: `internal/availability` (`Build`, `Day`); every slot of a mixed day agrees with `booking.Create`; one draft contract operation. Not built: HTTP, public read of published venues (REQ-004, DR-04), horizon per role (TJ-R2), multi-slot or multi-day queries, quote persistence, caching, performance target. See `PHASE_1_SLICE_10_HANDOFF.md`. |
| 9 (late-slip re-claim, DR-09 and DR-55 part B option 1) | Done for the slice scope under the slice 11 extension (`CHANGE_RECORDS/2026-12-23-phase-1-slice-11-waiver-extension.md`), branch `phase1-slice11-late-payment-reclaim`, verified 2026-12-23: a slip verified after the hold ran out confirms the booking (`confirmed_late`) while it has not started and the slot is free; trigger-guarded `expired -> confirmed` (migration 0017, a proposal pending approval of REQ-005 and BR-004); the sweeper no longer deadlocks with a verification. Not built: customer notice, automatic refunds, per-venue cut-off, provider webhooks, HTTP, the same lock order in `booking.Create`. See `PHASE_1_SLICE_11_HANDOFF.md`. |
| 3, 4 (identity, authorization) | Not started. |
