# Phase 1 slice 18 (Troops): handoff note for review

**Status:** Draft, 2026-12-24, branch `phase1-slice18-staff-routes`, cut from the tip of `phase1-slice17-http-auth` (stacked; pull requests 10 to 18 are open). Change record: `CHANGE_RECORDS/2026-12-24-phase-1-slice-18-waiver-extension.md` (extension 19). Design and plan under `docs/superpowers/`.

**What this is not:** a player API or a reviewed permission system. No independent review.

## What was built
| Area | Files |
|---|---|
| Resolvers (court, venue, booking, payment to organization and venue) run in the caller's tenant transaction; `RequireFunctionFor`: invisible resource 404 plus one `authz.denied` event, visible but not permitted 403 plus event | `backend/internal/platform/httpapi/resolve.go` |
| Routes under `/api/v1`: `GET courts/:id/availability` (`bookings.view`), `GET venues/:id/reports/daily` (`reports.view`), `POST payments/:id/verify` and `/reject` (`bookings.manage`), `POST bookings/:id/check-in` and `/complete` (`checkin`), `POST bookings/:id/no-show` (`bookings.manage`) | `staff_routes.go` |
| Error codes 409 `CONFLICT`, 422 `VALIDATION_FAILED` | `errors.go` |
| Base path corrected from `/v1` to `/api/v1` for the slice 17 routes too | `server.go`, `auth*.go`, tests, docs |
| Contract: seven staff operations and the auth operations marked implemented, auth paths added, contract tests serve the app with auth | `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go` |
| 20 new tests in the httpapi package | `resolve_integration_test.go`, `staff_routes_integration_test.go`, `staff_helpers_integration_test.go` |

## Verified by actual runs (2026-12-24)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **390 passed, 0 failed, 0 skipped** (370 before; 20 new). The httpapi package passed `-race -count=5`.
- Negative controls, each failed the intended tests and was restored: writes registered without the guard; no-show guarded by `checkin`; check-in guarded by `bookings.view`; actor not the caller (audit actor test); currency check removed; correlation id dropped from the service context; idempotency key not required; invisible resource allowed; invisible resource answered 403; denial event not written.

## Process disclosure
Tests were written and seen failing before each part (resolvers: build failure; read routes: 404; write routes: 404). Two test mistakes of mine were fixed on the way (a staff member of one venue acting on the other venue, correctly refused; a slip hash too short for the service).

## Rulings made while building
1. **Base path `/api/v1`.** The standards document and the contract say `/api/v1`; slice 17 had built `/v1`. Corrected here, including the slice 17 documents (a deviation of mine, not a design choice).
2. Slip verification and rejection use `bookings.manage` (no payment-write function in the proposed catalogue).
3. `Idempotency-Key` required (8 to 128 characters) and not stored; the services are idempotent by state. A reused key with a different body is not detected: a known gap against the contract text.
4. Responses follow the contract: lifecycle routes return `{booking, changed}`, reject returns the payment intent, verify returns `{outcome, booking_status}`.
5. `received.currency` different from the payment's: 422. A zero or negative amount: 422. A missing `received`: 422. A string amount or unknown field: 400.
6. The contract test for mutating endpoints exempts `/auth/` (credential exchange, limited by the identity throttle, not an idempotency key); the success-response test accepts 202 and 204.
7. A denied or invisible request on a resource route stores the organization and venue it could resolve (empty when invisible), never the caller's raw input.

## Not built, not verified
Player routes, refunds, venue and court CRUD, pagination, rate limiting by address, MFA. No test with a real client or behind a proxy. Timing differences between "not found" and "forbidden" were not measured. The report and availability routes were exercised with small fixtures only. No independent review; start with `resolve.go` and the function mapping in `staff_routes.go`.

## Decisions that can force rework
A dedicated `payments.verify` function; whether `finance.view` should also open the report; the response shape of the lifecycle routes if the contract changes; how players will write bookings (separate decision, RLS).
