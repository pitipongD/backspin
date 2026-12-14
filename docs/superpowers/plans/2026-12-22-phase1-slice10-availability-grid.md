# Phase 1 Slice 10 (Troops): Daily Availability Grid with Prices — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `availability.Day` returns, for one court and one venue-local date, every bookable-looking slot with its price and, when it cannot be booked, the reason, such that the grid never disagrees with what `booking.Create` would do at the same instant.

**Architecture:** New package `internal/availability` with a pure builder (`Build`, no database) and a loader (`Day`, one tenant transaction). The builder reuses `occupancy.ValidateRequest`, `occupancy.PaddedRange` and `pricing.Resolve`; it never restates those rules. A database test uses `booking.Create` as the oracle for every slot of a mixed day. The draft OpenAPI contract gains one operation.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, standard library only. **No new dependencies.**

**Spec:** `docs/superpowers/specs/2026-12-22-phase1-slice10-availability-grid-design.md` (approved 2026-12-22). Also `docs/REQUIREMENTS/T1-REQ-005` (T1-AC-097, T1-AC-235), `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` TJ-AC-5, ADR-014, BR-003, BR-005.

## Global Constraints

- Waiver: an eleventh extension record (Task 1). Requirements stay unapproved; DR-04 and REQ-004 (public read) stay open.
- No new dependency, no migration, no HTTP handler, no change to `occupancy`, `pricing`, `booking` behaviour. `.env` never printed or committed.
- All instants returned are UTC-instants of `time.Time`; the grid also carries the venue timezone identifier and the local date `YYYY-MM-DD`.
- Slot reasons are exactly `past`, `beyond_horizon`, `no_price`, `occupied`; every occupancy state (hold, booking, blackout, tournament block) maps to `occupied`. The grid never contains a booking, user or organization identifier.
- Price is advisory (BR-005): the server re-quotes at hold. A slot that can be priced carries its price even when it is not available.
- Provisional: none (no tunables in this slice).
- Tests proving an AC carry `// @T1-AC-nnn`. Results reported only from real runs of `scripts/check.sh`. Work on branch `phase1-slice10-availability-grid`, cut from the tip of `phase1-slice9-expiry-sweeper` (pull request 10 is open; this branch targets `main` after it merges). Commit only when the user asks.

## Review Focus

- A slot just before a booking is unavailable when the turnover buffer reaches into the booking (buffer 15 minutes).
- A slot exactly at the horizon instant is offered, one slot later is `beyond_horizon`; a slot that started one minute ago is `past`.
- A hold whose expiry equals `now` is still live; expired by one second it is free (same strictness as `CreateHold`).
- A day with no operating window, a venue with a split day (two windows) and a court whose hours changed on that date (`effective_to`/`effective_from`) give a correct, non-overlapping grid.
- A court of another organization, a missing court and a draft/inactive court fail closed with `ErrCourtNotBookable`; an impossible date such as `2026-02-30` fails with `ErrInvalidDate`.

## File Structure

| File | Responsibility |
|---|---|
| `backend/internal/availability/availability.go` | types, `ErrInvalidDate`, `Build` (pure) |
| `backend/internal/availability/availability_test.go` | pure builder tests |
| `backend/internal/availability/load.go` | `Day` (loader) |
| `backend/internal/availability/integration_test.go` | database tests, consistency oracle |
| `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go` | the operation and the error scan |
| docs | change record, handoff, backlog, gate status, CHANGELOG |

## Task 1: Branch and change record (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-22-phase-1-slice-10-waiver-extension.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer "Extension 11")

- [ ] **Step 1:** `git switch -c phase1-slice10-availability-grid` from the current branch (`phase1-slice9-expiry-sweeper`). The design and this plan stay untracked until the user asks for a commit.
- [ ] **Step 2:** Write the change record in the format of `2026-12-21-phase-1-slice-9-waiver-extension.md`: scope (availability grid at service level, one draft contract operation), waived gates (REQ approvals, DR-04, REQ-004), not built (HTTP, public read of published venues, per-role horizon TJ-R2, multi-slot or multi-day queries, quote persistence, caching, performance target), approver and end date blank, no security-relevant change. Add the pointer. Run `bash scripts/check-traceability`; expected `traceability check passed`.

## Task 2: The pure builder

**Files:**
- Create: `backend/internal/availability/availability.go`, `backend/internal/availability/availability_test.go`

**Interfaces:**
- Consumes: `occupancy.Policy{SlotMinutes, BookingHorizonDays, BufferMinutes int; HoldTTL time.Duration}`, `occupancy.ValidateRequest(p Policy, tz *time.Location, start, end, now time.Time) error` (returns `*occupancy.PolicyError` with `Reason` `past` or `horizon` for the cases used here), `occupancy.PaddedRange(p, start, end) (time.Time, time.Time)`, `pricing.Rule`, `pricing.Resolve(rules []Rule, court string, start, end time.Time, tz *time.Location) ([]Line, int64, error)`, `pricing.ErrNoRule`.
- Produces:
  - `var ErrInvalidDate = errors.New("availability: date must be a real calendar date YYYY-MM-DD")`
  - `type Window struct{ OpenMinute, CloseMinute int }` (venue-local minutes of the day, `CloseMinute` up to 1440)
  - `type Occupied struct{ From, To time.Time; ExpiresAt *time.Time }` (the stored padded range; `ExpiresAt` nil for rows without a hold)
  - `type Slot struct{ Start, End time.Time; Available bool; Reason string; AmountMinor *int64; Currency string }`
  - `type Grid struct{ CourtID, VenueID, Timezone, Date string; SlotMinutes int; Slots []Slot }`
  - `type Input struct{ CourtID, VenueID, Date string; Timezone *time.Location; Policy occupancy.Policy; Windows []Window; Occupied []Occupied; Rules []pricing.Rule; Now time.Time }`
  - `func Build(in Input) (Grid, error)`.
- Behaviour fixed by the spec: slots start at the first slot-aligned local minute at or after a window's open and end at or before its close; windows are processed in order and a start appearing twice is emitted once; per slot, in this order: `ValidateRequest` failure `past` → reason `past`, `horizon` → `beyond_horizon`; `pricing.Resolve` returning `pricing.ErrNoRule` → reason `no_price` (any other pricing error is returned as an error of `Build`); price is stored whenever `Resolve` succeeds; then the padded range `[start, end+buffer)` overlapping any `Occupied` row (`start < To && From < paddedEnd`) whose `ExpiresAt` is nil or not before `Now` → `occupied`; otherwise available. A `ValidateRequest` failure other than `past`/`horizon` is returned as an error. A bad `Date` returns `ErrInvalidDate`. No windows gives an empty, non-nil `Slots`.

- [ ] **Step 1: Write failing tests** in `availability_test.go` (package `availability`, no database; venue Bangkok, policy slot 60, horizon 10, buffer 15; `now` fixed at a local noon; one flat rule 06:00–22:00 at 30000 THB/hour; helper to build `Input` and find a slot by local start hour). Names and assertions:
  - `TestBuild_SlotsFollowTheWindowsAndAlignment`: window 06:00–22:00 gives 16 slots, first starts 06:00 local, last ends 22:00, no gaps or overlaps; window 06:30–10:00 with slot 60 starts at 07:00 and has 3 slots (aligned to local midnight, last ends 10:00).
  - `TestBuild_TwoWindowsAndEmptyDay`: windows 06:00–12:00 and 14:00–22:00 give 6 + 8 slots and none between 12:00 and 14:00; no windows gives `len(Slots) == 0` and `Slots != nil`.
  - `TestBuild_PastAndHorizonBoundaries` (`@T1-AC-094`): with `now` = 12:30 local on day D and date D, the 12:00 slot is `past` and the 13:00 slot is available; with date D+10 the 12:00 slot is available and the 13:00 slot is `beyond_horizon`; with date D+11 every slot is `beyond_horizon`.
  - `TestBuild_NoPriceStillListedWithoutPrice`: windows to 23:00 with the rule ending 22:00: the 22:00 slot has `Reason == "no_price"`, `Available == false`, `AmountMinor == nil`; the 21:00 slot has `*AmountMinor == 30000` and currency `THB`.
  - `TestBuild_PriceBandsAndRounding`: rules 06:00–18:00 at 30000 and a venue rule 18:00–22:00 at 40000; the 17:00 slot is 30000, the 18:00 slot is 40000; a taken slot (occupied) still carries its price.
  - `TestBuild_BufferReachesIntoTheNextBooking` (`@T1-AC-014`): an `Occupied` row `[15:00, 16:15)` (a 15:00–16:00 booking with buffer): the 14:00 slot is `occupied` (its padded range reaches 15:15), the 13:00 slot is available, 15:00 and 16:00 are `occupied` (16:00 starts before 16:15), 17:00 is available.
  - `TestBuild_ExpiredHoldsAreFree` (`@T1-AC-235`): rows with `ExpiresAt` = `now + 1s` (live), `== now` (live) and `now - 1s` (free) on three different slots: the first two `occupied`, the third available; a row with `ExpiresAt` nil is `occupied`.
  - `TestBuild_ReasonsLeakNothing`: marshal the grid to JSON; it contains none of the strings `source`, `booking`, `user`, `organization` and no field other than the `Slot`/`Grid` fields above.
  - `TestBuild_RejectsInvalidDate`: `2026-02-30`, `2026-13-01`, `` and `tomorrow` return `ErrInvalidDate`.
  - `TestBuild_OtherPricingErrorIsAnError`: two overlapping rules of equal specificity return an error that is not `ErrNoRule` and not a free slot.
- [ ] **Step 2:** Run `cd backend && go test -count=1 -race ./internal/availability/ -v`. Expected: build failure (package missing).
- [ ] **Step 3:** Implement `availability.go` per the Interfaces block. Reuse the three consumed functions; do not restate horizon, alignment, buffer or pricing logic. JSON field names via tags `snake_case` (`start`, `end`, `available`, `reason`, `amount_minor`, `currency`, `court_id`, `venue_id`, `timezone`, `date`, `slot_minutes`, `slots`), `reason` and `amount_minor` omitted when empty/nil.
- [ ] **Step 4:** Re-run step 2's command. Expected: all pass, race detector clean.

## Task 3: The loader and the consistency oracle

**Files:**
- Create: `backend/internal/availability/load.go`, `backend/internal/availability/integration_test.go`

**Interfaces:**
- Consumes: `Build`, `Input`, `Window`, `Occupied` (Task 2); `pricing.LoadPublished(ctx, tx, venueID) ([]pricing.Rule, error)`; tables `courts`, `venues`, `venue_policies`, `court_operating_hours`, `court_occupancy`. Test support: `testdb.Setup`, `testfixture.New(t, env, org, court.VenuePolicy)`, `testfixture.ID`, `testfixture.Day(offset, hour)`, `booking.Create(ctx, tx, booking.CreateInput{UserID, CourtID, IdempotencyKey, Start, End, Now})`, `occupancy.CreateHold`.
- Produces: `func Day(ctx context.Context, tx pgx.Tx, courtID, date string, now time.Time) (Grid, error)`: reads the court status, venue status and timezone, venue policy (same columns as `occupancy.CreateHold`), the operating windows of that court for the weekday of `date` with `effective_from <= date` and (`effective_to` null or `>= date`), the `court_occupancy` rows of the court overlapping `[local day start, local day end + buffer)` (`lower(during)`, `upper(during)`, `hold_expires_at`), and the venue's published rules; returns `occupancy.ErrCourtNotBookable` when the court is missing, hidden by RLS, not `active`, or its venue is not `published` or has no policy; returns `ErrInvalidDate` before touching the database when `date` does not parse as `2006-01-02`.

- [ ] **Step 1: Write failing tests** in `integration_test.go` (`testdb.Setup`; fixture policy `SlotMinutes 60, BookingHorizonDays 10, HoldTTLSeconds 900, BufferMinutes 15`; a fixed `now` = today's local 12:30 for every call so results do not depend on the wall clock; all rows created through the real services or the owner connection):
  - `TestDay_ConsistentWithBookingCreate` (`@T1-AC-014`, `@T1-AC-235`): build one mixed day for date D = today: a booking 15:00–16:00 made with `booking.Create` (`Now = now`), a live hold 17:00–18:00 (`occupancy.CreateHold` with `Now = now`), an expired hold 19:00–20:00 (`CreateHold` with `Now = now - 1h`, its expiry before `now`), a blackout row 20:00–21:00 inserted through the owner connection (`source_type = 'blackout'`, no expiry), the court's operating hours replaced to 06:00–23:00 so 22:00–23:00 has no price rule. For every slot of `Day(.., D, now)`: attempt `booking.Create` inside a tenant transaction that is rolled back (return a sentinel error from the callback) with `Now = now`, a fresh `IdempotencyKey` and `Start/End` of the slot; assert `err == nil` exactly when `Available`, and when not available that the error matches the reported reason: `*occupancy.PolicyError` `past` ↔ `past`, `horizon` ↔ `beyond_horizon`, `pricing.ErrNoRule` ↔ `no_price`, `occupancy.ErrSlotUnavailable` ↔ `occupied`. Also assert specifically: 14:00 `occupied` (buffer), 19:00 available, 20:00 `occupied`, 22:00 `no_price`, 08:00 `past`. Repeat the whole oracle loop for date D+10 and D+11 (boundary and beyond).
  - `TestDay_ProbesOutsideTheWindowsAreRefusedAndAbsent`: for starts 05:00 and 23:00 on D+1 the grid has no slot starting there and `booking.Create` is refused with a `PolicyError` `outside_hours`.
  - `TestDay_SplitHoursAndChangedHours`: replace hours with 06:00–12:00 and 14:00–22:00: the 12:00 and 13:00 slots are absent in the grid and refused by `booking.Create`; close the old windows with `effective_to` the day before D+2 and add 08:00–20:00 from D+2 (`court.ReplaceOperatingHours` with `from`): D+1 shows the old windows, D+2 the new.
  - `TestDay_CrossTenantAndNotBookableFailClosed`: the court read through OrgB's tenant transaction, a random UUID, and a court in `draft` status each return `occupancy.ErrCourtNotBookable`; a venue not `published` likewise.
  - `TestDay_InvalidDateTouchesNothing`: `Day` with `2026-02-30` returns `ErrInvalidDate`, also with an invalid court id string (no database round trip needed to fail).
  - `TestDay_CarriesTimezoneAndNoIdentifiers` (`@T1-AC-097`): the grid's `Timezone` is `Asia/Bangkok`, `Date` is `D`; marshalling it contains none of the seeded booking, source, user or organization IDs.
- [ ] **Step 2:** Run `go test -count=1 -race ./internal/availability/ -run TestDay -v` with the environment of `scripts/check.sh`. Expected: build failure (`Day` undefined).
- [ ] **Step 3:** Implement `load.go` per the Interfaces block; use the same `SELECT ... FROM courts c JOIN venues v JOIN venue_policies p` shape as `occupancy.CreateHold` but without `FOR SHARE` (a read takes no lock).
- [ ] **Step 4:** Re-run step 2. Expected: pass. Then `go test -count=1 -race -p 1 ./internal/availability/ ./internal/occupancy/ ./internal/booking/ ./internal/pricing/`. Expected: all pass.

## Task 4: Contract operation

**Files:**
- Modify: `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go`

**Interfaces:**
- Consumes: the grid JSON shape of Task 2; existing `components/schemas/Money`, `components/responses/Error`, path-parameter style `id` with `format: uuid` (see `/bookings/{id}`); existing mappings `occupancy.ErrCourtNotBookable` → 422 `COURT_NOT_BOOKABLE`.
- Produces: operation `getCourtAvailability` at `GET /courts/{id}/availability` with query parameter `date` (required, `pattern: ^\d{4}-\d{2}-\d{2}$`), `x-implemented: false`, `security` as the other operations, 200 → `#/components/schemas/AvailabilityGrid`, 404 and `default` → shared `Error` response; schemas `AvailabilityGrid` (`court_id`, `venue_id`, `timezone`, `date`, `slot_minutes`, `slots`) and `AvailabilitySlot` (`start`, `end` as `date-time`, `available`, `reason` enum `past|beyond_horizon|no_price|occupied`, `price` nullable `Money`-shaped `{amount_minor, currency}` optional); `x-domain-errors` entry `availability.ErrInvalidDate` → 400 `INVALID_REQUEST`.

- [ ] **Step 1: Write failing tests** in `contract_test.go`: extend `scanErrors` to include the package `availability` (the existing test `TestContract_EveryDomainErrorHasAMapping` then fails with a missing mapping for `availability.ErrInvalidDate`); add `TestContract_AvailabilityOperation`: the operation exists with `operationId` `getCourtAvailability`, the `date` query parameter is required, the 200 schema resolves, `reason` enum equals exactly the four values, and the response schemas contain none of the property names `booking_id`, `source_id`, `user_id`, `organization_id`.
- [ ] **Step 2:** Run `go test -count=1 -race ./internal/contract/ -v`. Expected: the two tests fail (missing mapping, missing operation); all earlier tests still pass.
- [ ] **Step 3:** Add the operation, schemas and mapping to `openapi-v1.json` (hand-edit; keep the file valid JSON and the key style of its neighbours). Update `contracts/openapi/README.md` with one line listing the operation as a draft.
- [ ] **Step 4:** Re-run step 2. Expected: all contract tests pass, including `TestContract_ImplementedPathsAreServed...` (the new path is `x-implemented: false` and not served).

## Task 5: Negative controls, full check, documentation

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_10_HANDOFF.md`
- Modify: `docs/OPERATIONS/PHASE_1_BACKLOG.md` (progress row), `PHASE_1_GATE_STATUS.md` (slice 10 row), `CHANGELOG.md`, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (one line under TJ-AC-5: horizon part built at venue level, per-role not built)

- [ ] **Step 1: Negative controls**, each applied to a backup-protected copy, the named test seen failing, then restored and re-run green:
  1. ignore the buffer (use `end` instead of the padded end) → `TestBuild_BufferReachesIntoTheNextBooking` and `TestDay_ConsistentWithBookingCreate`;
  2. treat rows with a past `ExpiresAt` as occupied → `TestBuild_ExpiredHoldsAreFree` and the oracle;
  3. skip `ValidateRequest` (everything not occupied is available) → `TestBuild_PastAndHorizonBoundaries` and the oracle;
  4. skip the price check (no `no_price`) → `TestBuild_NoPriceStillListedWithoutPrice` and the oracle;
  5. add the occupant's source ID to a slot's JSON → `TestBuild_ReasonsLeakNothing` or `TestDay_CarriesTimezoneAndNoIdentifiers`;
  6. load operating windows without the `effective_to` condition → `TestDay_SplitHoursAndChangedHours`.
- [ ] **Step 2:** Run `bash scripts/check.sh`. Expected: exit 0. Record the Go test count (baseline 248 on the slice 9 branch) and that the SQL test file count is unchanged at 13.
- [ ] **Step 3:** Write the handoff in the format of `PHASE_1_SLICE_9_HANDOFF.md`: built, verified runs, controls, not built (HTTP, public read, per-role horizon, multi-slot and multi-day, quote persistence, caching, performance), rulings (oracle is `booking.Create`; `occupied` merges all occupancy states; price on unavailable slots; empty day is not an error; `ErrCourtNotBookable` keeps the existing 422 mapping although the contract's 404 entry exists for not-found bookings), decisions that can force rework (REQ-004 public read, DR-04 per-role horizon, API review of the path and codes). Update the other files.
- [ ] **Step 4:** Run `bash scripts/check-traceability`. Expected: `traceability check passed`. Stop and report; do not commit unless the user asks.

## Self-review

- **Spec coverage:** grid fields and reasons (Task 2), reuse of booking rules (Task 2 constraints), honesty test (Task 3 oracle with buffer, expired, blackout, price gap, past, horizon), expired-as-free and timezone ACs (Tasks 2–3), cross-tenant and not-bookable (Task 3), no identifier leak (Tasks 2–3, 4), contract operation and error mapping (Task 4), non-goals recorded (Tasks 1, 5).
- **Types:** `Input`, `Window`, `Occupied`, `Slot`, `Grid` are defined in Task 2 and used unchanged in Tasks 3 and 4; `Day` returns `Grid`; the JSON names in Task 2 match the contract in Task 4.
- **Proportion:** five tasks for one package and one contract entry, in line with earlier slices.
