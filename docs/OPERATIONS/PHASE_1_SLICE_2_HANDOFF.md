# Phase 1 slice 2 (Troops): handoff note for review

**Status:** Draft, written 2026-12-14 on branch `phase1-slice2-booking-slip-ledger`. Built under `CHANGE_RECORDS/2026-12-14-phase-1-slice-2-waiver-extension.md`; no requirement is approved and nothing here is a decision. Plan: `docs/superpowers/plans/2026-12-14-phase1-slice2-booking-slip-ledger.md`. Nothing is committed yet.

## What was built
| Area | Files | Covers |
|---|---|---|
| Double-entry ledger: balanced per transaction (deferred constraint trigger), insert and read only for the runtime role, idempotent posting per business event | `backend/migrations/0008_ledger.sql`, `backend/internal/ledger` | T1-AC-131, 132, BR-006 |
| Bookings, transition log, idempotency keys, the BR-004 state machine (Go table and SQL guard that a test keeps equal), quote and policy snapshots, server-side total | `0009_bookings.sql`, `backend/internal/booking` | T1-AC-021, 093, 243, 244, BR-004, BR-005 |
| Manual slip payment: intent, slip submission, staff verification or rejection, confirmation with ledger posting and outbox event in one transaction, late receipt and amount mismatch exceptions | `0010_payments.sql`, `backend/internal/payment` | T1-AC-017, 092, 137, 258, 259, 261, 262; TJ-R1, TJ-AC-1, 2 |
| Occupancy versus bookings consistency check (read only) | `backend/internal/occupancy/consistency.go` | ADR-014 item 9 |
| Test support | `internal/testfixture`, `internal/platform/testdb` (cleanup now covers the new tables and the booking events in `outbox_events`), `scripts/check.sh` (`go test -p 1`) | dev only |
| SQL tests | `backend/tests/sql/ledger_test.sql`, `rls_bookings_test.sql`, `rls_payments_test.sql`; `occupancy_privileges_test.sql` updated | ADR-013 isolation, privileges |
| Documents | `MANUAL-SLIP-PAYMENT-POLICY-DRAFT.md` (draft policy, every value to confirm with the venue), the slice 2 change record | |

## Verified by actual runs (2026-12-14)
- `bash scripts/check.sh` exit 0: secret scan, traceability, migrations 0001 to 0010, `gofmt`, `go vet`, `go build`, `go test -race -p 1 ./...`, frontend build, `npm audit` (0 vulnerabilities), all 8 SQL test files. Log: scratchpad `check-slice2.log`.
- `go test -race -p 1 -v ./...` with the same environment as `check.sh`: 118 top-level tests passed, 0 failed, 0 skipped. New in this slice: 40 (booking 16, ledger 6, payment 16, occupancy consistency 2).
- Negative control: with the row locks removed from `VerifySlip` (and `LockForUpdate` made non-locking), `TestPayment_T1_AC_262_ParallelVerifyOneConfirmation` failed with `confirmed -> confirmed` errors; the code was restored from a backup and the test passed again.
- 20 parallel booking requests with one idempotency key: one booking, one occupancy row. 10 parallel verifications of one slip: one `confirmed`, nine `already_verified`, one ledger transaction, one outbox event.

## Not built, not verified
- *Update 2026-12-18: audit events for the actions of this slice were added in slice 6 (`PHASE_1_SLICE_6_HANDOFF.md`); the audit-related items below are therefore no longer entirely open, but the actor is still unchecked (DR-04).*
- No HTTP endpoints, identity, authorization, audit events or OpenAPI (items 3, 4, 12). The verifier ID is recorded, not checked; nobody is authorised or refused.
- Not built: cancellation of a confirmed booking and refunds, check-in, no-show, completion, disputes, staff-entered cash, pay-later and comped bookings (OD-8), the mock provider webhook, the late-payment re-claim (DR-55 part B), resolution of payment exceptions, slip file storage, settlement and payout.
- Row visibility for bookings and payments is by organization only. The player-side policy (owning user, REQ-001) waits for identity, so a player cannot yet read their own booking through RLS.
- The test for the occupancy consistency check and the end-to-end test were written together with their code, so their failing state was not observed first (the orphan detection in them is checked with deliberately broken rows).
- Not run: load tests, vulnerability scan beyond `npm audit`, SAST, frontend lint.
- The seed hold duration (900 s) is a placeholder and is too short for manual slip review. The venue must state the real value.

## Rulings made while building (proposals for the reviewer)
1. A booking is inserted directly as `held`; `draft` exists only as the `from` status of the first event. There is no persisted `draft` booking.
2. Only a verified payment confirms. `booking.Transition` refuses `confirmed`; `booking.ConfirmPaid` is exported (payment is another package) but refuses to run unless a `succeeded` payment intent exists for the booking in the database.
3. A verification with the wrong amount does not return an error: it returns the outcome `amount_mismatch` and commits an open exception, because an error would roll the exception back. The plan named an `ErrAmountMismatch` error; it does not exist.
4. After a rejection the booking stays `awaiting_payment` and `CreateIntent` is allowed again for a booking that is `held` or `awaiting_payment` with no active intent (the plan said `held` only).
5. `CreateIntent` returns the existing active intent instead of an error (idempotent retry), as a reading of T1-AC-261.
6. A receipt verified after the hold ended is ledgered, the payment becomes `succeeded`, the booking is moved to `expired` if it was not already, and an open `late_payment` exception is created. It never confirms. The refund path itself is not built.
7. Transitions out of `disputed` are closed in the SQL and Go tables because the REQ-005 table lists none (DR-53).
8. Ledger accounts `bank_received` and `booking_funds_held` are provisional (DR-13, DR-14). Amounts are THB only.
9. The runtime role may update `court_occupancy.hold_expires_at` and nothing else on that table (to make a confirmed booking's occupancy permanent); the slice 1 privilege test was changed to say so.
10. `scripts/check.sh` now runs `go test -p 1` because the integration tests of several packages share one local database and cleaned up each other's rows when run in parallel. Local-only change; packages run one after another.
11. Hold expiry is `now > hold_expires_at`, as in slice 1 (a request exactly at expiry still holds).
12. A slip is a reference and a SHA-256; the hash must be lowercase hex. Reuse of the same hash in one organization is refused unless the earlier payment failed.

## Decisions that can force rework
DR-10 and OD-8 (staff-entered policy, and the booking channel and payment mode columns), DR-53 (occupancy after `completed`, exits from `disputed`), DR-55 part B (a late receipt may later be allowed to re-claim a slot), DR-13 and DR-14 (ledger accounts and fee model), DR-16 (refund approval thresholds), DR-24 (audit events for verification and rejection), DR-04 (identity and the verifier's authority), DR-07 (rounding in the quote), DR-25 (hold duration and the other policy values), DR-21 (slip file retention).
