# Phase 1 slice 17: HTTP authentication and authorization Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put identity and memberships behind HTTP: Bearer middleware, auth routes, a per-route function guard, and security events for refused attempts.

**Architecture:** All code in `backend/internal/platform/httpapi` (new files `auth.go`, `auth_routes.go`, `guard.go`) calling `internal/identity` and `internal/membership`; domain packages stay free of HTTP. Enabled by a new `Options.Auth` field; absent means no auth routes (existing tests unchanged).

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-24-phase1-slice17-http-auth-design.md`

## Global Constraints
- Bearer header only: no cookies, no CORS.
- 401 for every missing, malformed, unknown, expired or revoked token, with one identical body; 403 for authenticated but not permitted; the existing error envelope and correlation id; internal error text never returned.
- No token, password, code or request body in a log line, event or error.
- Register routes are enabled only when a `identity.Channel` is supplied; `cmd/api` supplies `identity.NewLocalSink(cfg.AppEnv)` and registers no register routes when that returns `ErrNotLocal`.
- No new dependency, database role, migration or external service. Unauthenticated failures are not stored (metrics only); authenticated denials are stored as `security_events` kind `authz.denied`.
- Never commit or open a PR until the user asks.

## Review Focus
1. Header variants: `bearer x`, `Bearer` with no token, two spaces, `Basic ...`, a very long value, repeated header: all 401, none 500 or 200.
2. A token valid for user A used with an organization id of B (path param): 403, no data.
3. Sign-in with unknown identifier vs wrong password: byte-identical response bodies except correlation id.
4. Registration for an already registered identifier: same response as a new one.
5. A revoked session's token on the very next request: 401.

## File structure
- Create `backend/internal/platform/httpapi/auth.go`: `AuthOptions`, `Authenticator` middleware, context accessors `PrincipalOf(c)`, `TenantOf(c)`, `WithTenantTx(c, fn)`.
- Create `backend/internal/platform/httpapi/auth_routes.go`: the six routes.
- Create `backend/internal/platform/httpapi/guard.go`: `RequireFunction`, denial event writer.
- Modify `errors.go` (new status codes), `server.go` (`Options.Auth`, route registration, metrics route allowlist), `cmd/api/main.go` (wiring).
- Tests: `auth_integration_test.go`, `guard_integration_test.go` in package `httpapi`.

---

### Task 1: Authenticator middleware and `GET /api/v1/me`

**Files:** Create `auth.go`, `auth_integration_test.go`; Modify `errors.go`, `server.go`.

**Interfaces:**
- Produces: `type AuthOptions struct { Pool *database.Pool; Identity identity.Config; Channel identity.Channel; Now func() time.Time }`; `Options.Auth *AuthOptions`; `func PrincipalOf(c fiber.Ctx) (identity.Principal, bool)`; `func TenantOf(c fiber.Ctx) (database.TenantContext, bool)`; `func WithTenantTx(c fiber.Ctx, a *AuthOptions, fn func(tx pgx.Tx) error) error`. `errors.go` gains 401 `UNAUTHENTICATED`, 403 `FORBIDDEN`, 429 `TOO_MANY_REQUESTS` mapped in `statusCode`.
- Consumes: `identity.Authenticate(ctx, db, now, access) (Principal, error)`, `membership.TenantContextFor(ctx, pool, userID, now)`.

- [ ] **Step 1: Write the failing tests** in `auth_integration_test.go` (uses `testdb.Setup`, seeds a user via `identity` register/sign-in with `PBKDF2Iterations = 1000`, a membership via `env.Owner`): `TestMe_ReturnsUserAndActiveOrganizations` (200, user id, `organizations` = [OrgA]); `TestAuthenticator_EveryBadHeaderIsTheSame401` (table over the variants in Review Focus 1 plus unknown token, expired token via now func, revoked session; assert status 401 and identical body modulo `correlation_id`); `TestAuthenticator_RevocationAppliesOnTheNextRequest` (sign out through the service, same token → 401); `TestMe_DisabledUserIs401`.
- [ ] **Step 2: Run** `go test -p 1 ./internal/platform/httpapi -run 'Me|Authenticator' -count=1`. Expected: FAIL (build: undefined `AuthOptions`).
- [ ] **Step 3: Implement** the middleware: parse `Authorization` exactly as `Bearer <token>` (case-sensitive scheme, single space, non-empty, ≤ 512 bytes), call `Authenticate`, then `TenantContextFor`; any failure → `writeError(c, 401)`; store principal and tenant context with `c.Locals`. Register `GET /api/v1/me` behind it returning `{"user_id", "organizations": [...]}`. Add the three status codes. Add the new route patterns to the metrics allowlist.
- [ ] **Step 4: Run** the same command. Expected: PASS. Then run the whole `httpapi` package: PASS.

### Task 2: Auth routes

**Files:** Create `auth_routes.go`; extend `auth_integration_test.go`.

**Interfaces:**
- Produces: `POST /api/v1/auth/register` `{identifier, password}` → 202 always (same body whether or not the identifier exists); `POST /api/v1/auth/register/verify` `{identifier, code}` → 201 `{user_id}`; `POST /api/v1/auth/sign-in` `{identifier, password, device}` → 200 `{access, refresh, access_expires_at, refresh_expires_at}`; `POST /api/v1/auth/refresh` `{refresh}` → same body; `POST /api/v1/auth/sign-out` (needs Bearer) → 204.
- Consumes: `identity.StartRegistration`, `CompleteRegistration`, `SignIn`, `Refresh`, `SignOut`. `source` for sign-in is the peer address truncated to /24 (IPv4) or /48 (IPv6), never a proxy header.

- [ ] **Step 1: Write the failing tests:** `TestRegisterThenVerifyThenSignInThenMe` (end to end through `app.Test` with the `LocalSink`); `TestRegister_ExistingIdentifierLooksTheSame` (Review Focus 4); `TestSignIn_UnknownAndWrongPasswordAreIdentical` (3); `TestSignIn_ThrottledIs429AfterThreshold` (config threshold lowered); `TestRefresh_RotatesAndReuseIs401`; `TestSignOut_RevokesOnlyThatSession` (two sign-ins, one token still works); `TestAuthRoutes_BadJSONAndOversizedBodiesAre400` (no body echoed); `TestAuthRoutes_AbsentWithoutChannel` (register routes 404 when `Channel` is nil, sign-in still present); `TestAuthRoutes_NothingSecretInTheLog` (capture the logger output across all calls, assert no password, code or token substring).
- [ ] **Step 2: Run** with `-run 'Register|SignIn|Refresh|SignOut|AuthRoutes'`. Expected: FAIL (routes absent, 404).
- [ ] **Step 3: Implement** the handlers: strict JSON decode (unknown fields rejected), map `ErrInvalidIdentifier`/`ErrWeakPassword` to 400 with `field_errors`, `ErrInvalidCode` to 400, `ErrInvalidCredentials` and `ErrInvalidSession` to 401 (the same envelope as the middleware), `ErrThrottled` to 429, anything else to the generic 500 path.
- [ ] **Step 4: Run** the same command and then the whole package. Expected: PASS.

### Task 3: `RequireFunction` guard and denial events

**Files:** Create `guard.go`, `guard_integration_test.go`.

**Interfaces:**
- Produces: `func RequireFunction(a *AuthOptions, function string, scope func(c fiber.Ctx) (orgID, venueID string)) fiber.Handler` (runs after the Authenticator; calls `membership.Can` inside `Pool.WithTenantTx`; refusal → 403 and one `security_events` row with kind `authz.denied`, `user_id`, `session_id`, and `detail` = `{organization_id, venue_id, function, route, correlation_id}`). A scope that cannot be parsed as UUIDs is a refusal, not a 400, so nothing is revealed.
- Consumes: `membership.Can`, the principal from Task 1.

- [ ] **Step 1: Write the failing tests** with a throwaway route registered in the test (`GET /api/v1/test/orgs/:org/venues/:venue/bookings` guarded by `bookings.view`): `TestGuard_AllowsAnOwnerManagerAndGrantedStaff`; `TestGuard_RefusesWrongVenueWrongFunctionAndExpired` (each 403, one event per refusal, none for allowed); `TestGuard_OtherOrganizationInThePathIs403` (Review Focus 2); `TestGuard_DeniedEventHoldsNoSecrets` (detail keys exactly as listed; no token); `TestGuard_UnauthenticatedWritesNoEvent` (401, zero rows); `TestGuard_RevokedMembershipDeniesOnTheNextRequest`.
- [ ] **Step 2: Run** with `-run Guard`. Expected: FAIL (undefined `RequireFunction`).
- [ ] **Step 3: Implement** the guard and the event insert (separate transaction so the event commits although the request ends in 403).
- [ ] **Step 4: Run** the same command and then the whole package. Expected: PASS.
- [ ] **Step 5: Negative controls** (each must fail named tests, then restore): guard always allows; guard skips the organization from the path; event not written; event written for 401 too; middleware accepts lower-case `bearer`; revoked sessions accepted.

### Task 4: Wiring, docs and gate

**Files:** Modify `cmd/api/main.go`; create `docs/OPERATIONS/PHASE_1_SLICE_17_HANDOFF.md` and `CHANGE_RECORDS/2026-12-24-phase-1-slice-17-waiver-extension.md` ("Extension 18"); modify the waiver pointer line, `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `AUTHORIZATION_MATRIX.md` (status line), and the draft OpenAPI contract with the auth paths if its tests allow.

- [ ] **Step 1:** wire `Options.Auth` in `cmd/api/main.go` only when `DatabaseURL` is set; `NewLocalSink(cfg.AppEnv)` error `ErrNotLocal` leaves `Channel` nil and logs the fact once.
- [ ] **Step 2:** `go build ./... && go vet ./...`. Expected: no output.
- [ ] **Step 3:** write the handoff with real counts, negative controls and what was not verified (no browser or real-client test, no proxy deployment, IP throttle gap, denial-event flooding residual risk, no independent review).
- [ ] **Step 4:** `bash scripts/check.sh` Expected: exit 0 ("all local checks passed"); `go test -race -p 1 -count=1 -v ./...` Expected: exit 0, record passed, failed, skipped counts; `go test -race -p 1 ./internal/platform/httpapi -count=5` Expected: ok.
