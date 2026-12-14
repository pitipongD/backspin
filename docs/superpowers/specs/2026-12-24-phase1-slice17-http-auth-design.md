# Phase 1 slice 17: HTTP authentication and authorization (design)

Status: awaiting approval, 2026-12-24. Builds on slice 14 (identity) and slice 15 (memberships). Backlog item 3 (authorization middleware), REQ-001 T1-AC-002, 003, 076 (partly), 077.

## Intent and why
The services can say who a caller is and what they may do, but nothing is reachable over HTTP. This slice puts the identity and authorization services behind routes and middleware, and records refused attempts (the missing half of T1-AC-003). It is the base every later route (booking, venue, report) needs.

## Goals
1. Auth routes under `/api/v1/auth/`: `POST register`, `POST register/verify`, `POST sign-in`, `POST refresh`, `POST sign-out`; and `GET /api/v1/me` (the caller's user id and active organizations).
2. Bearer-only client model: `Authorization: Bearer <access token>`. No cookies, so no CSRF surface; CORS is not enabled.
3. Middleware `Authenticate`: resolves the token with `identity.Authenticate` on every request (revocation applies at once), derives the tenant context with `membership.TenantContextFor`, and puts `Principal` and `TenantContext` in the request context. Handlers get a helper that runs a function in `Pool.WithTenantTx`.
4. Guard `RequireFunction(function, orgFrom, venueFrom)`: calls `membership.Can` inside the tenant transaction; refusal is 403 with the standard error envelope and a generic body.
5. Refused attempts are recorded as `security_events` rows of kind `authz.denied` (user, session, organization, venue, function, route pattern, correlation id; no tokens or request bodies).
6. Uniform errors: 401 for any missing, malformed, unknown, expired or revoked token (one body, no hint); 403 for authenticated but not permitted; existing envelope and correlation id.

## Non-goals
MFA enforcement, platform roles, invitations, organization creation, IP-level rate limiting, a real email/SMS channel (the local sink stays for `local` and `test`; other environments refuse to start the register routes without a channel), moving booking routes onto the guard, OpenAPI changes beyond the auth paths, cookies and CORS.

## Anti-goals
Any response that tells an unauthenticated caller whether an identifier is registered, a token was once valid, or an organization exists. Any token, password or code in a log, event or error.

## Constraints
Go stdlib plus the existing Fiber and pgx dependencies only; no new dependency or service. Tests run against real PostgreSQL through Fiber's `app.Test`. Failure counters and revocation must commit even when the response is an error (they already do inside `identity`).

## Approaches considered
- **A. Middleware in `internal/platform/httpapi` calling the services (chosen).** Thin handlers, one place for the envelope and metrics; the domain packages stay free of HTTP.
- B. A separate `internal/httpauth` package. Cleaner import direction but duplicates the envelope and correlation plumbing; no benefit with one consumer.
- C. Guard inside every handler by hand. Easy to forget one; rejected.

## Decisions I made (correct me)
- Unauthenticated failures are not stored (an anonymous caller could flood the table); they count in metrics only. Authenticated denials are stored; a signed-in user could produce many, bounded by their session and noted as residual risk.
- Sign-out revokes the current session only; "sign out everywhere" is a later route over `RevokeAllSessions`.
- `Can` needs the organization: the guard takes it from a path parameter or the single active organization; a request naming an organization the caller has no membership in is 403, not 404 (no distinction).
- Rate limiting stays with the identity throttle (per identifier); abuse from one address is a known gap.

## Left to the builder
Exact JSON field names (snake_case, matching the draft OpenAPI style), status codes within the rules above, test layout.
