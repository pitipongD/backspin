# Change record: Extend the Phase 1 entry-gate waiver to slice 7 (observability baseline)

- **Date:** 2026-12-19
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` item 11; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 6 extension records; plan `docs/superpowers/plans/2026-12-19-phase1-slice7-observability.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-19: asked for the next slice, chose "Observability", then approved the written plan ("อนุมัติ เริ่มเลย"). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Carries one correlation ID from the API request through the audit trail and the outbox into the worker's handler context and logs (T1-AC-072 for logs, T1-AC-138 for the steps built); adds a safe structured access log, in-process request metrics and an internal-only `/metrics` endpoint written with the standard library; checks probe bodies, the error envelope and correlation ID handling (T1-AC-142, 143, 286, 289, 291, 292); adds a canary test for log hygiene on the API (T1-AC-066, 115 for that part).

REQ-024 is a draft and its metric names and log fields are `[PROPOSED]`; what is built here is a proposal for that review.

Waives the unmet entry gates (approved P0 requirements, ADR-005 hosting, OD-2, OD-5, OD-6 and others) **only** for that scope.

Not waived and not started: OpenTelemetry traces and spans, dashboards, alert rules and their tests, backups and restore drills, circuit breaking and provider timeouts, Redis degradation, queue-lag and webhook-lag metrics, load shedding, retention periods, any monitoring product choice.

## Why
The Phase 1 backlog lists an observability baseline (item 11), and BR-017 and T1-AC-066 need a test that logs hold no secrets before HTTP endpoints for bookings are added.

## Impact
New package `internal/platform/correlation`, changes to `httpapi`, `audit`, `outbox` and the worker, tests and documentation. No migration, no new dependency, no new external service. Local synthetic data only.

## Risks and rollback
Metric names, log fields and the internal-network rule may change when REQ-024 is approved and a hosting model is chosen (the rule assumes the peer address is the real caller; behind a proxy it needs revisiting). Rollback: revert the slice branch.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide ADR-005, the observability stack (OD-6), thresholds (OD-2) and retention (OD-5).
