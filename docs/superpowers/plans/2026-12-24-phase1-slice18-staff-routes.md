# Phase 1 slice 18: staff routes behind the function guard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose the staff half of the booking lifecycle (availability, daily report, slip verify and reject, check-in, complete, no-show) over HTTP, every route behind `Authenticator` and a resource-scoped `RequireFunction`.

**Architecture:** In `backend/internal/platform/httpapi`: a resource resolver turns a path id into (organization, venue) inside the caller's tenant transaction; a guard variant uses it (404 plus a denial event when the resource is invisible, 403 plus an event when the function is missing); thin handlers call the existing services with the authenticated user as actor.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL. No new dependency, migration or role.

**Spec:** `docs/superpowers/specs/2026-12-24-phase1-slice18-staff-routes-design.md`

## Global Constraints
- Every route: `Authenticator` first, then the guard; no route without it.
- Functions: availability `bookings.view`; report `reports.view`; slip verify, slip reject, no-show `bookings.manage`; check-in, complete `checkin`.
- Resource invisible to the caller (other organization or unknown id): 404 with the standard envelope, same body for both, plus one `authz.denied` event. Visible but function missing: 403 plus one event. Allowed: no event.
- The actor given to services is the authenticated user id; never read from the body. `now` is the server clock (`AuthOptions.Now`).
- POST bodies: strict JSON as in slice 17 (`decodeBody`); `Idempotency-Key` header required, 8 to 128 characters, else 400; the key is not stored.
- Error mapping: not found 404; state conflict 409; validation 422; malformed request 400; anything unexpected the generic 500. Never put internal error text in a response.
- Request correlation id must reach audit events written by the services (`correlation.With` on the context handed to services).
- Never commit or open a PR until the user asks.

## Review Focus
1. A member of organization A requests a booking, court, venue or payment id of organization B: 404, byte-identical to an unknown uuid, and one denial event.
2. Staff holding `checkin` but not `bookings.manage` calls verify, reject, no-show: 403; holding `bookings.manage` but not `checkin` calls check-in: 403.
3. Repeating verify, check-in, complete, reject with a new `Idempotency-Key` after success: no second ledger entry, no second audit event, a stable 200.
4. `date` missing, malformed or impossible (`2026-02-30`) on both GET routes: 422, not 500.
5. Verify with `received.currency` different from the payment's, a negative or zero amount, or a string amount: 422 or 400, no state change.

## File structure
- Create `backend/internal/platform/httpapi/resolve.go`: `Resolver`, resolvers for court, venue, booking and payment, and `RequireFunctionFor`.
- Create `backend/internal/platform/httpapi/staff_routes.go`: the seven handlers and `registerStaffRoutes`.
- Modify `server.go` (register under `opts.Auth`, metrics route allowlist), `guard.go` (share the denial writer), `contracts/openapi/openapi-v1.json`.
- Tests: `resolve_integration_test.go`, `staff_routes_integration_test.go`.

---

### Task 1: Resolvers and `RequireFunctionFor`

**Files:** Create `resolve.go`, `resolve_integration_test.go`; modify `guard.go` (extract the denial writer so both guards use it).

**Interfaces:**
- Produces: `type Resolver func(ctx context.Context, tx pgx.Tx, id string) (organizationID, venueID string, found bool, err error)`; `func CourtResolver() Resolver`, `VenueResolver()`, `BookingResolver()`, `PaymentResolver()` (payment resolves through its booking's court venue); `func RequireFunctionFor(a *AuthOptions, function string, param string, r Resolver) fiber.Handler` where `param` is the path parameter holding the id.
- Consumes: `membership.Can`, `PrincipalOf`, `WithTenantTx`, `recordDenial` from slice 17.

- [ ] **Step 1: Write failing tests** with a throwaway route per resolver, over fixtures of organization A (two venues) and B: `TestResolve_ReturnsOrgAndVenueForVisibleResources`; `TestRequireFunctionFor_InvisibleResourceIs404WithAnEvent` (Review Focus 1, all four resource kinds, unknown uuid, malformed id; bodies identical modulo correlation id; event count +1 each); `TestRequireFunctionFor_MissingFunctionIs403WithAnEvent`; `TestRequireFunctionFor_AllowedWritesNoEvent`.
- [ ] **Step 2: Run** `go test -p 1 ./internal/platform/httpapi -run 'Resolve|RequireFunctionFor' -count=1`. Expected: FAIL (build: undefined `Resolver`).
- [ ] **Step 3: Implement** the resolvers as single-row queries inside the tenant transaction (RLS hides other organizations) and the guard: resolve, then `Can`; not found writes the event with empty organization and venue, returns 404; denied returns 403. A malformed id is "not found" without querying.
- [ ] **Step 4: Run** the same command, then the whole package. Expected: PASS.

### Task 2: Read routes

**Files:** Create `staff_routes.go` (read handlers), start `staff_routes_integration_test.go`; modify `server.go`.

**Interfaces:**
- Produces: `GET /api/v1/courts/:id/availability?date=` → 200 `availability.Grid` as JSON; `GET /api/v1/venues/:id/reports/daily?date=` → 200 `report.Report` as JSON (add `json` tags where the structs lack them, snake_case, matching the draft contract).
- Consumes: `availability.Day(ctx, tx, courtID, date, now)`, `report.Day(ctx, tx, venueID, date)`.

- [ ] **Step 1: Write failing tests:** `TestAvailability_OwnerManagerAndGrantedStaffSeeTheGrid`; `TestAvailability_StaffWithoutBookingsViewIs403`; `TestReport_NeedsReportsView`; `TestReads_BadDateIs422` (Review Focus 4: missing, `2026-13-01`, `2026-02-30`, `tomorrow`); `TestReport_OtherOrganizationsVenueIs404`.
- [ ] **Step 2: Run** with `-run 'Availability|Report|Reads'`. Expected: FAIL (404 from missing routes).
- [ ] **Step 3: Implement** handlers and registration; map `ErrInvalidDate` to 422, `ErrVenueNotFound` to 404.
- [ ] **Step 4: Run** and then the whole package. Expected: PASS.

### Task 3: Write routes

**Files:** Extend `staff_routes.go` and its test file.

**Interfaces:**
- Produces: `POST /api/v1/payments/:id/verify` `{received:{amount_minor,currency}}` → 200 `{outcome, booking_status}`; `POST /api/v1/payments/:id/reject` `{reason}` → 200; `POST /api/v1/bookings/:id/check-in` `{reason?}`, `/complete`, `/no-show` `{reason}` → 200 `{booking_id, status, changed}`. Helper `idempotencyKey(c) bool` writing the 400.
- Consumes: `payment.VerifySlip(ctx, tx, VerifyInput{PaymentID, VerifierID, ReceivedMinor, Now})`, `payment.RejectSlip(ctx, tx, paymentID, verifierID, reason)`, `booking.CheckIn|Complete|MarkNoShow(ctx, tx, LifecycleInput{BookingID, ActorID, Reason, Now})`.

- [ ] **Step 1: Write failing tests** (flows built through the services in a tenant transaction as a helper in the test file): `TestVerify_ConfirmsABookingAndAuditsTheUser` (200, status `confirmed`, audit actor is the caller, correlation id equals the response header); `TestVerify_WrongCurrencyOrAmountShapeIsRejected` (Review Focus 5); `TestVerifyAndRejectNeedBookingsManage` and `TestCheckInAndCompleteNeedCheckin` (Review Focus 2, 403 plus event, no state change); `TestRepeatedWritesAreStable` (Review Focus 3); `TestLifecycleErrorsMap409And422` (check-in outside the window 409, no-show before window closes 409, invalid transition 409); `TestWrites_RequireAnIdempotencyKey` (missing, 7 chars, 129 chars: 400 and nothing changed); `TestWrites_OtherOrganizationIs404` (Review Focus 1 for the write routes, no state change).
- [ ] **Step 2: Run** with `-run 'Verify|Reject|CheckIn|Complete|NoShow|Lifecycle|Writes|Repeated'`. Expected: FAIL (404).
- [ ] **Step 3: Implement** the handlers inside `WithTenantTx` on a context carrying the correlation id; map `payment.ErrNotFound`/`booking.ErrNotFound` 404, `ErrNotPending`, `ErrInvalidTransition`, the window errors and `ErrHoldExpired` 409, `ErrInvalidInput` 422.
- [ ] **Step 4: Run** the same command, then the whole package. Expected: PASS.
- [ ] **Step 5: Negative controls** (each must fail named tests, then restore): a route registered without its guard; guard function swapped between routes; actor taken from the body; verify ignoring currency; resolver skipping the tenant transaction (using the owner pool is not possible in tests, so use a resolver that returns a fixed venue); correlation id dropped from the context.

### Task 4: Contract, docs, gate

**Files:** Modify `contracts/openapi/openapi-v1.json` (auth paths, differences found; keep its tests green), create `docs/OPERATIONS/PHASE_1_SLICE_18_HANDOFF.md` and `CHANGE_RECORDS/2026-12-24-phase-1-slice-18-waiver-extension.md` ("Extension 19"); modify the waiver pointer line, `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `AUTHORIZATION_MATRIX.md` (status line: which routes enforce which function).

- [ ] **Step 1:** update the contract and run its tests (`go test ./internal/contract`). Expected: PASS.
- [ ] **Step 2:** write the handoff with real counts, the controls, the idempotency-key gap, the `bookings.manage` ruling for slip verification and what was not verified (real client, proxy, other tenants' timing differences).
- [ ] **Step 3:** `bash scripts/check.sh` Expected: exit 0; `go test -race -p 1 -count=1 -v ./...` Expected: exit 0, record passed, failed and skipped counts (baseline 370); `go test -race -p 1 ./internal/platform/httpapi -count=5` Expected: ok.
