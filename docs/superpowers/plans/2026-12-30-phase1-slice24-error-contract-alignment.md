# Phase 1 slice 24: error contract alignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Routes answer service errors with the status and domain code of the contract's `x-domain-errors`, and a test keeps code and contract equal.

**Architecture:** One table in `httpapi` (error, status, code) drives `serviceFailure` and the hand-mapped reschedule court errors. Domain code goes into `error.code`; 404 stays the generic `NOT_FOUND`. A two-way test compares the table with the contract. No migration.

**Tech Stack:** Go 1.27.4, Fiber v3; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-30-phase1-slice24-error-contract-alignment-design.md` (approved 2026-12-30: the contract table is the authority for status, domain codes except on 404, service-level invalid input 400).

## Global Constraints

- No new dependency, DB role, toolchain change, architecture change, service or migration (if a test shows one is needed, stop and ask).
- Tests first and watched red; controls restored from backup copies, never `git checkout`; never claim a result without a run.
- Envelope unchanged: `{error: {code, message, field_errors, correlation_id}}`; message stays the generic text of the status; `field_errors` as today.
- Routes' own field validation (422 `VALIDATION_FAILED` with a field) is unchanged; only errors that come back from services change.
- Run Go tests with `-p 1`; env from `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh`; Docker CLI on PATH for `scripts/check.sh`; macOS `sed -i ''`.
- Docs: change record Extension 25 (approver name and end date blank; list every status change), pointer in the waiver file, backlog row, gate row, CHANGELOG, handoff `PHASE_1_SLICE_24_HANDOFF.md`.

## Review Focus

1. 404 bodies stay byte-identical for unknown, somebody-else's and other-organization ids on cancel, reschedule, refund and booking routes (no domain code on 404).
2. Each changed status is pinned by a test that names the old status as wrong: check-in window, reschedule notice, price differs, no cancellation policy, key reused: 422; self approval: 403 (requester approving, with the refund unchanged); court not bookable: 422 (unknown, hidden and other-organization courts give the same body); service invalid input: 400.
3. A mapped 409 or 422 carries its domain code and nothing else new (no ids, amounts or state in the body).
4. Reschedule court errors keep `field_errors: new_court_id` and add the domain code.
5. The two-way test fails when a code or status in the table or the contract is changed alone, and when a new `Err` in the scanned packages has neither a mapping nor a written reason.

---

### Task 1: The code table, domain codes, status changes

**Files:**
- Create: `backend/internal/platform/httpapi/domain_errors.go`
- Modify: `backend/internal/platform/httpapi/staff_routes.go` (`serviceFailure`, reschedule court errors), `backend/internal/platform/httpapi/errors.go` (writer for a code), existing tests that pin the old statuses
- Test: `backend/internal/platform/httpapi/domain_errors_integration_test.go`

**Interfaces:**
- Produces: `type domainError struct{ Err error; Status int; Code string }`; `var domainErrors []domainError` listing every error `serviceFailure` maps; `func writeDomainError(c fiber.Ctx, status int, code string, fields ...FieldError) error` (envelope as `writeError`, `code` replaced, generic message of the status); `serviceFailure(c, err)` looks up the table (first `errors.Is` match) and answers 404 entries with plain `writeError(c, 404)`.
- Table content (status, code from the contract unless noted): `booking.ErrCheckInNotConfigured` 409 `CHECK_IN_NOT_CONFIGURED`; `booking.ErrIdempotencyMismatch` 422 `IDEMPOTENCY_KEY_REUSED`; `booking.ErrInvalidInput` and `payment.ErrInvalidInput` 400 `INVALID_REQUEST`; `booking.ErrInvalidTransition` 409 `BOOKING_STATE_CONFLICT`; `booking.ErrNotCancellable` 409 `BOOKING_NOT_CANCELLABLE`; `booking.ErrNotFound`, `payment.ErrNotFound`, `player.ErrNotFound` 404 (generic body); `booking.ErrNotYetEnded` 409 `BOOKING_NOT_ENDED`; `booking.ErrOutsideCheckInWindow` 422 `OUTSIDE_CHECK_IN_WINDOW`; `booking.ErrPriceDiffers` 422 `RESCHEDULE_PRICE_DIFFERS`; `booking.ErrRescheduleLimit` 409 `RESCHEDULE_LIMIT_REACHED`; `booking.ErrRescheduleNotAllowed` 409 `RESCHEDULE_NOT_ALLOWED`; `booking.ErrRescheduleNotice` 422 `RESCHEDULE_NOTICE_TOO_SHORT`; `booking.ErrWindowStillOpen` 409 `CHECK_IN_WINDOW_OPEN`; `booking.ErrWrongVenue` 422 `RESCHEDULE_WRONG_VENUE`; `occupancy.ErrCourtNotBookable` 422 `COURT_NOT_BOOKABLE`; `occupancy.ErrSlotUnavailable` 409 `BOOKING_SLOT_UNAVAILABLE`; `payment.ErrBookingNotPayable` 409 `BOOKING_NOT_PAYABLE`; `payment.ErrDuplicateSlip` 409 `DUPLICATE_SLIP`; `payment.ErrHoldExpired` 409 `HOLD_EXPIRED`; `payment.ErrNoCancellationPolicy` 422 `REFUND_NEEDS_MANUAL_DECISION`; `payment.ErrNotPending` 409 `PAYMENT_NOT_PENDING`; `payment.ErrOverRefund` 409 `REFUND_EXCEEDS_PAID`; `payment.ErrRefundState` 409 `REFUND_STATE_CONFLICT`; `payment.ErrSelfApproval` 403 `SELF_APPROVAL_FORBIDDEN`; `player.ErrTooManyHolds` 409 `TOO_MANY_HOLDS` (new in the contract); `occupancy.ErrSourceConflict` stays an internal 409 without a contract entry (generic body, as today); occupancy `*PolicyError` keeps its 422 field error.

- [ ] **Step 1: Write failing tests** (one per Review Focus 1 to 4; reuse the existing worlds): `TestDomainErrors_NotFoundBodiesStayIdentical` (unknown, other player's, other organization's id on cancel, reschedule, refund approve; bodies equal and code `NOT_FOUND`); `TestDomainErrors_CheckInWindowIs422WithItsCode`; `TestDomainErrors_RescheduleNoticePriceAndCourtAre422WithCodes` (notice, price differs, wrong venue with `new_court_id`, unknown court with `new_court_id` and the same body as an other-organization court); `TestDomainErrors_LimitSlotAndNotAllowedAre409WithCodes`; `TestDomainErrors_SelfApprovalIs403AndTheRefundIsUnchanged`; `TestDomainErrors_HoldOnUnknownCourtIs422`; `TestDomainErrors_NoCancellationPolicyIs422` and `TestDomainErrors_KeyReusedIs422` (use the existing fixtures that reach these errors, or a service stub at the route boundary if none does, and say so in the ledger); `TestDomainErrors_TooManyHoldsIs409WithItsCode`; `TestDomainErrors_BodiesCarryNothingElse` (the body of a mapped error has exactly the four envelope keys and `field_errors` empty unless a court field applies).
- [ ] **Step 2: Run, expect failures.** `go test -p 1 ./internal/platform/httpapi -run DomainErrors`. Expected: FAIL on statuses and codes.
- [ ] **Step 3: Implement** the table, `writeDomainError`, the new `serviceFailure`, and the reschedule court errors through the table with `new_court_id`. Update the existing tests that pin old statuses (check-in window, self approval, reschedule notice and price, hold on unknown court); list each in the ledger.
- [ ] **Step 4: Run the package.** `go test -race -p 1 ./internal/platform/httpapi ./internal/player -count=1`. Expected: ok.
- [ ] **Step 5: Negative controls (each fails a named test, then restore):** a domain code on the 404 branch; self approval left at 409; court not bookable left at 404; invalid input left at 422; the code table missing `player.ErrTooManyHolds`; reschedule court error without the field.

### Task 2: Two-way contract test, contract entry, docs and gate

**Files:**
- Modify: `contracts/openapi/openapi-v1.json` (`x-domain-errors`: add `player.ErrTooManyHolds`, 409 `TOO_MANY_HOLDS`; add the `player` package's other errors only if the scan needs them), `backend/internal/contract/contract_test.go` (scan `player`, `internal` list entry for aliases)
- Create: `backend/internal/platform/httpapi/domain_errors_contract_test.go`
- Docs: change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-30-phase-1-slice-24-waiver-extension.md` and pointer in `2026-11-30-phase-1-entry-gates-waiver.md`, `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `PHASE_1_SLICE_24_HANDOFF.md`

**Interfaces:**
- Consumes: `domainErrors` from Task 1; `contracts/openapi/openapi-v1.json`.
- Produces: `TestDomainErrors_TableEqualsContract`: for every table entry the contract has the same status and code (404 entries: same status, code may differ and is documented), every contract entry is in the table or in a written `notServedOverHTTP` map with a reason (the contract test's `internal` entries and `refund.ErrNoPolicy`, `pricing.*`, `availability.ErrInvalidDate`, `report.*` as they are today), and no code appears twice.

- [ ] **Step 1: Write the failing test** `TestDomainErrors_TableEqualsContract` and the contract-test change (scan `player`); run `go test -p 1 ./internal/platform/httpapi ./internal/contract -run 'TableEqualsContract|EveryDomainError'`. Expected: FAIL (`player.ErrTooManyHolds` unmapped in the contract).
- [ ] **Step 2: Add the contract entry** and fix the table or the test fixtures until both pass; expected: ok.
- [ ] **Step 3: Controls:** change a status in the table only; a code in the contract only; delete a table entry; add a new `Err` in a scanned package without a mapping or reason (temporary file, removed). Each must fail a named test; restore from backups.
- [ ] **Step 4: Documents** with the real numbers from the runs; rulings to record: contract table is the authority; 404 stays generic and why; invalid input 400; each status change listed; clients that matched on `CONFLICT` for these errors must use the domain code (none exist yet); the contract's 404 codes are descriptive only.
- [ ] **Step 5: Full gate.** `bash scripts/check.sh` expects exit 0; `go test -race -p 1 -count=1 -v ./...` expects 0 failed, 0 skipped (baseline 481 top-level passed); SQL files 18; `go test -race -p 1 ./internal/platform/httpapi -count=5` ok. Self-review (no subagent unless asked), state it in the handoff, then wrap up and wait for "commit สไลซ์ 24".

## Self-review

- Spec coverage: goal 1 and 2 in Task 1; goal 3 in Task 2; goal 4 in Task 1 step 3 and the change record; anti-goals are Review Focus 1 and 3; the three owner answers map to Task 1 (statuses, codes, 404 generic, invalid input 400).
- Types: `domainErrors`, `writeDomainError`, `serviceFailure` and the test names are used identically in both tasks.
- Proportion: signatures, tables and test names only.
