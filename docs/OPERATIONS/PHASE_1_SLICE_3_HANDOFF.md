# Phase 1 slice 3 (Troops): handoff note for review

**Status:** Draft, written 2026-12-15 on branch `phase1-slice3-cancellation-refund`. Built under `CHANGE_RECORDS/2026-12-15-phase-1-slice-3-waiver-extension.md`; no requirement is approved and nothing here is a decision. Plan: `docs/superpowers/plans/2026-12-15-phase1-slice3-cancellation-refund.md`. Nothing is committed yet.

## What was built
| Area | Files | Covers |
|---|---|---|
| Versioned venue cancellation policies, immutable once published, chosen by effective date; snapshot copied into `bookings.policy_snapshot.cancellation` at creation (`"not_defined"` when none) | `backend/migrations/0011_cancellation_policies.sql`, `backend/internal/cancellation`, change in `internal/booking/booking.go` | T1-AC-100, 254, BR-007 |
| Pure refund calculation from the snapshot: tier by whole hours before start, venue-initiated percent, half-up rounding, explanation text | `backend/internal/refund` | T1-AC-019, BR-007 |
| Refunds table: state machine, second-person decision (CHECK), immutable amounts, total never above the amount received (trigger); `payment_exceptions` can be resolved once | `backend/migrations/0012_refunds.sql` | T1-AC-025, 134, 260, 264 |
| Service: `CancelBooking`, `RefundForException`, `ApproveRefund`, `RejectRefund`, `CompleteRefund` (compensating ledger posting) | `backend/internal/payment/refund.go` | T1-AC-019, 025, 134, 137, 245, 260, 264; TJ-R3 (cancellation part) |
| Dev seed: a clearly labelled placeholder cancellation policy | `backend/seeds/troops_sukumwit_dev.sql` | dev only |
| SQL tests | `rls_cancellation_policies_test.sql`, `rls_refunds_test.sql`; `rls_payments_test.sql` updated | ADR-013 isolation, privileges |
| Documents | `CANCELLATION-REFUND-POLICY-DRAFT.md`, the slice 3 change record | |

## Verified by actual runs (2026-12-15)
- `bash scripts/check.sh` exit 0 (secret scan, traceability, migrations 0001 to 0012, gofmt, vet, build, `go test -race -p 1 ./...`, frontend build, `npm audit`, 10 SQL test files).
- `go test -race -p 1 -v ./...` with the same environment as `check.sh`: 146 top-level tests passed, 0 failed, 0 skipped. New in this slice: 28 (cancellation 5, refund 6, booking 2, payment 15).
- Negative control: with the row locks removed from `CompleteRefund` and `booking.LockForUpdate`, `TestRefund_CompleteTwiceOneLedgerTransaction` failed in 9 of 25 rounds (`immutable once its status is set`); with the locks restored it passed in all 25 rounds. The first single run of the control passed, because the race is timing dependent; the repeat shows it.
- 10 parallel cancellations of one booking: one refund, one cancellation event. 10 parallel completions of one refund: one ledger transaction.

## Not built, not verified
- *Update 2026-12-18: audit events for the actions of this slice were added in slice 6 (`PHASE_1_SLICE_6_HANDOFF.md`); the audit-related items below are therefore no longer entirely open, but the actor is still unchecked (DR-04).*
- No HTTP, identity, authorization, audit events (requester, approver, amount, reason and time are stored on the refund row only), notifications, OpenAPI.
- Not built: reschedule and the per-customer cancellation count (TJ-R3; the counting period is undefined), coach and package cancellation, rain closures, no-show and check-in, provider refunds and webhooks, refund approval thresholds (every refund needs a second person), reconciliation, settlement, refunds for amount-mismatch exceptions, partial refunds outside policy tiers, a way to re-request a refund after a rejected cancellation refund.
- Not run: load tests, vulnerability scan beyond `npm audit`, SAST, frontend lint.
- The seed policy values (100 percent at 24 hours or more, otherwise 0) are placeholders, not Troops values.

## Rulings made while building (proposals for the reviewer)
1. A cancellation of a booking that has a pending slip leaves the intent pending, so staff can still verify or reject it; a verification then produces a late receipt and an open exception, never a confirmation (T1-AC-245). Only an intent with no slip yet is cancelled.
2. Cancelling an already cancelled booking is idempotent: it returns the first refund ID and creates nothing (the plan listed an `ErrAlreadyCancelled`; it does not exist).
3. A confirmed booking with no policy snapshot cannot be cancelled by the service (`ErrNoCancellationPolicy`); a person must decide the refund outside the system.
4. A calculated refund of zero creates no refund row; the result still carries the explanation.
5. `refunds` stores the decision in `decided_by` and `decided_at` for both approval and rejection, and the database requires the decider to differ from the requester for both. The plan named these `approved_by` and `approved_at`.
6. Every refund needs a second person until DR-16 sets a threshold; the venue-initiated path is also subject to approval.
7. A late-payment refund is always 100 percent and initiator `system`; amount-mismatch exceptions are refused on that path.
8. A rejected cancellation refund frees the payment's slot in the database but the service gives no way to re-request a cancellation refund; late-payment refunds can be re-requested after a rejection.
9. The refund ledger posting debits `booking_funds_held` and credits `bank_received`, mirroring the receipt (accounts are provisional, DR-13/14).
10. The hours remaining are whole hours rounded down; a cancellation after the start gets no tier and therefore 0.
11. The cancellation-policy `status` column allows `published` and `retired`; no code retires a version yet because versions are chosen by effective date.
12. The test for the refund's cross-tenant insert accepts either a privilege error or the guard's refusal, because the guard cannot see another organization's payment.

## Decisions that can force rework
DR-16 (approval thresholds), DR-17 and DR-25 (policy values and tier shape), DR-07 (rounding), DR-55 part B (a late receipt could confirm instead of being refunded), DR-10 and OD-8 (cash and counter refunds), DR-24 (audit events), DR-04 (who may request, approve and complete), DR-13/14 (ledger accounts), REQ-006 OD-7 (limits on what a venue may configure).
