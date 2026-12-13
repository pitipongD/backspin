# Phase 1 slice 1 (Troops): handoff note for review

**Status:** Draft, written 2026-12-13 on branch `phase1-slice1-troops`. Built under `CHANGE_RECORDS/2026-12-13-phase-1-slice-1-waiver-extension.md`; no requirement is approved and nothing here is a decision. Plan: `docs/superpowers/plans/2026-12-13-phase1-slice1-court-inventory-pricing-occupancy.md`.

## What was built
| Area | Files | Covers |
|---|---|---|
| Venue, venue policy values, court, weekly hours | `backend/migrations/0004_venues_courts.sql`, `backend/internal/court` | BR-002, T1-AC-009 |
| Versioned price rules and price resolution | `0005_price_rules.sql`, `backend/internal/pricing` | DR-28, T1-AC-098, TJ-R6 (band boundary as data) |
| Court occupancy, holds, release, expiry | `0006_court_occupancy.sql`, `backend/internal/occupancy` | ADR-014, T1-AC-015, 016, 018, 091, 094, 244 |
| Blackouts | `0007_court_blackouts.sql`, `internal/occupancy/blackout.go` | ADR-014 item 6, T1-AC-010, 087 |
| Test support and seed | `internal/platform/testdb`, `backend/seeds/troops_sukumwit_dev.sql`, `scripts/db.sh seed` | dev only |
| SQL tests | `backend/tests/sql/rls_venues_courts_test.sql`, `rls_price_rules_test.sql`, `occupancy_privileges_test.sql` | ADR-013 isolation |

## Verified by actual runs (2026-12-13)
- `bash scripts/check.sh` exit 0: secret scan, traceability, migrations, `gofmt`, `go vet`, `go build`, `go test -race ./...`, frontend build, `npm audit`, all SQL tests.
- 34 Go tests in `court`, `pricing` and `occupancy` passed, 0 failed, 0 skipped (they need the local database).
- Negative control: with the exclusion constraint dropped, `TestHold_T1_AC_015_ParallelOverlapExactlyOneWins` failed (`wins=50 lost=0`); the constraint was restored and the test passed again.
- 50 parallel overlapping holds: exactly one wins. 20 rounds of a parallel hold and blackout: never both.

## Not built, not verified
- No HTTP endpoints, identity, authorization middleware, audit events or OpenAPI (items 3, 4, 12). The code is tested at database and service level only.
- No booking table, state machine, quote persistence, cancellation-policy snapshot, payment or webhook (items 8, 9). `court_occupancy.source_id` has no foreign key yet.
- Not run: load tests, vulnerability scan, SAST, frontend lint, a consistency job for occupancy versus bookings (ADR-014 item 9).
- The release of freed ranges to a blackout when a conflicting booking is cancelled (ADR-014 item 6, last sentence) is not built; conflicts are only reported (T1-AC-010 waits for REQ-003 OD-1).
- Court activation checks surface, capacity, published venue, operating hours and a published price rule. The price-rule check and its test were added in one step, so that one failure was not observed before the code existed.
- The seed uses invented placeholder values for courts, hours, hold duration and absolute prices; only the facts quoted from the PDF are Troops values.

## Rulings made while building (proposals for the reviewer)
1. A court rule always beats a venue rule; an explicit date range beats a weekly pattern only within the same level. DR-28 does not settle court-weekly versus venue-holiday.
2. Rounding is half up per line, provisional until finance decides DR-07.
3. Occupancy rows are never updated; runtime role may insert and delete, worker may delete (expiry). ADR-014 item 10 does not say who may delete.
4. A hold's idempotency key is its `source_id` (T1-AC-244 is [PROPOSED]); an expired hold with the same source is replaced.
5. Overnight operating windows and holds that cross local midnight are refused until REQ-003 OD-3 is decided.
6. Venue and court rows are never deleted; hours windows are closed with `effective_to` and replaced.
7. `venue_policies` has no column defaults, so every venue must state its values (DR-25).
8. The migrations 0001 to 0003 were edited for the BACKSPIN rename (see CHANGELOG); the local database was rebuilt as a new volume.

## Decisions that can force rework
DR-53 (does `completed` keep its occupancy row), DR-55 (late-payment re-claim), REQ-003 OD-1 (conflict resolution) and OD-3 (overnight hours), DR-07 (rounding), DR-25 values, DR-10 policy, DR-04 identity.
