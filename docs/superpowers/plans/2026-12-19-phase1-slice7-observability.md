# Phase 1 Slice 7 (Troops): Observability Baseline — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One correlation ID follows a request from the API through the audit trail and the outbox into the worker's logs; the API writes safe structured access logs, exposes internal-only metrics, and a canary test proves no secret or personal value reaches the logs.

**Architecture:** A tiny package `internal/platform/correlation` holds the ID in a `context.Context` (audit delegates to it). `httpapi` gains a request-logging middleware, a metrics registry with a text exposition endpoint (`/metrics`, internal callers only), and puts the correlation ID in the request context. `outbox.Enqueue` takes the ID from the context when the event has none; the worker hands it to handlers through their context. Already built and only re-verified: `/healthz`, `/readyz`, correlation middleware, error envelope.

**Tech Stack:** Go 1.27.4, Fiber v3.7.0, `log/slog`, stdlib only. **No new dependencies** (no Prometheus client, no OpenTelemetry SDK: see Not built).

**Spec:** `docs/REQUIREMENTS/T1-REQ-024-RELIABILITY-OBSERVABILITY.md` (sections 5, 10, 11: T1-AC-072, 138, 142, 143, 286, 289, 291, 292), `docs/REQUIREMENTS/T1-REQ-021-AUDIT-COMPLIANCE.md` (T1-AC-066, 115), `docs/ARCHITECTURE/SYSTEM_ARCHITECTURE.md` section on observability, BR-017.

## Global Constraints

- Waiver: a seventh extension record (Task 1). REQ-024 is a Draft; ADR-005 (hosting), OD-2 (thresholds), OD-5 (retention), OD-6 (tooling) are open, so nothing here picks a monitoring stack. The metric names and log fields built are proposals.
- No new dependency, no toolchain change, no new external service, no migration. `.env` never printed or committed.
- Logs and metrics never contain: query strings, request or response bodies, header values (including `Authorization`, `Cookie`), database URLs, personal data, slip or bank references. Metric labels use the route pattern (`/bookings/:id`), never the raw path, and a fixed small status class, so cardinality is bounded.
- A caller-supplied correlation ID is accepted only in the existing safe format (`validCorrelationID`) and is never logged as received when invalid (T1-AC-291).
- Telemetry must never block or fail a request (T1-AC-286): a failing log writer or metrics code must not change the response.
- `/metrics` is reachable only from loopback or private-network callers; anyone else gets the standard 404 envelope (T1-AC-289). The check uses the connection's remote address, never a forwarded header (a spoofable header would open it).
- `/healthz` and `/readyz` bodies stay free of dependency names and versions (T1-AC-292).
- Tests proving an AC carry `// @T1-AC-nnn`. Results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.

## Review Focus

- A request with an invalid or oversized `X-Request-ID` is logged and answered with a generated ID, and the bad value appears nowhere in the logs.
- A canary token placed in the query string, a header, the `Authorization` header, a JSON body and a panic message appears in no log line and in no metric label.
- `/metrics` from a public address (including one that sets `X-Forwarded-For: 127.0.0.1`) is refused; from loopback it works and has no per-ID or per-path labels.
- An unknown path (`/anything-12345`) is counted under one fixed route label, not one series per path.
- A panicking handler still returns the standard envelope with the correlation ID, is logged without the stack in the response, and is counted as a 5xx.
- A log writer that errors or blocks briefly does not change a response status.
- Enqueue with a correlation ID in the context and an event without one stores the context's ID; an explicit ID on the event wins; none yields a null as today.

## Task 1: Change record and observability draft (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-19-phase-1-slice-7-waiver-extension.md`, `docs/OPERATIONS/OBSERVABILITY-BASELINE-DRAFT.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer "Extension 8")

- [ ] **Step 1:** Write the change record in the format of the slice 6 record: scope (REQ-024 acs above, T1-AC-066/115), waived gates (REQ-024 approval, ADR-005, OD-2/5/6), not built, approver and end date left blank for the product owner.
- [ ] **Step 2:** Write the draft: log field list (`time, level, msg, service, correlation_id, method, route, status, duration_ms`), metric catalogue (`backspin_http_requests_total{method,route,class}`, `backspin_http_request_duration_seconds` histogram, `backspin_panics_total`, `backspin_telemetry_dropped_total`), what is never logged, propagation path, and what is explicitly not built (OpenTelemetry traces, dashboards, alert rules, backups, restore drills, circuit breaking, worker metrics, queue lag).
- [ ] **Step 3:** Run `bash scripts/check-traceability`. Expected: `traceability check passed`.

## Task 2: Correlation propagation (API → audit → outbox → worker)

**Files:**
- Create: `backend/internal/platform/correlation/correlation.go`, `correlation_test.go`
- Modify: `backend/internal/audit/audit.go` (delegate `WithCorrelation`/`CorrelationFrom`), `backend/internal/platform/outbox/outbox.go` (`Enqueue`), `backend/internal/platform/outbox/worker.go` (handler context), `backend/internal/platform/httpapi/correlation.go` (put ID into request context)
- Test: `backend/internal/platform/outbox/correlation_integration_test.go`, `backend/internal/payment/e2e_correlation_test.go`

**Interfaces:**
- Produces: `correlation.With(ctx context.Context, id string) context.Context` (blank ignored), `correlation.From(ctx context.Context) string`; `httpapi.Context(c fiber.Ctx) context.Context` returning the request context carrying the ID.
- Consumes: `audit.WithCorrelation`, `audit.CorrelationFrom` (kept, now delegating, so no caller changes).

- [ ] **Step 1: Failing tests.** `TestCorrelation_WithFrom` (blank not stored, plain context returns ""); `TestEnqueue_UsesContextCorrelationWhenEventHasNone`, `TestEnqueue_ExplicitCorrelationWins`, `TestEnqueue_NoCorrelationStaysNull`; `TestWorker_HandlerContextCarriesEventCorrelation` (handler reads `correlation.From(ctx)` equal to the event's stored ID); `TestE2E_T1_AC_138_OneCorrelationAcrossAuditOutboxWorker` in payment: with `correlation.With(ctx, "req-138")`, `VerifySlip` confirms a booking, then assert the `slip.verify` audit event, the `booking.confirmed` outbox row and a worker-run handler's context (via a registered test consumer) all show `req-138`, and the worker log line for the event carries it.
- [ ] **Step 2:** Run them. Expected: FAIL (package and behavior missing).
- [ ] **Step 3:** Implement the package; `audit.WithCorrelation`/`CorrelationFrom` call it; `Enqueue` uses `correlation.From(ctx)` when `NewEvent.CorrelationID` is empty (still max 64, so an over-long context ID is dropped, not stored truncated); the worker's `apply` passes `correlation.With(ctx, ev.CorrelationID)` to the handler; the HTTP middleware stores the ID with `correlation.With` on the request's user context, `httpapi.Context(c)` returns it.
- [ ] **Step 4:** Run `go test -count=1 -race -p 1 ./internal/...` with the three `TEST_*` variables. Expected: all pass (existing 205 plus the new ones).

## Task 3: Safe access log, metrics and the internal-only endpoint

**Files:**
- Create: `backend/internal/platform/httpapi/accesslog.go`, `metrics.go`
- Modify: `backend/internal/platform/httpapi/server.go` (register middleware, `/metrics`; `Options.Metrics` optional), `backend/cmd/api/main.go` only if wiring needs it
- Test: `backend/internal/platform/httpapi/observability_test.go`

**Interfaces:**
- Produces: middleware logging one `slog` line per request after the response (fields in the draft), recording into an in-process `Metrics` (counter by method, route pattern, status class; duration histogram with fixed buckets; panic counter; dropped-telemetry counter); `GET /metrics` in the Prometheus text format, hand written.
- Consumes: `correlation` from Task 2, the existing error envelope and recover middleware (the logger runs outside `recover` so a panic is still logged and counted).

- [ ] **Step 1: Failing tests.** `TestAccessLog_FieldsAndNoSecrets` (logger writes to a buffer; request with query `?token=CANARY-Q`, header `Authorization: Bearer CANARY-A`, `Cookie: s=CANARY-C`, JSON body containing `CANARY-B`; assert one line with `route`, `status`, `duration_ms`, `correlation_id`, and none of the canaries anywhere in the buffer; `@T1-AC-066`/`115` for the API side); `TestAccessLog_InvalidCorrelationIDReplacedAndNotLogged` (`@T1-AC-291`); `TestMetrics_RouteLabelIsPatternNotPath` and `TestMetrics_UnknownPathsShareOneLabel`; `TestMetrics_PanicCountedAndEnvelopeReturned` (`@T1-AC-143`); `TestMetricsEndpoint_InternalOnly` (loopback 200; remote address `203.0.113.5` 404 envelope even with `X-Forwarded-For: 127.0.0.1`; `@T1-AC-289`); `TestTelemetryFailureNeverChangesResponse` (writer returning an error, `@T1-AC-286`, and the dropped counter increases); `TestProbes_NoDependencyDetails` (`@T1-AC-292`, `@T1-AC-142`: with a failing check `/readyz` is 503, `/healthz` 200, bodies contain no check name).
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement. The remote-address test is injected through a small `Options.RemoteAddrOf func(fiber.Ctx) string` defaulting to `c.IP()` with proxy headers disabled (Fiber default), so tests can simulate a public address without a real socket. Private ranges allowed: loopback, RFC 1918, `fc00::/7`.
- [ ] **Step 4:** Run `go test -count=1 -race -p 1 ./internal/platform/...`. Expected: pass.
- [ ] **Step 5 (negative controls):** (a) make the access log add `c.OriginalURL()` instead of the route pattern: the canary test must fail; restore. (b) trust `X-Forwarded-For` in the internal check: the internal-only test must fail; restore. Record both outcomes honestly, including a control that does not discriminate.

## Task 4: Wire-up, handoff and final check

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_7_HANDOFF.md`
- Modify: `backend/cmd/api/main.go` and `backend/cmd/worker/main.go` (service name in logs), `docs/OPERATIONS/PHASE_1_BACKLOG.md` (item 11 row), `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md` (REQ-024 row), `CHANGELOG.md`, `docs/REQUIREMENTS/T1-REQ-024-RELIABILITY-OBSERVABILITY.md` (one-line note)

- [ ] **Step 1:** Both commands log with a `service` attribute (`backspin-api`, `backspin-worker`). Start the API against the local database with the three environment variables, request `/healthz`, `/readyz`, `/nope`, `/metrics` once each and read the real output (the output is read, not asserted from memory); stop only the process started.
- [ ] **Step 2:** Write the handoff: what was built, verified by real runs (counts), negative-control results, rulings, not built (OpenTelemetry traces and spans, dashboards, alert rules and their tests (T1-AC-290), backup and restore drills (T1-AC-073, 139, 285), circuit breaking and timeouts for providers (T1-AC-140), Redis degradation (288), queue-lag and webhook-lag metrics and alerts (141, 074), database saturation load shedding (287), retention OD-5), and that T1-AC-072 is met only for log correlation, not spans.
- [ ] **Step 3:** Update the backlog, gate status, traceability (REQ-024 row: in progress, exact ACs), CHANGELOG, the REQ-024 note, and add one line to the slice 6 handoff pointing to the correlation propagation.
- [ ] **Step 4:** Run `bash scripts/check.sh`. Expected: exit 0; report real counts (baseline: 205 Go tests, 12 SQL files).
