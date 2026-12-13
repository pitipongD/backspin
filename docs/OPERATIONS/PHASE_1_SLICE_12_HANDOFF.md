# Phase 1 slice 12 (Troops): handoff note for review

**Status:** Draft, written 2026-12-24 on branch `phase1-slice12-daily-report`, cut from the tip of `phase1-slice11-late-payment-reclaim` (pull requests 10, 11 and 12 are open; merge them first). Built under `CHANGE_RECORDS/2026-12-24-phase-1-slice-12-waiver-extension.md` (extension 13). Design: `docs/superpowers/specs/2026-12-24-phase1-slice12-daily-report-design.md`; plan: `docs/superpowers/plans/2026-12-24-phase1-slice12-daily-report.md`.

**What this is not:** an API, a revenue report or an accounting close. The money figures are cash movements on the `bank_received` account and "booked value" is the price of bookings that stand. There is no handler and no authorization (DR-04); the read runs in the venue owner's tenant transaction.

## What was built
| Area | Files |
|---|---|
| `Day`: validates the date before any database access, loads the venue time zone (a missing or RLS-hidden venue is `ErrVenueNotFound`), computes the venue-local day window, and assembles the three sections | `backend/internal/report/report.go` |
| Money: ledger entries on `bank_received` for receipts (debits) and refunds (credits) posted in the window, reached through payment intent or refund to booking to venue; `foldMoney` keeps currencies apart | `backend/internal/report/money.go` |
| Bookings by status for bookings starting that day, booked value of confirmed, checked-in, completed and no-show bookings; open exceptions and open refunds | `backend/internal/report/bookings.go` |
| Tests: 14 in the package (3 pure on the day window, DST and bad dates; 1 on `foldMoney`; 10 database tests: bad date, hidden venue, empty venue, money, isolation, time zone, ledger oracle, bookings, open items, changes nothing) and 1 contract test | `report_test.go`, `integration_test.go`, `money_integration_test.go`, `bookings_integration_test.go`, `scenario_test.go` |
| Draft contract operation `getVenueDailyReport`, schemas `DailyReport`, `MoneyByCurrency`, `BookingDay`, `OpenItems`, mapping of the two errors; contract test extended | `contracts/openapi/openapi-v1.json`, `contracts/openapi/README.md`, `backend/internal/contract/contract_test.go` |

## Verified by actual runs (2026-12-24)
- `bash scripts/check.sh` exit 0 ("all local checks passed"); `go test -race -p 1 -count=1 -v ./...` exit 0: **297 passed, 0 failed, 0 skipped** (baseline 282; 15 new); 14 SQL test files (unchanged; no migration).
- The tests were written first and were seen failing (package missing, `foldMoney` undefined, empty money and booking sections, contract operation missing).
- The money figures are checked against sums the test takes straight from `ledger_entries` and against a venue of the same organization and another organization (no leakage).
- Negative controls, each failed the intended tests and was restored: the day window in UTC; refunds counted as received; the venue filter removed; booked value including cancelled and expired bookings; resolved exceptions listed as open.

## Not built, not verified
- HTTP handler and authorization; per-court and per-coach splits; date ranges; CSV or PDF; period closing and corrections (TJ-AC-24); snapshots; the coach settlement report (TJ-R9).
- Not run against a venue with real volume, so there is no performance figure and no index review for the report queries.
- No fresh-context review of the slice; the author reviewed their own work.

## Rulings made while building
1. The booked value is a list of `{currency, amount_minor}`, not a map named `booked_value_minor`: the contract test requires every `*_minor` property to be an integer, and a list matches the money section.
2. Refunds are dated by the ledger posting, not by the request or approval.
3. A booking that stands means status `confirmed`, `checked_in`, `completed` or `no_show`; `held` and `awaiting_payment` bookings are counted by status but carry no value.
4. The tests move ledger `posted_at` with the owner connection to fixed instants so results do not depend on the wall clock; bookings are created tomorrow (inside the horizon) and the bookings tests report tomorrow's date.
5. A multi-currency test goes through `foldMoney` because payments and refunds allow only THB today.

## Decisions that can force rework
What counts as revenue and the ledger accounts (DR-13, DR-14); who may read the report and with which role (DR-04); whether Troops needs a period close (TJ-AC-24); the API review of the path, the `date` parameter and the codes.
