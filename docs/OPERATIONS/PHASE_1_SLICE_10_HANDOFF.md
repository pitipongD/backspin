# Phase 1 slice 10 (Troops): handoff note for review

**Status:** Draft, written 2026-12-22 on branch `phase1-slice10-availability-grid`, cut from the tip of `phase1-slice9-expiry-sweeper` (pull request 10 is open; merge it first). Built under `CHANGE_RECORDS/2026-12-22-phase-1-slice-10-waiver-extension.md`; nothing here is a decision. Design: `docs/superpowers/specs/2026-12-22-phase1-slice10-availability-grid-design.md`. Plan: `docs/superpowers/plans/2026-12-22-phase1-slice10-availability-grid.md`. Nothing is committed yet.

**What this is not:** an API or a public catalogue. There is no handler, and the read runs inside the venue owner's tenant transaction, so a customer who is not a member of the organization cannot call it yet.

## What was built
| Area | Files |
|---|---|
| `Build` (pure): slots from the operating windows, price per slot, one reason per unavailable slot | `backend/internal/availability/availability.go` |
| `Day`: loads the court, venue policy, windows in force on the date, occupancy rows and published rules in one tenant transaction; `ErrCourtNotBookable` fails closed | `backend/internal/availability/load.go` |
| Tests: 11 pure, 6 database (one of them books every slot of three days) | `availability_test.go`, `integration_test.go` |
| Draft contract operation `GET /courts/{id}/availability`, schemas `AvailabilityGrid`, `AvailabilitySlot`, mapping of `availability.ErrInvalidDate`; contract test extended | `contracts/openapi/openapi-v1.json`, `internal/contract/contract_test.go` |

## Verified by actual runs (2026-12-22)
- `bash scripts/check.sh` exit 0; `go test -race -p 1 -v ./...`: **266 passed, 0 failed, 0 skipped** (baseline 248; 18 new); 13 SQL test files (unchanged).
- Each new test was seen failing first (package missing, `Day` undefined, missing operation and mapping).
- **Consistency with booking:** `TestDay_ConsistentWithBookingCreate` books (and rolls back) every slot of today, the horizon day and the day after with `booking.Create`, on a court with a booked slot plus buffer, a live hold, an expired hold, a blackout, a price gap and past slots. The grid and the booking agreed on both the answer and the reason for every slot. It found one real disagreement while being written: `booking.Create` prices before it checks policy, so the grid now reports `no_price` first, then `past` or `beyond_horizon`, then `occupied`.
- Six negative controls, each failed the intended tests and was restored: buffer ignored, expired holds treated as occupied, policy check skipped, price check skipped, an identifier field added to the slot, `effective_to` ignored when loading the hours.

## Not built, not verified
- HTTP handler; public read of published venues by non-members (REQ-004, DR-04); horizon per role (TJ-R2); several slots or several days in one call; quote persistence; caching; any performance measurement (the p95 target of the requirement is unspecified); overnight windows (REQ-003 OD-3, `ValidateWindows` rejects them).
- Not run against a venue in a timezone other than Asia/Bangkok, so daylight-saving transitions are untested.
- No fresh-context review of the slice.

## Rulings made while building
1. The oracle is `booking.Create`, not `CreateHold`, because only `Create` refuses a slot with no price rule (design amended).
2. Reason precedence follows `booking.Create`: `no_price`, then `past` / `beyond_horizon`, then `occupied`. A slot with two problems shows the first; the grid is advisory.
3. All occupancy states are `occupied`; a slot that can be priced carries its price even when taken; a day with no window is an empty list, not an error.
4. The contract slot has flat `amount_minor` and `currency` fields (as implemented) instead of the nested `price` of the plan. `ErrCourtNotBookable` keeps its existing 422 mapping although the operation also lists 404.
5. Test fixtures: the blackout sits at 21:00 to 22:00 so its buffer does not hide the expired-hold slot; operating hours are replaced from today (replacing from yesterday violates the table's date check); the probe test adds a court-wide price rule because `Create` prices before it checks the hours.

## Decisions that can force rework
REQ-004 and DR-04 (who may read availability and with which horizon), the API review of the path, the `date` parameter and the codes, a range query for the calendar view, DR-07 (price rounding shown per slot).
