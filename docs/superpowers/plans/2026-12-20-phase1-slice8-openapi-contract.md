# Phase 1 Slice 8 (Troops): OpenAPI Contract Draft for the Booking Lifecycle — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A reviewable OpenAPI 3.1 draft of the booking-lifecycle API (hold, pay by slip, verify, cancel, reschedule, check-in, complete, no-show, refunds, probes) that is kept honest by tests: it matches the running probes and error envelope, the booking status set, and it maps every domain error the services can return to an HTTP status and code.

**Architecture:** One contract file `contracts/openapi/openapi-v1.json` (JSON, so the Go standard library can parse it; see Global Constraints). A new test-only package `internal/contract` loads it and checks structure, references, the error envelope, drift against `httpapi` routes and `booking` statuses, and error coverage by scanning the services' `Err*` variables with `go/parser`. No endpoints are implemented: every path outside `/healthz` and `/readyz` carries `x-implemented: false`.

**Tech Stack:** Go 1.27.4 standard library only (`encoding/json`, `go/parser`). **No new dependencies.**

**Spec:** `docs/API/API_CONTRACT_STANDARDS.md` (standards, error envelope, money, idempotency, pagination, checklist), `docs/REQUIREMENTS/T1-REQ-005` and `T1-REQ-007` section 10 (endpoints), `docs/BACKLOG` item 12 in `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/SECURITY/` threat model for what must not be exposed, BR-004, BR-006.

## Global Constraints

- Waiver: an eighth extension record (Task 1). The contract is a **proposal**: no requirement is approved, the endpoint map in the standards is itself "initial proposal", and DR-04 (identity, bearer or session) is open, so the security scheme is declared as a placeholder and says so.
- JSON, not YAML: `contracts/openapi/README.md` says `openapi-v1.yaml`, but parsing YAML needs a new dependency, which needs approval. This plan uses `openapi-v1.json` and records the deviation; converting later is mechanical.
- No new dependency, no code generator, no generated client (item 12's "generated client check" is not done and is said so), no migration, no HTTP handler, no toolchain change. `.env` never printed or committed.
- Shapes follow the standards exactly: base path `/api/v1`; timestamps ISO-8601 with offset (`format: date-time`); money `{ "amount_minor": integer, "currency": "THB" }`; the error envelope `{error:{code,message,field_errors,correlation_id}}`; mutating booking and payment endpoints accept an `Idempotency-Key` header; responses never carry stack traces, provider secrets, slip hashes or bank transfer references.
- Domain errors map to statuses by one table inside the contract (`x-domain-errors`): validation 400 or 422, not found 404, state conflicts 409, policy refusals 422 or 409 as decided in the table, self-approval 403. These are proposals for the API review.
- The actor is not a request field: it comes from the (future) authenticated identity. The contract must not let a client name the actor or the organization in a body.
- Tests proving an AC carry `// @T1-AC-nnn`. Results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.

## Review Focus

- A domain error added to a service later with no contract mapping fails the build (the scan finds it).
- A contract schema whose booking status list drifts from `booking` fails the build.
- A path marked implemented that the app does not serve, or a served public route missing from the contract, fails the build.
- No request body schema contains `actor_id`, `user_id` of the acting staff member, or `organization_id`; no response schema contains `slip_sha256`, `slip_ref`, `transfer_ref`, `password`, `secret` or `token`.
- Every mutating `POST` under `/bookings`, `/payment-intents`, `/payments`, `/refunds` declares `Idempotency-Key` and a 409/422 error response, and every operation references the shared error response.
- The error envelope schema equals what `httpapi.ErrorBody` actually marshals.

## Task 1: Change record and contract notes (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-20-phase-1-slice-8-waiver-extension.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer "Extension 9"), `contracts/openapi/README.md` (one paragraph: the draft is JSON for now and why)

- [ ] **Step 1:** Write the change record in the format of slice 7: scope (contract draft and its tests), waived gates (REQ approvals, DR-04, API review), not built (handlers, auth, generated client, YAML, pagination and search endpoints, webhooks file, admin file), approver and end date blank.
- [ ] **Step 2:** Add the README paragraph and the pointer. Run `bash scripts/check-traceability`. Expected: `traceability check passed`.

## Task 2: Contract and contract tests

**Files:**
- Create: `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go`
- Modify: `backend/internal/booking/state.go` (add `func Statuses() []Status`, the eleven statuses in a fixed order, used by the drift test and nothing else yet)
- Test: `backend/internal/contract/contract_test.go`

**Interfaces:**
- Produces: `booking.Statuses() []Status`.
- Consumes: `httpapi.New(httpapi.Options{...})` and `app.GetRoutes()` for the served routes; `httpapi.ErrorBody`; the `Err*` variables of packages `booking`, `payment`, `refund`, `occupancy`, `pricing`, `cancellation` (read as source).

Operations in the contract (all under `/api/v1` unless noted; `POST` unless noted):
`/booking-holds` (create a hold from court and interval; returns the booking and quote), `GET /bookings/{id}`, `/bookings/{id}/cancel`, `/bookings/{id}/reschedule`, `/bookings/{id}/check-in`, `/bookings/{id}/complete`, `/bookings/{id}/no-show`, `/payment-intents` (create for a booking), `/payment-intents/{id}/slip` (submit slip reference and hash, a request only), `/payments/{id}/verify`, `/payments/{id}/reject`, `/refunds/{id}/approve`, `/refunds/{id}/reject`, `/refunds/{id}/complete`; unversioned `GET /healthz`, `GET /readyz` (these two are implemented).

- [ ] **Step 1: Failing tests** (all in `contract_test.go`; the file does not exist, so the package fails to build):
  `TestContract_ParsesAndReferencesResolve` (OpenAPI 3.1, every `$ref` resolves, `operationId` unique and set);
  `TestContract_ErrorEnvelopeMatchesHttpapi` (`@T1-AC-143`: marshal `httpapi.ErrorBody` and compare its keys with the schema's required properties);
  `TestContract_EveryOperationReferencesTheSharedErrorResponse`;
  `TestContract_MutatingEndpointsDeclareIdempotencyKey`;
  `TestContract_StatusEnumEqualsBookingStatuses`;
  `TestContract_ImplementedPathsAreServedAndServedPublicRoutesAreDocumented` (`/metrics` excluded: internal);
  `TestContract_EveryDomainErrorHasAMapping` (scan; each `Err*` is in `x-domain-errors` with a status and a code, or in the test's explicit internal list with a reason such as `ledger` and `database` errors that never reach a client);
  `TestContract_NoActorOrTenantInRequestsAndNoSecretsInResponses`;
  `TestContract_MoneyAndTimestampShapes` (money schema has `amount_minor` integer and `currency`; every `*_at`, `starts_at`, `ends_at` property is `date-time`).
- [ ] **Step 2:** Run `go test ./internal/contract/`. Expected: build failure, then after adding `booking.Statuses()` FAIL on the missing contract file.
- [ ] **Step 3:** Write the contract: info (title, version `0.1.0-draft`, description stating it is a proposal and that identity is undecided), servers (`/api/v1`), `components` (`ErrorBody`, `Money`, `Booking`, `BookingStatus`, request and result schemas matching the Go input and result structs, the shared `Error` responses, `Idempotency-Key` parameter, `bearerAuth` placeholder), the paths above, and `x-domain-errors` mapping every scanned error (name → `{status, code}`) with the table decided in this task, for example `occupancy.ErrSlotUnavailable → 409 BOOKING_SLOT_UNAVAILABLE`, `payment.ErrSelfApproval → 403 SELF_APPROVAL_FORBIDDEN`, `payment.ErrOverRefund → 409 REFUND_EXCEEDS_PAID`.
- [ ] **Step 4:** Run `go test -count=1 -race ./internal/contract/ ./internal/booking/`. Expected: pass.
- [ ] **Step 5 (negative controls):** (a) add a new `ErrExample` variable to `payment` temporarily: the mapping test must fail; remove. (b) remove one status from the contract enum: the status test must fail; restore. (c) mark `/readyz` as `x-implemented: false`... or rename a served route in the contract: the drift test must fail; restore. Record each outcome honestly, including one that does not discriminate.

## Task 3: Handoff and final check

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_8_HANDOFF.md`
- Modify: `docs/OPERATIONS/PHASE_1_BACKLOG.md` (item 12 row), `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md` (only if an API-standards row exists; otherwise note it in the handoff), `CHANGELOG.md`, `docs/API/API_CONTRACT_STANDARDS.md` (one note pointing to the draft and listing where the proposal differs from the standards' endpoint map)

- [ ] **Step 1:** Write the handoff: contents, real counts, negative-control results, the endpoint differences from the standards (`/bookings/{id}/confirm` does not exist because confirmation is a result of slip verification; refunds live under `/refunds/{id}`, not `/payments/{id}/refunds`; extra actions `reschedule`, `complete`, `no-show`), rulings (JSON instead of YAML, status and code table, actor and tenant never in bodies, `Statuses()` added), not built (handlers, authentication, authorization, generated client, pagination, search and availability, webhooks and admin files, rate limits), and decisions that force rework (DR-04, API review, whether staff and customer actions share paths).
- [ ] **Step 2:** Update the backlog, gate status, CHANGELOG and the standards note.
- [ ] **Step 3:** Run `bash scripts/check.sh`. Expected: exit 0; report real counts (baseline: 221 Go tests, 12 SQL files).
