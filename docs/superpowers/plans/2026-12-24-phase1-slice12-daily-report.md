# Phase 1 Slice 12 (Troops): Daily Venue Report Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `report.Day` answers, for one venue and one venue-local date, what money moved (by ledger posting day) and what bookings were played (by play day), plus what is still open now.

**Architecture:** A new read-only package `internal/report`, computed live by a few aggregate SQL queries in the caller's tenant transaction, in the style of `internal/availability`. No migration, no table, no dependency.

**Tech Stack:** Go 1.27.4, pgx v5, PostgreSQL 18, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-24-phase1-slice12-daily-report-design.md`

## Global Constraints

- No new dependency, no migration, no new privilege: the runtime role already reads `ledger_*`, `bookings`, `payment_intents`, `refunds`, `payment_exceptions` under RLS.
- Day boundaries are venue-local: `[local midnight, next local midnight)` using `venues.timezone`. Never UTC.
- Money is integer minor units plus a currency code. Output never uses the words "revenue" or "income"; booked value is labelled `booked_value_minor`.
- Money = `ledger_entries` on the `bank_received` account: `received_minor` = debits of transactions of kind `receipt`; `refunded_minor` = credits of kind `refund`; `net_minor = received - refunded`. Refunds are split by `refunds.kind` (`cancellation`, `late_payment`).
- Booked value counts statuses `confirmed`, `checked_in`, `completed`, `no_show` only.
- Commits: none in this plan; the user asks for the commit. Create branch `phase1-slice12-daily-report` from the tip of `phase1-slice11-late-payment-reclaim` before the first edit.
- Test env: `/private/tmp/claude-501/s/903802699700/scratchpad/env.sh` exports the three `TEST_DATABASE_*` variables from `.env` (never print it); run Go tests with `-p 1`; give long commands a `-timeout`. Gate: `bash scripts/check.sh` (put `/Applications/Docker.app/Contents/Resources/bin` on PATH).

## Review Focus

- A posting at 23:30 Bangkok time belongs to that local day, 00:30 to the next; the same instants in a venue in another time zone land on the days of that zone.
- Another venue of the same organization and another organization must not leak into any figure (venue filter and RLS).
- A receipt later fully refunded: both appear on their own posting days; neither is netted away within a day they do not share.
- A venue with no activity returns zeros and the full status list, not an error; a missing or RLS-hidden venue returns `ErrVenueNotFound`; a bad date returns `ErrInvalidDate` before any database access.
- Two currencies (a synthetic second currency row) are never summed together.
- Calling `Day` changes nothing (row counts before and after).

---

### Task 1: Package `report`: types, validation, venue and day window

**Files:**
- Create: `backend/internal/report/report.go`
- Test: `backend/internal/report/report_test.go` (pure) and `backend/internal/report/integration_test.go` (database)

**Interfaces:**
- Produces:
  - `var ErrInvalidDate`, `var ErrVenueNotFound` (`errors.New`, messages prefixed `report:`).
  - `type MoneyByCurrency struct { Currency string; ReceivedMinor, RefundedMinor, NetMinor int64; Receipts, Refunds int; RefundedByKind map[string]int64 }` (`json:"received_minor"` etc.; map keys `cancellation`, `late_payment`).
  - `type BookingDay struct { ByStatus map[string]int; BookedValueMinor map[string]int64 }` (booked value per currency).
  - `type ExceptionOpen struct { Kind string; Count int; AmountMinor int64 }`, `type RefundOpen struct { Status string; Count int; AmountMinor int64 }`, `type Open struct { Exceptions []ExceptionOpen; Refunds []RefundOpen }`.
  - `type Report struct { VenueID, Timezone, Date string; Money []MoneyByCurrency; Bookings BookingDay; Open Open }`.
  - `func Day(ctx context.Context, tx pgx.Tx, venueID, date string) (Report, error)` — no `now` parameter is needed: open items are read as they are in the transaction.
  - `func dayWindow(tz *time.Location, date string) (from, to time.Time, err error)` (unexported, pure; `ErrInvalidDate` for anything that is not a real `YYYY-MM-DD`, using `time.ParseInLocation` with `"2006-01-02"` and a round-trip check).

- [ ] **Step 1: Write failing tests.** Pure: `TestDayWindow_Bangkok` (`2026-12-24` → `2026-12-23T17:00Z` to `2026-12-24T17:00Z`), `TestDayWindow_OtherZone` (`America/New_York`, a winter date and a date across the US spring DST change giving a 23 h day), `TestDayWindow_RejectsBadDates` (`""`, `2026-13-01`, `2026-02-30`, `2026-1-1`, `24/12/2026`, `2026-12-24T00:00` all `ErrInvalidDate`). Database: `TestDay_BadDateBeforeAnyQuery` (a nil `tx` must not panic: `Day(ctx, nil, id, "nope")` returns `ErrInvalidDate`), `TestDay_UnknownOrHiddenVenue` (random UUID, and a venue of the other organization read in organization A's context, both `ErrVenueNotFound`), `TestDay_EmptyVenueReturnsZerosAndFullStatusList` (a fresh venue: `Money` empty slice, `ByStatus` has every status of `booking.Statuses()` with 0, `Open` slices empty and non-nil).
- [ ] **Step 2: Run to verify they fail.** Run: `go test -p 1 ./internal/report -count=1 -timeout 120s`. Expected: build failure `undefined: Day` / package missing.
- [ ] **Step 3: Implement** types, `dayWindow`, and `Day` skeleton: validate date, load `venues.timezone` for the venue under RLS (no row → `ErrVenueNotFound`), compute the window, return the zero report with the full status map. Import `booking` only for `booking.Statuses()`.
- [ ] **Step 4: Run to verify they pass.** Same command. Expected: ok.

### Task 2: Money section from the ledger

**Files:**
- Modify: `backend/internal/report/report.go` (money query), add `backend/internal/report/money.go` if the file grows past a screen
- Test: `backend/internal/report/money_integration_test.go` (new)

**Interfaces:**
- Consumes: `Day` skeleton, `dayWindow` (Task 1).
- Produces: `Report.Money` filled, sorted by currency. Query shape: ledger entries on the `bank_received` account joined to `ledger_transactions` (`posted_at` in the window, kind `receipt` or `refund`), mapped to the venue through `payment_intents.booking_id → bookings.venue_id` (receipt) or `refunds.booking_id → bookings.venue_id` (refund, also giving `refunds.kind`). One grouped query per kind is fine; no per-row loops.

- [ ] **Step 1: Write failing tests** with the real services (payment package exported API: `CreateIntent`, `SubmitSlip`, `VerifySlip`, `CancelBooking` with `CancelInput`, `RefundForException`, `ApproveRefund`, `CompleteRefund`; `booking.Create`; fixture `testfixture.New`, `testfixture.Tomorrow`): (a) two confirmed bookings of 600.00 and 300.00 at one venue, one cancelled with a 50% refund completed → on the posting day `received_minor = 90000`, `refunded_minor` = the refund amount, `net_minor` consistent, `Receipts = 2`, `Refunds = 1`, `RefundedByKind["cancellation"]` set. (b) late-payment refund counted under `late_payment` (booking verified after its start with `now` passed in). (c) A booking and receipt at a second venue of the same organization and one in organization B do not change the first venue's numbers. (d) Time zone: set the ledger transaction's `posted_at` with the owner connection to `2026-12-24 16:30+00` (23:30 Bangkok) and `2026-12-24 17:30+00` (00:30 next day): the first lands on `2026-12-24`, the second on `2026-12-25`. (e) Oracle: the report's received and refunded for the window equal a direct `SELECT sum(amount_minor) FROM ledger_entries ...` the test writes itself (no join through the report's own query shape: use `ledger_transactions.reference_id` lookups by id lists collected from the services' results). (f) Net over a wide window, summed day by day, equals the `bank_received` balance of that venue's transactions. (g) Two currencies are never summed: `payment_intents` and `refunds` allow only THB, so this is a pure test of the unexported `foldMoney(rows []moneyRow) []MoneyByCurrency` (rows with currencies `THB` and `USD` fold into two entries sorted by currency, with `net = received - refunded` per entry); the SQL feeds `foldMoney` and nothing else sums money.
- [ ] **Step 2: Run to verify they fail.** Run: `go test -p 1 ./internal/report -run Money -count=1 -timeout 200s`. Expected: money fields are zero.
- [ ] **Step 3: Implement** the queries and `foldMoney`.
- [ ] **Step 4: Run to verify they pass.** Same command, then the whole package. Expected: ok.
- [ ] **Step 5: Negative controls** (restore each): compute the window in UTC → (d) fails; treat a refund as `received` → (a) fails; remove the venue filter → (c) fails.

### Task 3: Bookings and open-items sections

**Files:**
- Modify: `backend/internal/report/report.go`
- Test: `backend/internal/report/bookings_integration_test.go` (new)

**Interfaces:**
- Consumes: Task 1 skeleton and window; Task 2 test helpers (move the scenario builders into a `scenario_test.go` helper file in this package when the second test file needs them).
- Produces: `Report.Bookings` (status counts for bookings whose `starts_at` is inside the window; `BookedValueMinor` per currency over statuses `confirmed`, `checked_in`, `completed`, `no_show`) and `Report.Open` (`payment_exceptions` with `status = 'open'` grouped by kind with the amount of the linked intent; `refunds` in `requested` or `approved` grouped by status), both limited to the venue through `bookings.venue_id`.

- [ ] **Step 1: Write failing tests:** (a) bookings on the day in several states (confirmed, checked in and completed, no-show, cancelled, expired, held) give the exact per-status counts and a booked value that excludes cancelled and expired; a booking on the next local day is not counted; (b) a booking at 23:30 Bangkok local on the day counts for that day (starts_at in UTC is the previous calendar day for UTC readers); (c) open items: one open `late_payment` exception, one open `amount_mismatch` exception, one refund `requested` and one `completed` → only the open ones are listed with their amounts, resolved exceptions and completed refunds are absent; (d) open items ignore the requested date (same values for any date); (e) another venue's exceptions and refunds are excluded; (f) `TestDay_ChangesNothing`: row counts of `bookings`, `ledger_transactions`, `payment_exceptions`, `refunds`, `audit_events` are equal before and after two calls.
- [ ] **Step 2: Run to verify they fail.** Run: `go test -p 1 ./internal/report -run 'Bookings|Open|ChangesNothing' -count=1 -timeout 200s`. Expected: counts are zero.
- [ ] **Step 3: Implement** the two queries.
- [ ] **Step 4: Run to verify they pass.** Whole package. Expected: ok.
- [ ] **Step 5: Negative controls** (restore each): count `cancelled` and `expired` in booked value → (a) fails; include resolved exceptions → (c) fails.

### Task 4: Draft contract, documentation, gate

**Files:**
- Modify: `contracts/openapi/openapi-v1.json` (operation `GET /venues/{id}/reports/daily`, `getVenueDailyReport`, `x-implemented: false`, query parameter `date`; schemas `DailyReport`, `MoneyByCurrency`, `BookingDay`, `OpenItems`; `x-domain-errors`: `report.ErrInvalidDate` → 400 `INVALID_REQUEST`, `report.ErrVenueNotFound` → 404 `NOT_FOUND`), `contracts/openapi/README.md` (one line)
- Modify: `backend/internal/contract/contract_test.go` (add `report` to `scanErrors`; add `TestContract_DailyReportOperation` modelled on `TestContract_AvailabilityOperation`)
- Create: `docs/OPERATIONS/PHASE_1_SLICE_12_HANDOFF.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-12-24-phase-1-slice-12-waiver-extension.md` (approver name and end date blank, "Extension 13")
- Modify: waiver pointer, `PHASE_1_BACKLOG.md` row, `PHASE_1_GATE_STATUS.md` row, `CHANGELOG.md`, `TROOPS-JOURNEY-ADAPTATION.md` (M-rows about the daily sheet, if one matches; otherwise a line under TJ-R9 pointing to the report as the first reproducible-from-ledger piece)

- [ ] **Step 1: Write the failing contract test**, run `go test ./internal/contract -count=1`. Expected: missing operation, and `report.Err*` unmapped.
- [ ] **Step 2: Edit the contract** and the scan list; rerun. Expected: ok.
- [ ] **Step 3: Docs.** The handoff lists what was built, real test counts, the negative controls, the not-built list and open points of the spec, rulings, and that no fresh-context review was run unless the user asks. State plainly that figures are cash movements and booked value, not revenue.
- [ ] **Step 4: Gate.** Run `bash scripts/check.sh`. Expected: exit 0, "all local checks passed". Then `go test -race -p 1 -count=1 -v ./...` and count `--- PASS`, `--- FAIL`, `--- SKIP` (baseline 282 passed, 0 failed, 0 skipped; 14 SQL test files, unchanged).
- [ ] **Step 5: Report** to the user in Thai with real numbers and rulings; do not commit.
