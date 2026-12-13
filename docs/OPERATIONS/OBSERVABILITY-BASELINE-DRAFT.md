# Observability baseline: draft

**Status:** Draft proposal for the review of T1-REQ-024. Built under `CHANGE_RECORDS/2026-12-19-phase-1-slice-7-waiver-extension.md`. Nothing here is approved.

## Access log (API)
One `slog` JSON line per request, written after the response: `time, level, msg, service, correlation_id, method, route, status, duration_ms`. `route` is the matched pattern (`/bookings/:id`), or `unmatched` for unknown paths.

**Never logged:** query strings, bodies, any header value, database URLs, personal data, slip or bank references, stack traces in responses. A caller-supplied `X-Request-ID` outside the safe format (letters, digits, `-`, `_`, at most 64) is replaced and the received value is not logged.

## Metrics (in-process, text format at `/metrics`)
- `backspin_http_requests_total{method,route,class}`: class is `2xx`, `3xx`, `4xx`, `5xx`.
- `backspin_http_request_duration_seconds` histogram, fixed buckets, label `route`.
- `backspin_panics_total`.
- `backspin_telemetry_dropped_total`: log or metric writes that failed and were dropped.

Labels never hold ids, raw paths or user data. `/metrics` answers only callers whose peer address is loopback or private; others get the standard 404 envelope. Forwarded headers are not trusted.

## Correlation
API request → request context → audit events (`correlation_id`) → outbox events (`correlation_id`, taken from the context when the event has none) → worker (handler context and log line). An invalid caller ID is replaced by a generated one.

## Not built
OpenTelemetry traces and spans (T1-AC-072 is met for log correlation only), dashboards, alert rules and their tests (T1-AC-074, 141, 290), backups and restore drills (073, 139, 285), circuit breaking and provider timeouts (140), Redis degradation (288), database load shedding (287), queue-lag and webhook-lag metrics, worker metrics, retention (OD-5), tooling choice (OD-6).
