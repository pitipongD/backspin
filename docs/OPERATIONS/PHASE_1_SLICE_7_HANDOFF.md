# Phase 1 slice 7 (Troops): handoff note for review

**Status:** Draft, written 2026-12-19 on branch `phase1-slice7-observability`. Built under `CHANGE_RECORDS/2026-12-19-phase-1-slice-7-waiver-extension.md`; REQ-024 is a draft and nothing here is a decision. Plan: `docs/superpowers/plans/2026-12-19-phase1-slice7-observability.md`. Nothing is committed yet.

**What this is not:** a monitoring system. There are no traces, dashboards, alerts, backups, restore drills or circuit breakers. T1-AC-072 is met for log correlation only, not for spans.

## What was built
| Area | Files |
|---|---|
| `correlation` package (ID in a context); `audit.WithCorrelation`/`CorrelationFrom` delegate to it | `backend/internal/platform/correlation`, `audit/audit.go` |
| `outbox.Enqueue` takes the ID from the context when the event has none (explicit ID wins; an ID over 64 characters is dropped, not stored); the worker gives handlers a context carrying the event's ID | `platform/outbox/outbox.go`, `worker.go` |
| HTTP: request context carries the ID (`httpapi.Context(c)`); one access-log line per request; in-process metrics; `/metrics` for internal callers only; own recovery middleware that counts panics and logs only the panic's type | `platform/httpapi/accesslog.go`, `metrics.go`, `server.go`, `correlation.go`, `errors.go` |
| `service` attribute on API and worker logs | `cmd/api/main.go`, `cmd/worker/main.go` |
| Draft catalogue | `docs/OPERATIONS/OBSERVABILITY-BASELINE-DRAFT.md` |

## Verified by actual runs (2026-12-19)
- `bash scripts/check.sh` exit 0 (final run below); `go test -race -p 1 -v ./...`: **221 passed, 0 failed, 0 skipped** (baseline 205; 16 new: correlation 1, outbox 5, payment 1, httpapi 9).
- End to end: one ID set with `correlation.With` appears on the `slip.verify` audit event, the `booking.confirmed` outbox row, the worker handler's context and the worker's log line (T1-AC-138 for the steps built).
- Real API process on a local port, requests with `X-Request-ID: real-run-1` and a canary query string: `/healthz` 200, `/readyz` 200, `/nope` 404 envelope with the ID, `/metrics` 200 from loopback; the log lines hold route, status, duration and ID, and the canary appears in no log line. The process I started was stopped.
- Negative controls (each restored from a backup afterwards): logging `OriginalURL` instead of the route failed the canary test; trusting `X-Forwarded-For` failed the internal-only test; labelling metrics with the raw path failed the label test; removing the worker's context ID failed the worker and end-to-end tests; removing the context fallback in `Enqueue` failed the enqueue and end-to-end tests. (My first version of the last control did not compile, so I reran it as a compiling change.)
- Tests for correlation, enqueue and the end-to-end flow were written after the implementation, not before; the negative controls above are the evidence that they discriminate. The httpapi tests were also written after the code.

## Not built, not verified
- OpenTelemetry traces and spans; dashboards; alert rules and their tests (T1-AC-074, 141, 290); backups and restore drills (073, 139, 285); circuit breaking and provider timeouts (140); Redis degradation (288); database load shedding (287); queue-lag, webhook-lag and worker metrics; retention (OD-5); tooling choice (OD-6).
- Not run: load tests, the worker's own access of `/metrics` (there is none), behaviour behind a proxy or load balancer, IPv6-mapped addresses beyond the unit cases, a vulnerability scan beyond what `check.sh` runs. No fresh-context review of this slice.
- Domain handlers do not exist yet, so nothing passes `httpapi.Context(c)` into services; the path is proven from the context down, not from a real endpoint.

## Rulings made while building (proposals for the reviewer)
1. No Prometheus client or OpenTelemetry SDK: the text exposition is hand written to avoid a new dependency without approval. A reviewer may prefer the standard library once a stack is chosen.
2. Own recovery middleware instead of Fiber's: it counts panics and logs the type only. Fiber's would log the panic text, which can hold a secret.
3. The error handler for 5xx now logs `error_type` instead of the error text (the text could hold personal data). Diagnosis of a 5xx therefore relies on the correlation ID plus code-level logging by the owner of the failing code; this is a debuggability cost.
4. Route label comes from an allow-list of registered routes; every other path is `unmatched`. Every new route must be added to the list in `New` (a comment says so); forgetting shows as `unmatched`, not as a leak.
5. `/metrics` trusts only the connection's peer address, private or loopback. Behind a proxy that makes every caller look internal; revisit when hosting (ADR-005) is chosen. The refusal is a 404 envelope, not 403, so the endpoint's existence is not confirmed.
6. The observability middleware calls the app's error handler itself so the logged status is final; it then returns nil.
7. An ID longer than 64 characters in a context is not stored on the outbox row (the column is limited); the event is still written.
8. The default worker logger has no change except the `service` attribute; its log line already carried the correlation ID.

## Decisions that can force rework
ADR-005 and OD-6 (monitoring stack, so whether this hand-written endpoint stays), OD-2 (what to alert on), OD-5 (retention), DR-04 (tenant and actor dimensions in logs), the API contract (route naming).
