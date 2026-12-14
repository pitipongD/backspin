# Phase 1 slice 19 (Troops): handoff note for review

**Status:** Draft, 2026-12-25, branch `phase1-slice19-player-access`, cut from the tip of `phase1-slice18-staff-routes` (stacked; pull requests 10 to 19 are open). Change record: `CHANGE_RECORDS/2026-12-25-phase-1-slice-19-waiver-extension.md` (Extension 20). Design: `docs/superpowers/specs/2026-12-25-phase1-slice19-player-access-design.md`; plan: `docs/superpowers/plans/2026-12-25-phase1-slice19-player-access.md`.

**What this is not:** player writes (hold, pay, cancel), a reviewed permission system, or protection against SQL injection in the API process. No independent review.

## What was built
| Area | Files |
|---|---|
| Role `backspin_customer` (NOLOGIN, NOBYPASSRLS), SELECT-only grants with column grants on occupancy, intents, events and refunds, customer policies; `backspin_app` member with `INHERIT FALSE, SET TRUE` | `backend/migrations/0020_customer_role.sql` |
| SQL test: public data, own rows, hidden columns, denied tables, no writes, role flags, completeness (every public table classified) | `backend/tests/sql/rls_customer_test.sql` |
| `Pool.WithCustomerTx` (`SET LOCAL ROLE`, user id only, no organizations) | `internal/platform/database/database.go`, `customer_test.go` |
| `StaffOrPlayer` guard, `notFoundOrDenied` | `internal/platform/httpapi/audience.go` |
| Routes: `GET /api/v1/venues`, `/venues/:id`, `/venues/:id/courts`, `/me/bookings`; `/bookings/:id` and `/courts/:id/availability` serve both audiences | `player_routes.go` (availability moved out of `staff_routes.go`) |
| Contract: four operations added, `getBooking` implemented (`{booking}` as `BookingResult`) | `contracts/openapi/openapi-v1.json` |
| 16 new tests (7 database, 9 player routes), one staff test rewritten | `customer_test.go`, `player_routes_integration_test.go`, `staff_routes_integration_test.go` |

## Verified by actual runs (2026-12-25)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **406 passed, 0 failed, 0 skipped** (390 before; 16 new). 17 SQL test files (16 before). The httpapi and database packages passed `-race -count=5`.
- Negative controls, each failed the intended test and was restored. Policies and grants: venues policy opened, bookings policy opened, `source_id` granted, UPDATE granted, ledger granted, a table added without classification, `INHERIT TRUE`. `WithCustomerTx`: no role switch (5 tests failed), session-level `SET ROLE` (leak test failed). Routes: `/me/bookings` in the tenant view, everyone treated as staff, a denial event for every 404. One control (everyone treated as staff) first failed to build and was redone validly.

## Process disclosure
Tests were written and seen failing before each part (SQL: role missing; database: undefined method; routes: 404). The development database holds the real pilot venue, so the SQL test counts only its own synthetic ids.

## Rulings made while building
1. **No login, password or pool for the role** (the design text mentioned them): membership with `SET LOCAL ROLE` gives the same isolation without a new secret. Limit above.
2. **Public data through policies and column grants, not a view or a definer function**: the tables use FORCE row-level security and the owner is bound by it.
3. **Availability and one booking serve both audiences** on the contract's single path. Staff with the function get the tenant view; everyone else the customer view.
4. **Players cause no `authz.denied` events.** Staff of the resource's organization lacking the function get 403 plus one event only when the customer view also finds nothing (someone else's booking, a non-public court). Reading their own booking, or public availability, is served without an event. This replaces the plan's wording that such staff always get 403 (a staff member who also plays could not read their own booking).
5. **The hold expiry is omitted from the player's booking view.** It lives in occupancy rows; granting `source_id` would reveal other bookings' ids. Slice 20 decides how to expose it.
6. Courts visible to players are `active` or `maintenance` in a published venue; availability treats a non-active court as not bookable (404).
7. `GET /bookings/:id` answers `{booking}` (the contract's `BookingResult`), for staff and players.
8. Staff behaviour change: availability for a published court is public, so staff without `bookings.view` get the player grid instead of 403 (test `TestAvailability_StaffWithoutBookingsViewGetsThePlayerView`).

## Not built, not verified
Player writes, hold cap, anonymous browsing, pagination beyond a 100-row limit, the hold expiry for players, MFA. No test with a real client or behind a proxy. No independent review of the migration or policies; the role was exercised through its tests only, and a production owner role bound by row-level security was not tried.

## Decisions that can force rework
How players write (organization context, or definer functions, or a second role with write policies); where the hold expiry of a player's booking comes from; whether prices and policies should be public before sign-in.
