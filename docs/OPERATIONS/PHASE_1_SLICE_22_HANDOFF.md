# Phase 1 slice 22 (Troops): handoff note for review

**Status:** Draft, 2026-12-28, branch `phase1-slice22-refund-routes`, cut from the tip of `phase1-slice21-player-cancel` (stacked; pull requests 10 to 22 are open). Change record: `CHANGE_RECORDS/2026-12-28-phase-1-slice-22-waiver-extension.md` (Extension 23). Design: `docs/superpowers/specs/2026-12-28-phase1-slice22-refund-routes-design.md`; plan: `docs/superpowers/plans/2026-12-28-phase1-slice22-refund-routes.md`.

**What this is not:** a DR-16 approval threshold, platform FIN or ADM roles, partial or automatic refunds, a player view of refund status, payouts. No migration. No independent review.

## What was built
| Area | Files |
|---|---|
| `RefundResolver` (refund to organization and venue through its booking) | `internal/platform/httpapi/resolve.go` |
| Routes `POST /api/v1/refunds/:id/approve`, `/reject`, `/complete`; `GET /api/v1/venues/:id/refunds`; `ErrSelfApproval` and `ErrRefundState` are 409 | `internal/platform/httpapi/staff_routes.go` |
| Tests | `refund_routes_integration_test.go`, `refund_list_integration_test.go` |
| Contract: three operations implemented, `listVenueRefunds`, schema `Refund` | `contracts/openapi/openapi-v1.json` |

## Verified by actual runs (2026-12-28)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **469 passed, 0 failed, 0 skipped** (455 before; 14 new). 18 SQL test files (unchanged). The httpapi package passed `-race -count=5`.
- Negative controls that failed the intended test and were restored: guard removed from reject, decider not the caller, request body echoed, key check removed, resolver finding another venue, self-approval unmapped; list: venue filter dropped, `requested_by` added, limit removed, status unvalidated, order reversed.

## Process disclosure
Tests were written and seen failing before the code (the refund routes returned 404). Three controls first passed and exposed weak tests of mine, which I strengthened and then re-ran: the function and venue checks were only tried on `approve` (now all three actions), the key test sent a body that every action refuses for another reason, and the echo control used bytes that serialise as base64. A first version of the route code shared per-request variables between concurrent requests; I rewrote it before running it. One earlier tool call of mine in this project was blocked by the harness and not run.

## Rulings made while building
1. **Function `bookings.manage`, no amount threshold** (owner decision; DR-16 open): any amount can be decided by a holder of the function other than the requester.
2. **The approver may also complete** (owner decision).
3. **Venue scope:** staff of another venue of the same organization get 403, staff of another organization 404 (existing guard behaviour), one denial event each.
4. **Repeats:** approve or reject on a decided refund is 409; complete on a completed refund is 200 and posts once.
5. **List:** at most 100 items, newest request first, no paging; default status filter is requested and approved; the player's cancellation reason is shown to staff.
6. **Complete stores the trimmed reference**; reference 1 to 200 characters, reject reason 1 to 500, both after trimming.
7. **No migration:** the staff paths use the tenant policies that already allow refunds, ledger and audit.

## Not built, not verified
Threshold and roles; behaviour when two staff decide at once beyond the parallel complete test; a list beyond 100 rows; any timing comparison between 403 and 404; no independent review of slices 14 to 22.

## Decisions that can force rework
DR-16 (who may decide which amounts); whether completion needs a third person; whether the function should become a dedicated `refunds.decide`.
