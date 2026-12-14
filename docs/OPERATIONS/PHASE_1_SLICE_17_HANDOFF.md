# Phase 1 slice 17 (Troops): handoff note for review

**Status:** Draft, 2026-12-24, branch `phase1-slice17-http-auth`, cut from the tip of `phase1-slice16-reclaim-court-lock` (stacked; pull requests 10 to 17 are open). Change record: `CHANGE_RECORDS/2026-12-24-phase-1-slice-17-waiver-extension.md` (extension 18). Design and plan under `docs/superpowers/`.

**What this is not:** a complete or reviewed authentication system. Security-sensitive, no independent review.

## What was built
| Area | Files |
|---|---|
| Bearer authenticator (exactly one header `Bearer <token>`, no spaces, at most 512 bytes; every failure the same 401), `GET /api/v1/me`, tenant context from memberships | `backend/internal/platform/httpapi/auth.go` |
| Routes `/api/v1/auth/register`, `register/verify`, `sign-in`, `refresh`, `sign-out`; strict JSON (no unknown fields, no trailing data, 8 KiB cap); throttle source = peer address truncated to /24 (IPv4) or /48 (IPv6), proxy headers never read | `auth_routes.go` |
| `RequireFunction` guard; refusal is 403 and one `authz.denied` row in `security_events` (user, session, org, venue, function, route, correlation id), written in its own transaction | `guard.go` |
| Status codes 401 `UNAUTHENTICATED`, 403 `FORBIDDEN`, 429 `TOO_MANY_REQUESTS` | `errors.go`, `server.go` |
| Wiring: sign-in, refresh, sign-out, me work whenever a database is configured; register routes only where `identity.NewLocalSink(APP_ENV)` succeeds | `backend/cmd/api/main.go` |
| 22 tests (real PostgreSQL through `app.Test`) | `auth_integration_test.go`, `auth_routes_integration_test.go`, `guard_integration_test.go` |

## Verified by actual runs (2026-12-24)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **370 passed, 0 failed, 0 skipped** (348 before; 22 new). The httpapi package passed `-race -count=5`.
- Negative controls, each failed the intended tests and was restored: guard always allows; denial event not written; function argument ignored; lower-case `bearer` accepted; repeated Authorization header accepted (needed a new test, added); authenticator error becomes 500; unknown JSON fields allowed; throttle reported as 401.
- One control did **not** fail anything: removing the UUID check on the organization in the guard. `membership.Can` validates UUIDs itself, so the check is defence in depth.

## Process disclosure
Route tests (task 2) were written and seen failing (404) before the code. Task 1 tests were seen failing (build) first. The guard (task 3) was written **before** its tests; the negative controls above are what show the tests catch its failures.

## Not built, not verified
MFA (T1-AC-076 unmet); platform roles; invitations; organization creation; throttling by address beyond the identity throttle (a single client can still guess across many identifiers up to the per-source limit only); sign out everywhere; OpenAPI paths for auth; CORS and cookies (deliberately absent). No test with a real browser or client, none behind a reverse proxy (the throttle source is the proxy's address there), no load test. Denial events by an authenticated user are unbounded in number (residual risk); unauthenticated failures are not stored.
No independent review; start with `auth.go` (header parsing) and `guard.go`.

## Rulings made while building
1. The guard treats a malformed organization or venue in the path as a refusal (403 with an event whose malformed values are stored empty), never a 400, so the response does not distinguish it.
2. A guard failure to write the denial event returns 500 (fail closed), not 403.
3. `verify` maps both a wrong code and an invalid identifier to the same field error on `code`.
4. `register` throttle errors become 429; other service errors take the generic 500 path.
5. Handlers use the unmodified identity default configuration in `cmd/api` (provisional DR-29 values).

## Decisions that can force rework
Whether refresh credentials should also be accepted as Bearer (they are not); the response shape of `/api/v1/me`; the OpenAPI naming; where organization comes from on routes that have no organization in the path.
