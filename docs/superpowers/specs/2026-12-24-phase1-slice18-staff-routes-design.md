# Phase 1 slice 18: staff routes behind the function guard (design)

Status: awaiting approval, 2026-12-24. Builds on slice 17 (HTTP authentication, `RequireFunction`) and the existing booking, payment, availability and report services. Backlog items 3 and 12; REQ-001 T1-AC-002, 003; draft contract `contracts/openapi/openapi-v1.json`.

## Intent and why
Slice 17 built the guard but no route uses it. This slice exposes the staff half of the booking lifecycle over HTTP, which exercises the guard on real resources and gives venue staff a usable API for the pilot (Troops). Players cannot book through the current permission model (row-level security lets only organization members write); that needs its own decision and slice.

## Routes (all `Authenticator` + resource scope + `RequireFunction`)
| Route | Function | Service |
|---|---|---|
| `GET /api/v1/courts/{id}/availability?date=YYYY-MM-DD` | `bookings.view` | `availability.Day` |
| `GET /api/v1/venues/{id}/reports/daily?date=YYYY-MM-DD` | `reports.view` | `report.Day` |
| `POST /api/v1/payments/{id}/verify` `{received:{amount_minor,currency}}` | `bookings.manage` (my call, below) | `payment.VerifySlip` |
| `POST /api/v1/payments/{id}/reject` `{reason}` | `bookings.manage` | `payment.RejectSlip` |
| `POST /api/v1/bookings/{id}/check-in` `{reason?}` | `checkin` | `booking.CheckIn` |
| `POST /api/v1/bookings/{id}/complete` | `checkin` | `booking.Complete` |
| `POST /api/v1/bookings/{id}/no-show` `{reason}` | `bookings.manage` | `booking.MarkNoShow` |

The actor passed to every service is the authenticated user, so audit events name the real person. `now` is the server clock.

## Goals
1. Resource ids in the path resolve to (organization, venue) with a lookup run inside the caller's tenant transaction. A resource the caller's organizations cannot see is **404**, indistinguishable from an unknown id, and still writes an `authz.denied` event (so cross-tenant probing is recorded). A visible resource where the caller lacks the function is **403** with the same event.
2. Responses follow the draft contract's shapes and error envelope; service errors map to 404, 409 (state conflict), 422 (validation) as the contract lists; unexpected errors stay the generic 500.
3. The correlation id of the request reaches the audit events of the service calls.
4. The draft OpenAPI file is updated where the implementation differs (the auth paths from slice 17 are added), and its existing tests stay green.

## Non-goals
Player routes (booking holds, payment intents, slips, cancel, reschedule), refunds, venue and court CRUD, a general idempotency-key store, pagination, rate limiting, MFA, organization creation.

## Anti-goals
A response, event or log that reveals whether a resource exists in another organization; any route without the guard; any service call that takes the actor from the request body.

## Constraints
No new dependency, migration, database role or service. Tests run against real PostgreSQL through `app.Test` with the slice 17 harness.

## Approaches considered
- **A. Resolve scope with a per-resource lookup inside the tenant transaction, then guard (chosen).** One small resolver per resource type, RLS does the cross-tenant hiding, the guard stays generic.
- B. Put the organization and venue in every path (`/orgs/{o}/venues/{v}/...`). Simple guard but breaks the draft contract and the clients' expectations; rejected.
- C. Guard inside each service. Mixes HTTP identity into domain packages; rejected.

## Decisions I made (correct me)
- **Slip verification and rejection use `bookings.manage`.** The ten-function catalogue (still proposed) has no payment-write function and `finance.view` reads only. If you want a dedicated `payments.verify`, that changes the catalogue and the matrix.
- `Idempotency-Key` (required by the contract on these POSTs) is validated for presence and length 8 to 128 but **not stored**: the services are already idempotent by state (a repeat returns the first outcome, `Changed=false` or `already_verified`). A reused key with a different body is not detected. This is a known gap against the contract, to be recorded in the handoff.
- `received.currency` must equal the payment's currency, else 422.
- Reports use `reports.view` only (the matrix also allows `finance.view`); widening later is cheap, narrowing is not.

## Left to the builder
Exact JSON field names beyond the contract, exact status per service error within the three above, test layout, the resolver query text.
