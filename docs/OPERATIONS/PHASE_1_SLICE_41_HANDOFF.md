# Phase 1 slice 41 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice41-replay-expiry-money-routes`, **stacked on `phase1-slice39-worker-registry`** (pull request 44, on 43, 42, 40, 39, 38, 37, 36, 34; none merged); its pull request targets the slice 39 branch. **Tests only: no production file, no migration, no waiver extension.** Design: `docs/superpowers/specs/2026-12-31-phase1-slice41-replay-expiry-money-routes-design.md`.

## What this answers
Since slice 38 a stored answer is deleted after 24 hours (provisional). A client that repeats a write with the same key and body after that reaches the service again. These tests send that repeat through the real route and read the database to see whether anything happened a second time. File: `backend/internal/platform/httpapi/replay_expiry_integration_test.go` (16 tests, helpers `expireStoredAnswers`, `takeSnapshot`).

## Findings first
- **Money routes: no second effect found.** On all seven money routes plus cancel and reschedule, the repeat after expiry added no row in any of 13 effect tables (audit, outbox, ledger transactions and entries, intents, exceptions, refunds, bookings, booking events, reschedules, blackouts, occupancy, notifications). Nothing was changed in production.
- **Non-money, a second effect: blackout create.** After expiry the same key and body makes a **second blackout** (new id, one more audit event). Pinned by `TestReplayExpiry_BlackoutCreateRepeatMakesASecondBlackout` under a name that says so; a later decision (a unique span, a longer key life) should flip it on purpose.
- **Same effect, different answer** (clients that retry may see this): verify answers `already_verified` instead of `confirmed`; reschedule, check-in, complete, no-show answer `changed:false`; paid cancel answers the same `refund_id` without the explanation; intent returns the same active intent. Refusals (409) on reject slip, refund approve, refund reject and blackout lift: a retry after the window gets an error, not the first answer.

## Results per route (what the repeat did)
| Route | Repeat after expiry | Second effect | Same answer | Test |
|---|---|---|---|---|
| POST /payment-intents | 201, the active intent | no | same | `PaymentIntentRepeatReturnsTheActiveIntent` |
| POST /payment-intents/:id/slip | 200, same slip | no | same | `SlipRepeatWithTheSameSlipChangesNothing` |
| POST /payments/:id/verify | 200 `already_verified` | no | different | `VerifyRepeatAnswersAlreadyVerified...` |
| POST /payments/:id/reject | 409 PAYMENT_NOT_PENDING | no | refused | `RejectSlipRepeatIsRefused...` |
| POST /refunds/:id/approve | 409 REFUND_STATE_CONFLICT | no | refused | `RefundApproveRepeatIsRefused...` |
| POST /refunds/:id/reject | 409 REFUND_STATE_CONFLICT | no | refused | `RefundRejectRepeatIsRefused...` |
| POST /refunds/:id/complete | 200 completed | no (1 ledger transaction) | same | `RefundCompleteRepeatPostsNoSecondLedgerTransaction` |
| POST /bookings/:id/cancel (unpaid hold) | 200 | no | same | `CancelOfAnUnpaidHoldRepeat...` |
| POST /bookings/:id/cancel (paid, staff) | 200, same refund id | no (one refund) | different | `CancelOfAPaidBookingRepeatStartsNoSecondRefund` |
| POST /bookings/:id/reschedule | 200 `changed:false` | no | different | `RescheduleRepeatMovesTheBookingOnlyOnce` |
| POST /bookings/:id/check-in | 200 `changed:false` | no | different | `CheckInRepeat...` |
| POST /bookings/:id/complete | 200 `changed:false` | no | different | `CompleteRepeat...` |
| POST /bookings/:id/no-show | 200 `changed:false` | no | different | `NoShowRepeat...` |
| POST /courts/:id/blackouts | 201, new id | **yes** | different | `BlackoutCreateRepeatMakesASecondBlackout` (finding) |
| POST /blackouts/:id/lift | 409 BLACKOUT_STATE_CONFLICT | no | refused | `BlackoutLiftRepeatIsRefused...` |

## Verified by actual runs
- `go test -race -p 1 -count=1 -v ./...` exit 0: **612 top-level passed (596 on the slice 39 base plus 16 new), 0 failed, 0 skipped**, 24 packages ok. `-count=5 -race` on `httpapi` exit 0. `bash scripts/check.sh` exit 0. `gofmt -l` empty. `git diff --stat` empty for tracked files (only the new test file and docs).
- Controls, each restored and diff-checked: the expiry call removed (every repeat becomes a replay: 16 tests failed, named); `payment.CreateIntent` without the active-intent lookup (failed the intent test); `VerifySlip` without the `succeeded` early return (failed the verify test); `CompleteRefund` without the `completed` early return (failed the complete test).

## Not controlled (stated plainly)
The refusal tests (reject slip, refund approve/reject, lift) pin that the repeat is refused and changes nothing; I did not weaken their guards one by one. The paid-cancel, reschedule, check-in, complete, no-show and slip tests have only the expiry-call control, not a guard-weakening one.

## Limits
- One body per route; other states of the booking were not enumerated. The check covers the 13 listed tables, not every table.
- Cancel was examined as staff cancel of a paid booking and as a player cancel of an unpaid hold; a paid booking cancelled by the player was not.
- Not examined: other routes of slices 27, 28 and 30 (nine unwrapped POST routes, an owner decision); notification routes (read, read-all: read-all was tested in slice 38).
- The 24-hour window is still provisional; a longer window only moves the problem.
- No independent review (self-review by the author); the pull request is stacked and cannot merge before pull requests 34, 36 to 40, 42, 43 and 44.

## Rulings made while building
1. Paid cancel is examined through the staff cancel world (the player-side world has no confirmed booking with a refund path); the player cancel is covered only for an unpaid hold.
2. Same effect with a different answer is pinned as such (not as a defect), because the rule agreed in design is about second effects.

## Decisions that can force rework (the owner's)
Whether the blackout create should refuse a repeated span or carry a natural key; whether an error answer to a late retry (409) is acceptable for clients; the final window length.
