# Phase 1 slice 8 (Troops): handoff note for review

**Status:** Draft, written 2026-12-20 on branch `phase1-slice8-openapi-contract`. Built under `CHANGE_RECORDS/2026-12-20-phase-1-slice-8-waiver-extension.md`; every shape and code here is a proposal for the API review. Plan: `docs/superpowers/plans/2026-12-20-phase1-slice8-openapi-contract.md`. Nothing is committed yet.

**What this is not:** an API. No handler exists except the two probes; no authentication or authorization; no generated client. Item 12's "generated client check" is not done.

## What was built
| Area | Files |
|---|---|
| Draft OpenAPI 3.1 contract: 14 operations for the booking lifecycle (hold, read, cancel, reschedule, check-in, complete, no-show, payment intent, slip, verify, reject slip, approve/reject/complete refund) plus `/healthz` and `/readyz`; shared error response, `Idempotency-Key`, money and timestamp shapes, `x-domain-errors` (38 service errors mapped or listed as internal) | `contracts/openapi/openapi-v1.json` |
| Tests that keep it honest (9) | `backend/internal/contract/contract_test.go` |
| `booking.Statuses()` (the eleven statuses, fixed order) | `backend/internal/booking/state.go` |
| Notes | `contracts/openapi/README.md`, the change record |

## Verified by actual runs (2026-12-20)
- `bash scripts/check.sh` exit 0 (final run recorded in the session); `go test -race -p 1 -v ./...`: **230 passed, 0 failed, 0 skipped** (baseline 221; 9 new, all in `internal/contract`).
- RED first: the contract tests failed to build (`booking.Statuses` missing), then failed on the missing file, before the contract was written.
- Seven negative controls, each failed the intended test and was restored from a backup: a new `Err` variable in `payment` (mapping test), a status removed from the enum, `/readyz` renamed, `actor_id` added to a request, `slip_sha256` added to a response, `Idempotency-Key` removed from one operation, the envelope's `correlation_id` renamed.
- The contract file was generated once by a throwaway script and is hand-maintained from now on; the script is not in the repository.

## Not built, not verified
- Handlers, authentication and authorization (DR-04), tenant resolution, rate limits, pagination, availability, search, venue and court administration, price-rule and policy publication endpoints, refund creation outside cancellation (`RefundForException`), expiry sweeps, webhook and admin contract files, generated client, YAML.
- The contract is not validated by an OpenAPI validator (none is installed and none may be added without approval): the tests check the properties listed above, not full OpenAPI conformance. Request and response examples are absent. Required and optional fields were derived from the Go inputs by reading, not from a runtime check.
- No fresh-context review of this slice.

## Rulings made while building (proposals for the reviewer)
1. JSON instead of YAML (no dependency to parse YAML). The README of `contracts/openapi` still names YAML as the target.
2. Endpoints differ from the standards' proposal: no `/bookings/{id}/confirm` (confirmation is a result of slip verification); refund decisions are `/refunds/{id}/approve|reject|complete`, not `/payments/{id}/refunds`; added `reschedule`, `complete`, `no-show`; staff and customer actions share the `/bookings/{id}/...` paths, to be separated by authorization later.
3. The HTTP status and code table (`x-domain-errors`) is mine: 400 for malformed input, 404 not found, 403 for self-approval, 409 for state conflicts and double submissions, 422 for refusals under a rule (notice, price differs, outside window). The slot conflict is `409 BOOKING_SLOT_UNAVAILABLE`, the standards' own example.
4. Request bodies never carry the actor, the tenant or a user id; the future identity supplies them. `POST /booking-holds` therefore has no `user_id` although `booking.Create` takes one.
5. `Idempotency-Key` is required on every POST, including staff decisions, although only booking creation is idempotent by key in the service today; the other services are idempotent by state. A reviewer may prefer it optional there.
6. Refund completion takes `transfer_reference`; responses never echo it. `slip_sha256` and the slip reference are accepted on submission and never returned.
7. Internal errors are listed in the test with a reason (blackout, price-rule and policy administration, derived values, `occupancy.ErrSourceConflict`, `booking.ErrConfirmNeedsPayment`). Adding an endpoint for any of them means moving it into the mapping.
8. `/healthz` and `/readyz` are unversioned (path-level `servers: /`), as implemented; `/metrics` is deliberately not in the public contract.

## Decisions that can force rework
DR-04 (credentials, actor, tenant resolution), API review of paths and codes, YAML and a generator (needs dependency approval), whether `Idempotency-Key` applies to staff actions, how cancellation previews (`/bookings/{id}/cancellation-preview`) and quotes (`/quotes`) from the standards map to these operations.
