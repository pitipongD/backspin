# Phase 1 slice 20 (Troops): handoff note for review

**Status:** Draft, 2026-12-26, branch `phase1-slice20-player-writes`, cut from the tip of `phase1-slice19-player-access` (stacked; pull requests 10 to 20 are open). Change record: `CHANGE_RECORDS/2026-12-26-phase-1-slice-20-waiver-extension.md` (Extension 21). Design: `docs/superpowers/specs/2026-12-26-phase1-slice20-player-writes-design.md`; plan: `docs/superpowers/plans/2026-12-26-phase1-slice20-player-writes.md`.

**What this is not:** cancel, refund or reschedule by players (slice 21), a reviewed permission system, or protection against code that leaves the actor unset or against SQL injection in the API process. No independent review.

## What was built
| Area | Files |
|---|---|
| `bookings.hold_expires_at`; `app.current_actor()`; RESTRICTIVE policies for `backspin_app` in actor mode (9 tables denied, 7 read-only, 5 own-booking writes) | `backend/migrations/0021_player_writes.sql` |
| SQL test: staff unchanged, empty actor, own rows writable, others' rows and configuration not, court row lock still works, completeness (every RLS table classified) | `backend/tests/sql/rls_customer_actor_test.sql` |
| `Pool.WithActorTx`, `ActorCustomer` | `internal/platform/database/database.go`, `customer_test.go` |
| Hold expiry copy set in `Create`, cleared in `apply`; booking row inserted before the hold | `internal/booking/booking.go`, `hold_expiry_integration_test.go` |
| `internal/player`: `Hold`, `CreateIntent`, `SubmitSlip`, cap under a per-user advisory lock counted across venues | `internal/player/player.go`, `player_integration_test.go` |
| Routes `POST /api/v1/booking-holds`, `/payment-intents`, `/payment-intents/:id/slip`; `hold_expires_at` in the player's booking views; error mapping | `internal/platform/httpapi/player_write_routes.go`, `player_routes.go`, `staff_routes.go` (`serviceFailure`), `auth.go` (`AuthOptions.Player`), `server.go` |
| `PLAYER_MAX_ACTIVE_HOLDS` (default 3, 1 to 20), wiring | `internal/platform/config/config.go`, `cmd/api/main.go` |
| Contract: three operations implemented | `contracts/openapi/openapi-v1.json`, `internal/contract/contract_test.go` |

## Verified by actual runs (2026-12-26)
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **438 passed, 0 failed, 0 skipped** (406 before; 32 new). 18 SQL test files (17 before). Contract, httpapi, player, database and booking packages passed `-race -count=5`.
- Negative controls, each failed the intended test and was restored. Policies: bookings update policy dropped, `current_actor()` always null, occupancy insert opened, venues update policy dropped, memberships policy dropped, idempotency insert opened, courts update `USING` closed. Hold expiry: never cleared, never set. Player service: hold not in actor mode (race test failed), no advisory lock (parallel test failed), cap ignored, intent resolved without the id, intent run as another user. Routes: user id accepted from the body, key check removed from the slip route (first not caught, test added, then caught), cap error unmapped.

## Process disclosure
Tests were written and seen failing before each part. Three things I found by running, not by design: (1) a closed UPDATE policy makes `FOR SHARE/UPDATE` return zero rows without error, which would have disabled the court lock; fixed with `USING (true)` plus `WITH CHECK`; (2) the duplicate-slip check reads other customers' intents, so reads are not confined in actor mode; (3) `booking.Create` needed the booking row before the occupancy row. The unreleased migration 0021 was edited and re-applied locally once (policy fix) by deleting its row from `schema_migrations` and dropping its objects; it is not published anywhere. One tool call of mine that would have discarded uncommitted edits was blocked and not run. Two tests of mine were wrong at first (an hour colliding with another fixture booking; an expected status).

## Rulings made while building
1. **Reads stay organization-wide in actor mode** for bookings, intents, events and occupancy (duplicate-slip and overlap checks need them); only writes are confined. A handler bug could read organization rows in actor mode; the read routes use the slice 19 customer role.
2. **`ErrRaceWithExpiry` is `occupancy.ErrSlotUnavailable`** (409): when a hold expires between the clearing step and the hold, the player's transaction cannot delete the other player's row, so the insert loses on the exclusion constraint. A truly taken slot gives the same answer.
3. **The cap is checked after `Create`**, inside the same transaction under the advisory lock, counting with `SET LOCAL ROLE backspin_customer` so it sees the player's own bookings in every organization; this makes a retried hold return the first booking even at the cap, and a refusal rolls everything back.
4. **Missing or short `Idempotency-Key` is 400**, as on the staff routes (the plan said 422). Keys are not stored for these routes beyond the hold's own key in `idempotency_keys`.
5. **Generic error codes:** every conflict is 409 `CONFLICT`, every validation 422; the contract's domain codes (`BOOKING_SLOT_UNAVAILABLE`, `DUPLICATE_SLIP`) are not emitted. A known gap against the contract text.
6. **Cap configuration is an environment setting** read at start-up, not a venue field.
7. A retried intent request returns the active intent with 201 (the contract names only 201).
8. Courts for holds must be `active` in a published venue; anything else is 404.

## Not built, not verified
Cancel, refund and reschedule by players; slip image upload; domain error codes; anonymous booking. No test with a real client or behind a proxy. No independent review of migration 0021 or `internal/player`. A production owner role bound by row-level security was not tried. Timing differences between "not found" and other answers were not measured. Concurrency was tested with 8 parallel requests per run, not under load.

## Decisions that can force rework
Whether actor-mode reads should be confined (needs another way to detect duplicate slips); whether a 409 on the expiry race is acceptable to clients (an automatic retry is the alternative); whether the cap should become a venue policy; the cap value.
