# Phase 1 slice 24 (Troops): handoff note for review

**Status:** Draft, 2026-12-30, branch `phase1-slice24-error-contract`, cut from the tip of `phase1-slice23-staff-cancel-reschedule` (stacked; pull requests 10 to 24 are open). Change record: `CHANGE_RECORDS/2026-12-30-phase-1-slice-24-waiver-extension.md` (Extension 25). Design: `docs/superpowers/specs/2026-12-30-phase1-slice24-error-contract-alignment-design.md`; plan: `docs/superpowers/plans/2026-12-30-phase1-slice24-error-contract-alignment.md`.

**What this is not:** a new feature or route; reschedule by players; a change to guards, 401 or the 404 rules. No migration. No independent review.

## What was built
| Area | Files |
|---|---|
| Table `domainErrors` (name, error, status, code), `writeDomainError`, `domainFor` | `internal/platform/httpapi/domain_errors.go` |
| `serviceFailure` uses the table; 404 stays generic; reschedule court errors carry `new_court_id` plus the code; route-level 422 checks kept (hold end after start, slip reference length, blank no-show and rejection reasons) | `staff_routes.go`, `player_write_routes.go` |
| Tests | `domain_errors_integration_test.go`, `domain_errors_contract_test.go`; old status pins updated in five existing test files; helper methods moved to the shared world |
| Contract | `x-domain-errors`: `player.ErrNotFound`, `player.ErrNotCancellable`, `player.ErrTooManyHolds`; contract test scans `player` |

## Verified by actual runs (2026-12-30)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **489 passed (top-level), 0 failed, 0 skipped** (481 before; 8 new). 18 SQL test files (unchanged). httpapi, player and contract packages `-race -count=5` passed.
- Controls that failed the intended tests and were restored: domain code on 404, self approval left 409, court not bookable left 404, invalid input left 422, `TooManyHolds` row missing, reschedule without the field, notice left 409; two-way test: table status only, contract code only, table row deleted, new `Err` in `player`.

## Process disclosure
Tests were written and seen failing first. Two controls (domain code on the 404 branch; invalid input left at 422) first passed because no route reaches those branches, so I added a direct test of `serviceFailure` and repeated them. Several of my own tests had fixture mistakes found by the first runs (the reschedule world had no player service, so the cancel route did not exist there; a hold slot already taken; a payment lookup by booking). Three route tests that pin body validation failed with 400 after the table change, which the approved rule ("service-level invalid input 400, routes' own validation 422") did not intend, so I added route-level checks to keep those at 422 instead of changing the tests. Self-review only; no subagent.

## Rulings made while building
1. **Contract table is the authority** for status; every change is listed in the change record.
2. **404 stays generic** (`NOT_FOUND`), also for the table's 404 rows; those codes are descriptive only.
3. **Hold on an unknown or non-public court is 422 `COURT_NOT_BOOKABLE`** with one body for both (the court is the caller's input and is public venue data); the availability grid keeps its 404 because it hides ids.
4. **Route checks kept at 422**: hold end not after start, slip reference over 200, blank no-show reason, blank slip rejection reason (they were 422 through the service before).
5. **`player.ErrNotCancellable`** is the same value as `booking.ErrNotCancellable`; both have rows.
6. **Not in the table, listed with reasons in the test:** date checks of the availability and report routes (table says 400, the routes answer 422 field errors), the report 404, the pricing errors (not mapped; unverified whether any route can raise them, which would be a 500), `refund.ErrNoPolicy`.
7. **Message** stays the generic text of the status.

## Not built, not verified
Whether a hold at an unpriced time can raise a pricing error and answer 500; the date-check status question; responses of routes that were not exercised by a test of their own (for example slip verification outcomes); no independent review of slices 14 to 24.

## Decisions that can force rework
Whether date-check errors should become 400 as the table says or the table should say 422; whether pricing errors need rows once a route can raise them.
