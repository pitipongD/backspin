# Phase 1 slice 21 (Troops): handoff note for review

**Status:** Draft, 2026-12-27, branch `phase1-slice21-player-cancel`, cut from the tip of `phase1-slice20-player-writes` (stacked; pull requests 10 to 21 are open). Change record: `CHANGE_RECORDS/2026-12-27-phase-1-slice-21-waiver-extension.md` (Extension 22). Design: `docs/superpowers/specs/2026-12-27-phase1-slice21-player-cancel-design.md`; plan: `docs/superpowers/plans/2026-12-27-phase1-slice21-player-cancel.md`.

**What this is not:** reschedule by players, approve/reject/complete refund routes, staff cancellation, ledger entries. A requested refund waits for staff routes that do not exist yet. No independent review.

## What was built
| Area | Files |
|---|---|
| Actor-mode policies for `refunds` and `audit_events` (0021's blanket policies replaced) | `backend/migrations/0022_player_cancel.sql` |
| SQL test: valid own refund and audit inserts, forged refunds and audit events, no audit read, completeness lists | `backend/tests/sql/rls_customer_actor_test.sql` |
| `Service.Cancel`, `ErrNotCancellable` | `internal/player/player.go`, `cancel_integration_test.go` |
| Route `POST /api/v1/bookings/:id/cancel`, error mapping (`ErrNotCancellable`, `ErrNoCancellationPolicy`, `ErrOverRefund` are 409) | `internal/platform/httpapi/player_write_routes.go`, `staff_routes.go`, `player_cancel_routes_integration_test.go` |
| Contract: `cancelBooking` implemented | `contracts/openapi/openapi-v1.json` |

## Verified by actual runs (2026-12-27)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **455 passed, 0 failed, 0 skipped** (438 before; 17 new). 18 SQL test files. httpapi, player and database packages passed `-race -count=5`.
- Negative controls that failed the intended test and were restored. Policies: refund insert without the initiator rule, without the own-booking rule, audit insert without the actor rule, audit select left open. Service: start check removed, initiator venue, ownership resolve broken, reason cap removed. Routes: user id accepted from the body, key check removed, `ErrNotCancellable` unmapped, user id added to the answer.

## Controls that did not fail (honest list)
1. **Refund update policy left open:** the app role has no UPDATE privilege on `refunds`, so the privilege error replaces the policy's refusal; the policy is defence in depth with no test that can fail on it alone. The same holds for audit update and delete.
2. **Cancel not run in actor mode:** `Cancel` with a plain tenant transaction passed all tests. The DB confinement is proven by the SQL test, not by a Go test of this service; a mistake that drops the actor setting in `Cancel` would be caught only by review.
3. **Route-level reason check removed:** did not build (unused import) and the service validates the same rule, so no test distinguishes them except the field name in the 422 body (`reason` at the route, `request` from the service). Not repeated.

## Process disclosure
Tests were written and seen failing first for the SQL test, `Cancel` (compile red) and the routes. Findings from running: the refund guard trigger locks the payment with `FOR UPDATE`, which in actor mode finds nothing for another player's payment, so forged refunds can fail in the trigger rather than the policy (the SQL test accepts either and has one row only the policy can refuse); the SQL seed needed intents inserted as `succeeded` because a refund requires one. One earlier tool call of mine in this branch was blocked by the harness and not run.

## Rulings made while building
1. **Start check** reads the booking before `CancelBooking` in the same transaction; a staff reschedule between the two could move the start (accepted, spec decision 4). A cancelled booking skips the check so repeats return the first result.
2. **Refunds are readable in actor mode for own bookings** because `CancelBooking` looks for the live refund and the refund total of the payment.
3. **The reason is capped at 500 characters** (runes) and trimmed before use; it is stored in the refund and audit event as given.
4. **The answer shows currency `THB`** as a constant: the refunds table only allows THB.
5. **Staff of the venue get 404** on this route, same body as an unknown booking; staff cancellation is another route and initiator.
6. **0022 replaces 0021's policies** (0021 is committed and not edited).
7. **`ErrNoCancellationPolicy` and `ErrOverRefund` are 409.**

## Not built, not verified
Reschedule by players; refund decision routes; staff cancellation; notifications; any timing comparison between "not found" and other answers; load behaviour of parallel cancels beyond 8 parallel calls at the service level; no independent review of migrations 0020 to 0022 and `internal/player`.

## Decisions that can force rework
Whether staff of the venue should also be able to cancel through this route with initiator venue (a different route is planned); whether a started booking may be cancelled with the policy's refund (now 409); the 500-character reason cap.
