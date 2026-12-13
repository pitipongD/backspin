# Phase 1 Slice 3 (Troops): Cancellation Policy and Manual Refund — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A customer or venue can cancel a booking, a deterministic refund is calculated from the policy snapshot stored at booking time, a different person approves it, staff record the bank transfer back, and the ledger gets a compensating entry. Receipts parked as `late_payment` exceptions leave through the same refund path.

**Architecture:** Migration 0011 adds versioned, immutable venue cancellation policies and snapshots the published one into `bookings.policy_snapshot` at creation. Migration 0012 adds `refunds` (state machine, requester differs from approver, total never above the amount received). A pure `internal/refund` package calculates the amount and an explanation; `internal/payment` gains cancel, approve, reject, complete and exception-refund functions. Refund completion posts a compensating ledger transaction. No HTTP, no identity, no real provider.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, PostgreSQL 18. **No new dependencies.**

**Spec:** `docs/BUSINESS_RULES.md` (BR-004, 006, 007), `T1-REQ-005` (T1-AC-019, 245, 246), `T1-REQ-006` (T1-AC-100, 254), `T1-REQ-007` (T1-AC-025, 133, 134, 137, 260, 264, 265), `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (TJ-R1, TJ-R3), DR-09 and `DR-55-...-PROPOSAL.md` (background only). Read slice 2 first: `docs/OPERATIONS/PHASE_1_SLICE_2_HANDOFF.md`, `backend/internal/booking`, `backend/internal/payment`, `backend/internal/ledger`.

## Global Constraints

- Waiver: a third extension record (Task 1). Nothing may depend on DR-16, DR-17, DR-25 values, DR-04, DR-24 or DR-55 part B being decided.
- Forward-only migrations, local synthetic data only; `.env` never printed or committed; no new dependencies, no toolchain change (CLAUDE.md).
- The policy snapshot taken at booking time is the only input to a refund; later policy changes never alter it (T1-AC-100, 135).
- Refund amounts are integer satang, calculated by the server, deterministic and explainable (BR-007). Rounding is half up, provisional until DR-07. The client never supplies an amount.
- Until DR-16 sets a threshold, **every** refund needs approval by a person other than the requester; no automatic approval and no AI approval (T1-AC-134, BR-016).
- A booking with no published cancellation policy at creation snapshots `"not_defined"`; cancelling a confirmed booking of that kind is refused (no guessed refund). Cancelling before payment never needs a policy.
- Refund state is separate from payment and booking state. Ledger entries stay immutable; refunds post compensating transactions only.
- Tests proving an AC carry the tag `// @T1-AC-nnn`; results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.
- Out of scope: reschedule and the per-customer cancellation count (TJ-R3; the count period is undefined), coach and package cancellation (TJ-R4), rain closures (TJ-R5), no-show and check-in, provider refunds and webhooks, refund approval thresholds, reconciliation, settlement, audit log entries (the requester, approver, amount, reason and time are stored on the refund row only), HTTP, identity, notifications.

## Review Focus

- Cancel a confirmed booking twice, and from two parallel requests: one cancellation, one refund request.
- Cancel while a slip is pending, then staff verify that slip: never both cancelled and confirmed; the receipt becomes a late-payment exception (T1-AC-245).
- Refund requested for a late-payment exception, approved, completed twice in parallel: one compensating ledger transaction, total refunds never above the amount received.
- Requester approving their own refund, a refund approved without being requested, and a completed refund edited afterwards: all refused.
- A policy published after the booking, and a policy edit after publication: the booking's refund outcome and the published version do not change.

## Task 1: Change record and cancellation and refund policy draft (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-15-phase-1-slice-3-waiver-extension.md`, `docs/OPERATIONS/CANCELLATION-REFUND-POLICY-DRAFT.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (one-line pointer), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `CHANGELOG.md`

- [ ] **Step 1:** Write the change record from `TEMPLATE.md`: scope is cancellation, refund calculation and the manual refund path for the slip method; approver name and end date **to be entered**; risks: DR-16/17/25/07/55 may force rework; rollback is reverting the slice branch and rebuilding the local database.
- [ ] **Step 2:** Write the draft policy: policy tiers (hours before start to refund percent, venue and customer initiated), who requests, who approves (different person, every refund until DR-16), how the transfer back is recorded, what the ledger posts, what happens to late-payment receipts (full refund, DR-09 background), and what is not written. Every value **[CONFIRM WITH VENUE]**; Troops values are not invented.
- [ ] **Step 3: Verify:** `bash scripts/check-traceability` prints `traceability check passed`.

## Task 2: Cancellation policy versions and booking snapshot (migration 0011)

**Files:**
- Create: `backend/migrations/0011_cancellation_policies.sql`, `backend/tests/sql/rls_cancellation_policies_test.sql`, `backend/internal/cancellation/cancellation.go`, `cancellation_test.go`, `integration_test.go`
- Modify: `backend/internal/booking/booking.go` (snapshot), `booking/integration_test.go`, `backend/internal/platform/testdb/testdb.go` (cleanup list)

**Interfaces:**
- Produces (SQL): `cancellation_policies(id, organization_id, venue_id, version int, status CHECK in ('draft','published','retired'), effective_from timestamptz, customer_tiers jsonb, venue_cancel_refund_percent smallint CHECK 0..100, created_at, UNIQUE(venue_id, version), FK (venue_id, organization_id) to venues)`; an immutability trigger like `price_rules_immutable` (a published row may only move to `retired`); runtime role INSERT, SELECT and UPDATE(status) only. `customer_tiers` is a JSON array of `{"min_hours_before": int, "refund_percent": 0..100}` sorted by `min_hours_before` descending, validated in Go and by a CHECK on the array shape.
- Produces (Go, package `cancellation`): `type Tier struct{ MinHoursBefore, RefundPercent int }`; `type Policy struct{ ID, VenueID, OrganizationID string; Version int; CustomerTiers []Tier; VenueCancelRefundPercent int }`; `func Validate(p Policy) error` (tiers strictly descending, percents 0 to 100, at least one tier); `func Publish(ctx, tx pgx.Tx, p Policy) (Policy, error)` (assigns the next version, retires the previously published one); `func LoadPublished(ctx, tx, venueID string, at time.Time) (*Policy, error)` (nil when none); `func (p Policy) Snapshot() json.RawMessage` and `func ParseSnapshot(raw json.RawMessage) (*Policy, error)` where the string `"not_defined"` parses to nil.
- Booking change: `booking.Create` sets `policy_snapshot.cancellation` to `Policy.Snapshot()` of the published policy at `in.Now`, or `"not_defined"` when none.

- [ ] **Step 1: Write failing tests.** SQL: RLS isolation, a published policy cannot be edited (only retired), percent out of range refused, runtime role cannot delete. Go unit: `TestValidate_*` (descending tiers, ranges, empty), snapshot round trip. Integration: `TestPolicy_T1_AC_254_PublishedVersionImmutableNewVersionOnEdit`, `TestPolicy_T1_AC_100_BookingSnapshotUnaffectedByLaterPolicy` (book, publish a new version, the stored snapshot still names version 1), `TestBooking_NoPolicySnapshotsNotDefined`. Run; Expected: FAIL.
- [ ] **Step 2:** Write migration 0011; migrate and run SQL tests; Expected: PASS.
- [ ] **Step 3:** Implement `cancellation` and the booking snapshot change; run the Go tests; Expected: PASS.
- [ ] **Step 4:** `bash scripts/check.sh`; Expected: exit 0.

## Task 3: Refund calculation (pure)

**Files:**
- Create: `backend/internal/refund/refund.go`, `refund_test.go`

**Interfaces:**
- Consumes: `cancellation.Policy`.
- Produces: `type Initiator string` with `Customer`, `Venue`; `type Result struct{ AmountMinor int64; Percent int; Tier string; Explanation string }`; `func Calculate(p *cancellation.Policy, init Initiator, start, cancelAt time.Time, paidMinor int64) (Result, error)`; `var ErrNoPolicy`. Customer: pick the first tier whose `MinHoursBefore` is at most the whole hours remaining (`floor((start - cancelAt)/1h)`, negative remaining gives the last tier's rule of 0 hours or a zero refund when no tier reaches 0); venue: `VenueCancelRefundPercent`. Amount is `(paid * percent + 50) / 100` half up. Explanation is a fixed-format English sentence naming policy version, hours remaining, tier and percent (Thai text is a presentation concern).

- [ ] **Step 1: Write failing tests:** table of boundary cases (exactly at a tier boundary, one second inside, after start, percent 0 and 100, paid of 1 satang), `TestCalculate_T1_AC_019_ExplainableAndMatchesSnapshot`, property tests (`testing/quick` or a seeded loop of 10,000 cases): amount never above paid, never negative, monotone non-decreasing in remaining hours, deterministic for equal inputs; `nil` policy returns `ErrNoPolicy`. Run; Expected: FAIL.
- [ ] **Step 2:** Implement `Calculate`; Expected: PASS. Run `bash scripts/check.sh`; Expected: exit 0.

## Task 4: Refund table and state machine (migration 0012)

**Files:**
- Create: `backend/migrations/0012_refunds.sql`, `backend/tests/sql/rls_refunds_test.sql`
- Modify: `backend/internal/platform/testdb/testdb.go` (cleanup), `backend/migrations/` tests as needed

**Interfaces:**
- Produces (SQL): `refunds(id, organization_id, payment_id, booking_id, kind CHECK in ('cancellation','late_payment'), initiator CHECK in ('customer','venue','system'), status CHECK in ('requested','approved','rejected','completed'), amount_minor bigint CHECK > 0, currency CHECK 'THB', percent smallint, explanation text, policy_version int NULL, reason text, requested_by uuid, requested_at, approved_by uuid, approved_at, rejection_reason, transfer_ref text, completed_by uuid, completed_at, UNIQUE(id, organization_id), FK (payment_id, organization_id) to payment_intents, FK (booking_id, organization_id) to bookings, CHECK approved_by IS DISTINCT FROM requested_by)`; partial unique index of one non-rejected refund per `(payment_id, kind)`; a guard trigger: allowed transitions `requested → approved | rejected`, `approved → completed`, all else refused, and every column except status and the approval, rejection and completion fields immutable; a constraint trigger that rejects a refund insert or approval whose sum of non-rejected refunds for the payment would exceed the payment's `amount_minor` (T1-AC-260). Runtime role INSERT, SELECT, and UPDATE on the status and approval, rejection and completion columns only. `payment_exceptions` gains `GRANT UPDATE (status, resolved_at, resolution)` with its update policy and a guard that only `open → resolved` is allowed.

- [ ] **Step 1: Write the failing SQL test** (isolation, transition guard, self-approval refused, over-refund refused including two refunds that together exceed, immutability, exception update limited to `open → resolved`). Run; Expected: FAIL.
- [ ] **Step 2:** Write migration 0012; migrate and run SQL tests; Expected: PASS.

## Task 5: Cancel, approve, complete (service)

**Files:**
- Create: `backend/internal/payment/refund.go`, `refund_test.go`, `refund_integration_test.go`
- Modify: `backend/internal/booking` (an unexported-in-spirit helper only if needed; prefer `booking.TransitionAt`)

**Interfaces:**
- Consumes: `booking.LockForUpdate`, `booking.TransitionAt`, `refund.Calculate`, `cancellation.ParseSnapshot`, `ledger.Post`.
- Produces (Go, package `payment`): `type CancelInput struct{ BookingID, ActorID, Reason string; Initiator refund.Initiator; Now time.Time }`; `type CancelResult struct{ BookingStatus booking.Status; RefundID string; Refund *refund.Result }`; `func CancelBooking(ctx, tx, in CancelInput) (CancelResult, error)`; `func RefundForException(ctx, tx pgx.Tx, exceptionID, requesterID, reason string, now time.Time) (string, error)` (full amount, kind `late_payment`); `func ApproveRefund(ctx, tx, refundID, approverID string, now time.Time) error`; `func RejectRefund(ctx, tx, refundID, approverID, reason string, now time.Time) error`; `func CompleteRefund(ctx, tx, refundID, staffID, transferRef string, now time.Time) error`; errors `ErrNoCancellationPolicy`, `ErrSelfApproval`, `ErrRefundState`, `ErrOverRefund`, `ErrAlreadyCancelled`.
- Behaviour of `CancelBooking`, one transaction: lock the booking; `held` or `awaiting_payment` cancels the booking, releases occupancy, and moves any active intent to `cancelled` (created or pending), with no refund; `confirmed` needs a policy snapshot (else `ErrNoCancellationPolicy`), cancels the booking, releases occupancy, and creates a `requested` refund from the succeeded payment using `refund.Calculate` (a zero amount creates no refund row and says so in the result); an already cancelled booking returns `ErrAlreadyCancelled` after a first success is idempotent (same result, no second refund). `CompleteRefund` posts `ledger.Post(Kind "refund", ReferenceType "refund", ReferenceID id)` debiting `booking_funds_held` and crediting `bank_received`, then sets `completed`; a repeat returns without a second posting. Late-payment: `RefundForException` also sets the exception `resolved` with the refund ID as resolution when the refund completes (done inside `CompleteRefund`).

- [ ] **Step 1: Write failing tests:** `TestCancel_BeforePaymentReleasesSlotAndCancelsIntent`; `TestCancel_Confirmed_T1_AC_019_RefundMatchesSnapshotTier` (two policies, book under version 1, publish version 2, cancel: version 1 tier applies); `TestCancel_Confirmed_NoPolicyRefused`; `TestCancel_Twice_OneRefund` (sequential and 10 parallel); `TestCancel_T1_AC_245_PendingSlipThenVerifyNeverConfirms` (cancel with a pending slip, verify: outcome `late_receipt`, booking stays cancelled, exception open); `TestRefund_T1_AC_134_SelfApprovalRefused` and `TestRefund_ApprovalRequired`; `TestRefund_T1_AC_260_NeverExceedsReceived` (a venue cancellation refunds 100 percent, a second request for the same payment is refused); `TestRefund_T1_AC_025_CompleteLinksPaymentRefundLedger` (payment, refund, ledger transaction linked, balances return to zero for a 100 percent refund); `TestRefund_CompleteTwiceOneLedgerTransaction` (10 parallel); `TestRefund_LatePaymentExceptionRefundResolvesException` (T1-AC-137, 264); `TestRefund_RejectedFreesPayment` (a new request is allowed). Run; Expected: FAIL.
- [ ] **Step 2:** Implement `payment/refund.go`; lock order booking, then payment, then refund. Run; Expected: PASS.
- [ ] **Step 3: Negative control:** temporarily remove the `FOR UPDATE` on the refund row in `CompleteRefund` and confirm the parallel-complete test fails; restore from a backup copy.
- [ ] **Step 4:** `bash scripts/check.sh`; Expected: exit 0.

## Task 6: End-to-end Troops scenario, documentation and handoff

**Files:**
- Create: `backend/internal/payment/e2e_cancel_test.go`, `docs/OPERATIONS/PHASE_1_SLICE_3_HANDOFF.md`
- Modify: `backend/seeds/troops_sukumwit_dev.sql` (a clearly labelled placeholder policy for dev only), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md`, `CHANGELOG.md`, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (TJ-R3 status: cancellation and refund built, count limit and reschedule not)

- [ ] **Step 1:** `TestE2E_TroopsCancelAndRefund`: book, pay by slip, verify, cancel 30 hours before start under a test policy, refund requested, a different person approves, transfer recorded, ledger balanced, occupancy released and `FindOrphans` empty, the slot bookable again. Run; Expected: PASS.
- [ ] **Step 2:** Write the handoff note in the format of `PHASE_1_SLICE_2_HANDOFF.md` (built, verified with real counts, not built, rulings, decisions that can force rework). Update the other documents using only results from actual runs.
- [ ] **Step 3:** Final `bash scripts/check.sh`; Expected: exit 0; report the test counts truthfully.
