# Phase 1 slice 22: staff refund routes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Venue staff list the open refunds of their venue, approve or reject a request, and record the bank transfer, over HTTP.

**Architecture:** Thin routes over `payment.ApproveRefund`, `RejectRefund`, `CompleteRefund` with the existing `RequireFunctionFor` guard (`bookings.manage`) and a new `RefundResolver`; one read route in the same style as the daily report. No migration, no new function, no new role.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-28-phase1-slice22-refund-routes-design.md` (approved 2026-12-28: `bookings.manage` with no amount threshold, the approver may also complete, new read route).

## Global Constraints

- No new dependency, DB role, toolchain change, architecture change or external service; no migration expected (if a test shows one is needed, stop and ask).
- Tests first and watched red; every control restored; never claim a result without a run.
- API base `/api/v1`; unknown and other-organization refunds are the same 404 body; a visible refund without the function is 403; `Idempotency-Key` 8 to 128 chars (400 otherwise) on the three POSTs; body strict JSON ≤ 8 KiB.
- `reason` (reject) trimmed, 1 to 500 characters; `transfer_reference` trimmed, 1 to 200 characters (422 otherwise); the transfer reference never appears in a response, a log line or an audit event.
- Run Go tests with `-p 1`; env from `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh`; Docker CLI on PATH for `scripts/check.sh`; macOS `sed -i ''`; no literal password-like strings in tests; the tests keep restoring files from backups, never `git checkout`.
- Docs: change record Extension 23 (approver name and end date blank) plus pointer in the waiver file, backlog row, gate row, CHANGELOG, handoff `PHASE_1_SLICE_22_HANDOFF.md`, authorization matrix status line (DR-16 threshold not enforced).

## Review Focus

1. A staff member of another venue (same organization) or of another organization decides or lists refunds: 403 and 404 respectively, nothing written; probing writes one denial event, as slice 18 does.
2. The requester cannot decide their own request (a staff member who is also the booking's player): 409, status unchanged.
3. Two parallel completes of one approved refund: one ledger transaction, one `completed` row, both answers 200.
4. The transfer reference: not in the response, not in the audit event, not in the captured logs, also when completion fails.
5. List: only the venue's refunds, no user ids or transfer reference, newest request first, status filter validated (unknown value 422), at most 100 items.

---

### Task 1: Resolver and the three decision routes

**Files:**
- Modify: `backend/internal/platform/httpapi/resolve.go` (add `RefundResolver`), `backend/internal/platform/httpapi/staff_routes.go` (three routes, error mapping)
- Test: `backend/internal/platform/httpapi/refund_routes_integration_test.go`, resolver case in `resolve_integration_test.go`

**Interfaces:**
- Consumes: `payment.ApproveRefund(ctx, tx, refundID, approverID, now) error`, `RejectRefund(ctx, tx, refundID, approverID, reason, now) error`, `CompleteRefund(ctx, tx, refundID, staffID, transferRef, now) error`; `RequireFunctionFor`, `WithTenantTx`, `idempotencyKey`, `decodeBody`, `writeFieldErrorStatus`, `serviceFailure`; harness `newStaffWorld`, `postKey`, `w.confirm`; a refund can be made in tests with `payment.CancelBooking` (initiator customer, requester = the customer) on a confirmed booking.
- Produces: `func RefundResolver() Resolver` (refund id → organization, venue through its booking); routes `POST /api/v1/refunds/:id/approve`, `/reject`, `/complete`, each 200 `{refund_id, status}`; `ErrSelfApproval`, `ErrRefundState`, `ErrOverRefund` mapped to 409 (check `serviceFailure` first: `ErrOverRefund` is already mapped, add the others).

- [ ] **Step 1: Write failing route tests** (compile or status failures): `TestRefundRoutes_ApproveThenCompleteLedgersOnceAndAudits` (requested to approved to completed; ledger transaction count for the refund is 1; audit events `refund.approve` and `refund.complete` carry the staff user); `TestRefundRoutes_RejectNeedsAReasonAndFreesThePayment` (empty and 501-character reason 422; reject sets status `rejected`); `TestRefundRoutes_TheRequesterCannotDecide` (staff who is also the booking's player: 409); `TestRefundRoutes_WrongStateIs409` (complete a requested one, approve an approved one, reject a completed one); `TestRefundRoutes_CompleteRepeatIs200AndPostsOnce`; `TestRefundRoutes_ParallelCompletesPostOnce` (8 requests); `TestRefundRoutes_OtherVenueAndOtherOrganizationAreRefused` (403 for a staff member of the other venue, 404 for another organization's staff, unknown and malformed ids 404 with equal bodies; nothing written); `TestRefundRoutes_NeedsTheFunctionAndAKey` (staff without `bookings.manage` 403; missing, short, long key 400; no token 401); `TestRefundRoutes_BodiesAreStrict` (unknown fields, trailing data 400; reference empty or 201 characters 422); `TestRefundRoutes_TheTransferReferenceStaysOut` (a distinctive reference is absent from the response, from every audit event of the refund and from the logs captured by the harness, on success and on a failing completion).
- [ ] **Step 2: Run, expect failures.** `go test -p 1 ./internal/platform/httpapi -run RefundRoutes`.
- [ ] **Step 3: Implement the resolver and routes**; reuse the guard pattern of `paymentGuard`; map the new errors. Answers carry only `refund_id` and the refund's status after the call (read it in the same transaction).
- [ ] **Step 4: Run the package.** `go test -race -p 1 ./internal/platform/httpapi -count=1`. Expected: ok.
- [ ] **Step 5: Negative controls (each fails a named test, then restore from a backup):** guard removed from one route; requester check bypassed by passing another id as the decider; reference written into the response; key check removed from `complete`; resolver returns the venue of another booking; `ErrSelfApproval` unmapped.

### Task 2: List route and contract

**Files:**
- Modify: `backend/internal/platform/httpapi/staff_routes.go` (GET route), `contracts/openapi/openapi-v1.json` (three operations implemented, new `listVenueRefunds` with `Refund` schema and `status` query parameter), `backend/internal/contract/contract_test.go` if it lists served operations
- Test: `backend/internal/platform/httpapi/refund_list_integration_test.go`

**Interfaces:**
- Consumes: Task 1 helpers; `RequireFunctionFor(a, "bookings.manage", "id", VenueResolver())`.
- Produces: `GET /api/v1/venues/:id/refunds?status=`; 200 `{"items": [...]}` with each item `refund_id`, `booking_id`, `status`, `kind`, `initiator`, `amount {amount_minor, currency}`, `percent`, `explanation`, `reason`, `requested_at`, and when present `decided_at`, `rejection_reason`, `completed_at`; default filter `requested` and `approved`; `status` one of the four values else 422 (`status`, `invalid`); order `requested_at` descending then id; at most 100 items.

- [ ] **Step 1: Write failing tests:** `TestRefundList_ShowsOnlyTheVenuesOpenRefundsNewestFirst`; `TestRefundList_StatusFilterAndValidation`; `TestRefundList_HidesIdentitiesAndTheTransferReference` (no user id, requester id, organization id or reference in the body, also for completed refunds); `TestRefundList_NeedsTheFunctionOnTheVenue` (403 other venue, 404 other organization, 401 without a token); `TestRefundList_CapsAtOneHundred` (seed 101 rows directly as the owner connection).
- [ ] **Step 2: Run, expect failures.** `go test -p 1 ./internal/platform/httpapi -run RefundList`.
- [ ] **Step 3: Implement the route** with one query joining refunds to bookings on the venue; write the contract changes; run `go test -race -p 1 ./internal/platform/httpapi ./internal/contract -count=1`. Expected: ok.
- [ ] **Step 4: Negative controls:** venue filter dropped (other venue's refunds appear); `requested_by` added to the item; limit removed; status filter unvalidated.

### Task 3: Docs and gate

**Files:** change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-28-phase-1-slice-22-waiver-extension.md` and pointer line (Extension 23) in `2026-11-30-phase-1-entry-gates-waiver.md`; `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `PHASE_1_SLICE_22_HANDOFF.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md`.

- [ ] **Step 1: Write the documents with the real numbers from the runs below.** Rulings to record: function `bookings.manage` and no amount threshold (DR-16 open, any amount); the approver may complete; the list is capped at 100 without paging; refund venue found through its booking; staff of the same organization but another venue get 403; repeat of approve or reject is 409 while a repeat of complete is 200; no migration was needed (or why one was).
- [ ] **Step 2: Full gate.** `bash scripts/check.sh` expects exit 0; `go test -race -p 1 -count=1 -v ./...` expects 0 failed, 0 skipped (baseline 455 passed); SQL files 18; `go test -race -p 1 ./internal/platform/httpapi -count=5` ok.
- [ ] **Step 3: Self-review (no subagent unless asked), state it in the handoff, then wrap up and wait for "commit สไลซ์ 22".**

## Self-review

- Spec coverage: goals 1 to 5 map to Tasks 2, 1, 1, 1 and 1; anti-goals are Review Focus 3 to 5; the three owner answers map to Task 1 (function, approver completes) and Task 2 (read route) with the DR-16 limit recorded in Task 3.
- Types: `RefundResolver`, route paths and the error names are used identically across tasks.
- Proportion: tests and signatures only; no bodies.
