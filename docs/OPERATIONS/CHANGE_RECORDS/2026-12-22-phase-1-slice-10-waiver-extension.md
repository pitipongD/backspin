# Change record: Extend the Phase 1 entry-gate waiver to slice 10 (daily availability grid with prices)

- **Date:** 2026-12-22
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` items 5 to 8 (availability query of T1-REQ-005, T1-AC-097 and T1-AC-235); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 9 extension records; design `docs/superpowers/specs/2026-12-22-phase1-slice10-availability-grid-design.md`; plan `docs/superpowers/plans/2026-12-22-phase1-slice10-availability-grid.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-22: asked for the next slice, chose a grid of slots with prices, chose to compute it in Go, approved the written design and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Adds the package `internal/availability`: `Day` returns, for one court and one venue-local date, every slot inside the operating windows with its price and, when it cannot be booked, one reason (`past`, `beyond_horizon`, `no_price`, `occupied`). It reuses the booking rules (`occupancy.ValidateRequest`, `PaddedRange`, `pricing.Resolve`) and is tested against `booking.Create` for every slot of a mixed day. One draft operation, `GET /courts/{id}/availability`, is added to the OpenAPI contract draft.

Waives the unmet entry gates (approved requirements, DR-04, REQ-004) **only** for that scope.

Not waived and not started: any HTTP handler, authentication, public read of published venues by non-members, horizon per role (TJ-R2), multi-slot or multi-day queries, quote persistence, caching, performance targets.

## Why
Troops replaces a Google Sheet that shows free hours and prices per court per day. The platform has the data but no read that answers what can be booked and for how much.

## Impact
One new Go package, one contract operation and its tests, documentation. No migration, no new dependency, no change to existing behaviour, no change to roles or privileges (the read runs in the venue owner's tenant transaction).

## Risks and rollback
The grid is advisory (BR-003, BR-005): the hold and the server quote decide. The path and codes are proposals for the API review. Rollback: revert the slice branch.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Decide the public read path (REQ-004, DR-04) and the horizon per role (TJ-R2).
