# Phase 1 Slice 2 (Troops): Booking, Slip Payment and Ledger — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver Phase 1 items 8 and 9 for Troops' real flow: a booking that holds a court, is paid by bank-transfer slip verified by staff, and confirms atomically with a balanced, immutable ledger entry.

**Architecture:** Forward-only migrations 0008 to 0010 with RLS on every tenant table. Go packages `internal/ledger` (balanced immutable postings), `internal/booking` (BR-004 state machine, quote and policy snapshots, idempotency) and `internal/payment` (manual slip intent, verification, late-payment exception). Booking owns its status; occupancy stays the only blocking mechanism (ADR-014); confirmation emits `booking.confirmed` through the existing outbox. No HTTP, no identity, no real provider.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, PostgreSQL 18. **No new dependencies.**

**Spec:** `docs/BUSINESS_RULES.md` (BR-004, 005, 006), `T1-REQ-005`, `T1-REQ-007`, `docs/ARCHITECTURE/DATABASE_DESIGN.md` §5 and §7, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (TJ-R1), ADR-014, `docs/OPERATIONS/DR-55-CROSS-TENANT-AND-LATE-PAYMENT-PROPOSAL.md` (part B, only as background). Read slice 1 first: `docs/OPERATIONS/PHASE_1_SLICE_1_HANDOFF.md`, `backend/internal/occupancy`, `backend/internal/pricing`, `backend/internal/platform/outbox`, `backend/internal/platform/testdb`.

## Global Constraints

- Waiver: a second extension record (Task 1). Nothing may depend on DR-04, DR-13, DR-14, DR-16, DR-53 or DR-55 being decided; late payment never confirms (see Task 4).
- Forward-only migrations, local synthetic data only; `.env` never printed or committed; no new dependencies, no toolchain change (CLAUDE.md).
- Booking states are exactly the frozen BR-004 set: `draft, held, awaiting_payment, confirmed, checked_in, completed, expired, cancelled, rejected, no_show, disputed`. Blocking states: `held, awaiting_payment, confirmed, checked_in`. Transitions follow the [PROPOSED] table in REQ-005 section 5; any other pair is rejected.
- Payments never confirm a booking without a verified receipt; a browser redirect or an upload alone is not payment (BR-006). Payment state is stored separately from booking state.
- Money: integer minor units plus ISO currency; THB only (T1-AC-259). The client never supplies an amount; the server recomputes with `pricing.Resolve`.
- Ledger entries are immutable (INSERT and SELECT only for the runtime role) and every transaction balances per currency (deferred constraint, T1-AC-131/132). Account structure is provisional until DR-13/14 (finance).
- Every tenant table: `organization_id`, `ENABLE` and `FORCE ROW LEVEL SECURITY`, composite foreign keys carrying `organization_id`, grants only as needed, no DELETE.
- Tests proving an AC carry the tag `// @T1-AC-nnn`; results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.
- Out of scope: cancellation or refund of a paid booking, check-in QR, staff-entered cash/pay-later/comped bookings (OD-8), mock provider webhooks, late-payment re-claim (DR-55 part B), audit events (DR-24; actor and time are recorded on rows and in `booking_events` only), file storage for slip images (a reference and SHA-256 are stored).

## Review Focus

- Slip verified after the hold expired, or after the slot was re-held by someone else: no confirmation, no overlapping booking, receipt ledgered once, an open exception created.
- Same slip (same SHA-256) submitted for two bookings, or the same verification clicked twice and concurrently: one payment, one ledger transaction.
- Same idempotency key with a different payload, and the same key sent 20 times in parallel: one booking, the mismatch rejected.
- Verification amount differing from the quote by one satang, and a client-supplied total: refused; the server total is used.
- Booking, payment and ledger rows of another organization, including forged IDs: invisible and unwritable.

## Task 1: Change record and interim manual-payment policy (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-14-phase-1-slice-2-waiver-extension.md`, `docs/OPERATIONS/MANUAL-SLIP-PAYMENT-POLICY-DRAFT.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-13-phase-1-slice-1-waiver-extension.md` (pointer), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `CHANGELOG.md`

- [ ] **Step 1:** Write the change record from `TEMPLATE.md`: scope is items 8 and 9 for the manual slip path only; approver name and end date **to be entered**; risks: DR-53/DR-55/DR-10 may force rework; rollback is reverting the slice branch and rebuilding the local database.
- [ ] **Step 2:** Write the draft policy (the DR-10/OD-8 piece for slips only): who may verify (function name only, enforced later with DR-04), what is checked (amount equals quote, account, time, duplicate slip), outcomes (verify, reject with reason), what happens after expiry (receipt ledgered, exception opened, never confirms), and what is still not written (cash, pay-later, comped). Mark every value **[CONFIRM WITH VENUE]**.
- [ ] **Step 3: Verify:** `bash scripts/check-traceability` prints `traceability check passed`.

## Task 2: Ledger (migration 0008)

**Files:**
- Create: `backend/migrations/0008_ledger.sql`, `backend/tests/sql/ledger_test.sql`, `backend/internal/ledger/ledger.go`, `ledger_test.go`, `integration_test.go`

**Interfaces:**
- Produces (SQL): `ledger_accounts(id, organization_id, account_type CHECK in ('bank_received','booking_funds_held'), currency, UNIQUE(organization_id, account_type, currency), UNIQUE(id, organization_id))`; `ledger_transactions(id, organization_id, kind, reference_type, reference_id uuid, description, posted_at, UNIQUE(organization_id, kind, reference_type, reference_id), UNIQUE(id, organization_id))`; `ledger_entries(id, transaction_id, account_id, organization_id, direction CHECK in ('debit','credit'), amount_minor bigint CHECK > 0, currency, posted_at)`; a deferred constraint trigger on `ledger_entries` that rejects any transaction whose debits differ from credits per currency; runtime role INSERT and SELECT only; worker SELECT.
- Produces (Go): `type Line struct{ Account string; Debit bool; AmountMinor int64 }`; `type Posting struct{ OrganizationID, Kind, ReferenceType, ReferenceID, Description, Currency string; Lines []Line }`; `func Post(ctx, tx pgx.Tx, p Posting) (txID string, created bool, err error)` — validates balance and positive amounts before the database does, creates accounts on first use, and is idempotent: a second call with the same `(Kind, ReferenceType, ReferenceID)` returns the first transaction with `created=false`; `var ErrUnbalanced`, `ErrInvalidPosting`; `func Balance(ctx, tx, orgID, accountType, currency string) (int64, error)`.

- [ ] **Step 1: Write failing tests.** SQL test: unbalanced transaction refused at commit, negative or zero amount refused, UPDATE and DELETE denied for the runtime role, cross-tenant isolation, a currency mismatch inside one transaction refused. Go tests: `TestLedger_T1_AC_131_UnbalancedRejected`, `TestLedger_T1_AC_132_ImmutableForRuntimeRole`, `TestLedger_PostIsIdempotent`, `TestLedger_BalanceFollowsPostings` (random sequences of balanced postings keep total debits equal to total credits). Run; Expected: FAIL.
- [ ] **Step 2: Write migration 0008** to satisfy the SQL test; run `scripts/db.sh migrate` and `scripts/db.sh test`; Expected: PASS.
- [ ] **Step 3: Implement** `internal/ledger` to satisfy the Go tests; `Post` runs inside the caller's transaction.
- [ ] **Step 4: Run** `bash scripts/check.sh`; Expected: exit 0.

## Task 3: Bookings, state machine and idempotency (migration 0009)

**Files:**
- Create: `backend/migrations/0009_bookings.sql`, `backend/tests/sql/rls_bookings_test.sql`, `backend/internal/booking/booking.go`, `state.go`, `state_test.go`, `integration_test.go`

**Interfaces:**
- Consumes: `occupancy.CreateHold(ctx, tx, HoldInput) (Hold, error)` and `occupancy.Release`; `pricing.LoadPublished`, `pricing.Resolve`; `court` tables.
- Produces (SQL): `bookings(id, user_id uuid NOT NULL, organization_id, venue_id, court_id, starts_at, ends_at, timezone text, status CHECK frozen set, channel CHECK in ('player'), quote_snapshot jsonb, policy_snapshot jsonb, price_total_minor bigint CHECK >= 0, currency char(3), version, created_at, updated_at, CHECK starts_at < ends_at, FK (court_id, venue_id, organization_id))`; `booking_events(id, booking_id, organization_id, from_status, to_status, actor_id uuid NULL, reason, at)` insert-only; `idempotency_keys(scope, actor_id, key_hash, request_hash, response_ref, created_at, expires_at, UNIQUE(scope, actor_id, key_hash))`. `user_id` has no foreign key until identity exists.
- Produces (Go, package `booking`): `type Status string` with the eleven constants; `func CanTransition(from, to Status) bool` (REQ-005 table); `func IsBlocking(Status) bool`; `type CreateInput struct{ UserID, CourtID, IdempotencyKey string; Start, End, Now time.Time }`; `type Booking struct{ ID, OrganizationID, CourtID string; Status Status; Start, End time.Time; TotalMinor int64; Currency string }`; `func Create(ctx, tx, in CreateInput) (Booking, error)` — one transaction: idempotency check, quote from `pricing.Resolve`, policy snapshot, `occupancy.CreateHold` with `SourceID = booking ID`, insert booking in `held`, write the `draft → held` event, and mark every booking whose expired hold was removed as `expired` with an event; `func Transition(ctx, tx, bookingID string, to Status, actor *string, reason string) error` — applies `CanTransition`, writes `booking_events`, releases occupancy when the target is non-blocking, and refuses `confirmed` (only the payment path confirms); `func ExpireDue(ctx, tx, now time.Time) (int, error)`; errors `ErrInvalidTransition`, `ErrIdempotencyMismatch`.

- [ ] **Step 1: Write failing tests.** Unit: `TestState_T1_AC_243_TransitionTable` (every allowed pair from REQ-005, every other pair refused, blocking set exact). Integration: `TestBooking_T1_AC_093_SameKeyDifferentPayloadRejected`, `TestBooking_T1_AC_244_ParallelSameKeyCreatesOne` (20 goroutines, one booking, one occupancy row), `TestBooking_T1_AC_243_EveryTransitionWritesEvent`, `TestBooking_T1_AC_021_ServerTotalFromPriceRules` (a Troops-like 17:00 to 19:00 booking totals the two bands; there is no client-total input), `TestBooking_ExpiredHoldMarksOldBookingExpired`, `TestBooking_CancelBeforePaymentReleasesSlot`, `TestBooking_TransitionRefusesConfirmed`. SQL test: RLS isolation, no DELETE, `booking_events` insert-only. Run; Expected: FAIL.
- [ ] **Step 2: Write migration 0009**; `scripts/db.sh migrate` and `test`; Expected: PASS.
- [ ] **Step 3: Implement** `internal/booking`; the snapshot JSON holds the priced lines, rule versions, and the venue policy values used (slot, buffer, hold TTL, horizon); `cancellation` is the explicit string `"not_defined"` until REQ-006 cancellation policies exist.
- [ ] **Step 4: Run** `bash scripts/check.sh`; Expected: exit 0.

## Task 4: Slip payment, verification and confirmation (migration 0010)

**Files:**
- Create: `backend/migrations/0010_payments.sql`, `backend/tests/sql/rls_payments_test.sql`, `backend/internal/payment/payment.go`, `payment_test.go`, `integration_test.go`
- Modify: `backend/tests/sql/occupancy_privileges_test.sql` (the runtime role may now update only `hold_expires_at`), `backend/internal/booking` (an unexported confirm hook used only by `payment`)

**Interfaces:**
- Consumes: `booking.Transition`, `ledger.Post`, `occupancy` rows, `outbox.Enqueue(ctx, tx, NewEvent) (bool, error)`.
- Produces (SQL): `payment_intents(id, organization_id, booking_id, method CHECK in ('bank_transfer_slip'), amount_minor, currency, status CHECK in ('created','pending','succeeded','failed','expired','cancelled'), slip_ref text, slip_sha256 text, submitted_at, verified_by uuid, verified_at, rejection_reason, created_at)` with a partial unique index of one active intent per booking (`status IN ('created','pending')`) and a unique `(organization_id, slip_sha256)` for non-rejected slips; `payment_exceptions(id, organization_id, payment_id, kind CHECK in ('late_payment','amount_mismatch'), status CHECK in ('open','resolved'), created_at, resolved_at, resolution)`; `GRANT UPDATE (hold_expires_at) ON court_occupancy TO backspin_app` with a matching UPDATE policy.
- Produces (Go, package `payment`): `func CreateIntent(ctx, tx, bookingID string, now time.Time) (Intent, error)` — requires `held`, takes the amount and currency from the booking's quote snapshot, moves the booking to `awaiting_payment`, never extends the hold; `func SubmitSlip(ctx, tx, in SlipInput) (Intent, error)` with `SlipInput{BookingID, SlipRef, SlipSHA256 string; Now time.Time}` (`created → pending`; `ErrDuplicateSlip`; refused after hold expiry); `func VerifySlip(ctx, tx, in VerifyInput) (Result, error)` with `VerifyInput{PaymentID, VerifierID string; ReceivedMinor int64; Now time.Time}` and `Result{Outcome string; BookingStatus booking.Status}` where Outcome is `confirmed`, `late_receipt` or `already_verified`; `func RejectSlip(ctx, tx, paymentID, verifierID, reason string) error`; errors `ErrAmountMismatch`, `ErrDuplicateSlip`, `ErrNotPending`.
- Behaviour of `VerifySlip`, in one transaction: lock the booking and its occupancy row `FOR UPDATE`; if `ReceivedMinor` differs from the intent amount return `ErrAmountMismatch` and open an `amount_mismatch` exception, changing nothing else; if the hold has expired or the occupancy row is gone, post the receipt to the ledger, set the payment `succeeded`, open a `late_payment` exception, leave the booking `expired`, and return `late_receipt`; otherwise post the ledger transaction (debit `bank_received`, credit `booking_funds_held`), set the payment `succeeded`, clear `hold_expires_at`, move the booking to `confirmed`, enqueue `booking.confirmed` with the booking ID as `DedupeKey`, and return `confirmed`. A repeat call for a verified payment returns `already_verified` without a second posting or event.

- [ ] **Step 1: Write failing tests** (integration, real PostgreSQL): `TestPayment_T1_AC_259_AmountFromQuoteNotClient`, `TestPayment_T1_AC_261_OneActiveIntentPerBooking`, `TestPayment_TJ_AC_1_UnverifiedSlipDoesNotConfirm`, `TestPayment_TJ_AC_2_DuplicateSlipRejected`, `TestPayment_T1_AC_017_VerifyTwiceOneConfirmation` (sequential and 10 parallel goroutines; one ledger transaction, one outbox event), `TestPayment_T1_AC_092_137_LateSlipNeverConfirms` (expired hold, and the slot re-held by another booking; no overlapping booking, receipt ledgered once, one open exception), `TestPayment_AmountMismatchOpensException`, `TestPayment_RejectSlipFreesIntent` (a new slip may be submitted), `TestPayment_T1_AC_258_StatusTransitionsGuarded`, `TestPayment_ConfirmedBookingKeepsOccupancyWithoutExpiry`. SQL tests: RLS isolation for intents and exceptions; the runtime role cannot change any occupancy column except `hold_expires_at`. Run; Expected: FAIL.
- [ ] **Step 2: Write migration 0010** and update the slice 1 privilege test; migrate and run SQL tests; Expected: PASS.
- [ ] **Step 3: Implement** `internal/payment` per the interfaces; keep the confirm hook unexported in `booking` so no other caller can confirm.
- [ ] **Step 4: Negative control:** temporarily remove the ledger idempotency unique index in a scratch step and confirm the parallel-verify test fails; restore (do not commit the removal).
- [ ] **Step 5: Run** `bash scripts/check.sh`; Expected: exit 0.

## Task 5: Consistency check and end-to-end Troops scenario

**Files:**
- Create: `backend/internal/occupancy/consistency.go`, `consistency_test.go`, `backend/internal/payment/e2e_test.go`

**Interfaces:**
- Produces: `func FindOrphans(ctx, tx pgx.Tx) (Orphans, error)` with `Orphans{OccupancyWithoutBooking, BlockingBookingWithoutOccupancy []string}` (ADR-014 item 9: every blocking booking has exactly one occupancy row and every booking occupancy row has a live booking).

- [ ] **Step 1: Write failing tests:** `TestConsistency_DetectsDeliberateOrphans` (insert an orphan occupancy row and delete a blocking booking's row as the owner; both are reported; a clean database reports none), `TestE2E_TroopsSlipBooking` (seeded Troops-like venue: create booking 17:00 to 19:00, create intent, submit slip, verify, assert `confirmed`, ledger balanced at the quoted total, outbox event present, `FindOrphans` empty, a second booking on the same slot refused).
- [ ] **Step 2: Implement** `FindOrphans` with two read queries; run the tests; Expected: PASS.
- [ ] **Step 3: Run** `bash scripts/check.sh`; Expected: exit 0.

## Task 6: Documentation and handoff

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_2_HANDOFF.md`
- Modify: `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md` (test status for REQ-005 and REQ-007 rows), `CHANGELOG.md`, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (mark TJ-R1 as implemented for the slip path, with its remaining gaps)

- [ ] **Step 1:** Write the handoff note in the format of `PHASE_1_SLICE_1_HANDOFF.md`: what was built, what was verified (real run, counts), what was not built, rulings, decisions that can force rework (DR-10 OD-8, DR-53, DR-55, DR-13/14, DR-16, DR-24, DR-04).
- [ ] **Step 2:** Update the other documents using only results from actual runs.
- [ ] **Step 3:** Final `bash scripts/check.sh`; Expected: exit 0; report the test counts truthfully.
