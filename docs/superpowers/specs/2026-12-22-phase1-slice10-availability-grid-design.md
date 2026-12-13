# Design: Phase 1 slice 10 (Troops) — daily availability grid with prices

Status: **Draft for approval** (2026-12-22). Design only; nothing is built. Follows the slice 1–9 pattern: waiver-extension change record, plan under `docs/superpowers/plans/`, handoff note.

## Intent and why
Troops today shows customers and admins a Google Sheet per court per day: which hours are free and what they cost. The platform has the data (occupancy, operating hours, price rules) but no read that answers "what can I book on this court on this day, and for how much". REQ-005 asks for an advisory availability query (T1-AC-235 expired holds count as free, T1-AC-097 venue timezone on every instant); TJ-AC-5 asks that a slot outside a customer's horizon is not offered and the grid says why. The next slices (HTTP, UI) need this read.

The product owner chose, on 2026-12-22, a **grid of slots with prices** (not bare free intervals) computed **in Go** by reusing the booking rules.

## Goals
- `availability.Day(ctx, tx, courtID, date, now)` returns, for one court and one venue-local date, every slot inside the court's operating windows, each with: start and end (UTC instants), `available`, a `reason` when not available, and the slot's price when a price rule covers it. The result carries the venue timezone identifier, the date, the slot length and the currency.
- **Honesty:** a slot reported available can be booked by `booking.Create` (hold plus price) at the same `now`, and a slot reported unavailable cannot, for the reason reported. (Planning ruling: the oracle is `booking.Create`, not `CreateHold`, because only `Create` refuses a slot with no price rule.) A test proves this against the real database for every slot of a day with mixed states, including the trailing turnover buffer.
- Expired holds count as free (T1-AC-235). Availability stays advisory (BR-003): the hold, not the grid, is the guarantee.
- Reuse, never copy, the booking rules: `occupancy.ValidateRequest` for past, alignment and horizon, `occupancy.PaddedRange` for the buffer, `pricing.Resolve` and `pricing.LoadPublished` for the price.

## Non-goals
- HTTP handler, authentication, caching, rate limits.
- Public (non-member) read of published venues: RLS binds every tenant table to the caller's organizations, so the function runs in the venue owner's tenant transaction. The public read path waits for REQ-004 and DR-04.
- Horizon per role (walk-in, coach; TJ-R2): the venue has one `booking_horizon_days`. Coach availability, packages, multi-slot durations (the UI sums slot prices), multi-day ranges and pagination, quote persistence, who holds a slot.
- Any performance target or load test (the p95 target is unspecified in the requirement).

## Anti-goals
- A grid that shows "free" for a slot the booking path will refuse is a failure, even if every unit test passes. The consistency test with `booking.Create` is the gate.
- Leaking who holds or booked a slot: all occupancy states map to one reason, `occupied`.
- A free slot because a price rule is missing: no rule means not offered (`no_price`), as `pricing.Resolve` refuses a minute no rule covers.

## Facts found in the code
- `CreateHold` stores `[start, end + buffer)` in `court_occupancy` and an exclusion constraint rejects overlaps, so a slot is free only if its **padded** range overlaps no existing row. The slot before a booking is therefore not free when the buffer reaches into the booking.
- Operating hours: several windows per weekday are possible, each with `effective_from` / `effective_to` (venue-local dates); `withinOperatingHours` requires one window to contain the whole interval.
- `CreateHold` deletes expired holds that overlap before inserting, so an occupancy row with a past `hold_expires_at` is free.
- A court must be `active` and its venue `published`, else `ErrCourtNotBookable`.
- Blackouts and tournament blocks are rows in `court_occupancy` too.

## Approaches
1. **Compute in Go, reusing the booking rules (chosen).** One pure builder plus a loader; the rules live in one place; a consistency test pins it to `CreateHold`. Cost: loads several tables for one day and one court.
2. Compute in SQL (`generate_series` + `NOT EXISTS`). Faster, but duplicates horizon, hours and buffer rules in SQL and still needs Go for prices. Not chosen.
3. Probe each slot with a rolled-back hold. Exactly consistent but a read that writes and locks. Not chosen as the implementation; it is used **in the test** as the oracle.

## Design (as proposed)

**Package `internal/availability`**
- `type Slot struct { Start, End time.Time; Available bool; Reason string; AmountMinor *int64; Currency string }`. `Reason` is empty when available, else one of `past`, `beyond_horizon`, `no_price`, `occupied`. `AmountMinor` is set whenever the slot can be priced, even when it is not available.
- `type Grid struct { CourtID, VenueID, Timezone, Date string; SlotMinutes int; Slots []Slot }`; `Date` is `YYYY-MM-DD` in venue-local time.
- `func Day(ctx, tx pgx.Tx, courtID, date string, now time.Time) (Grid, error)`: loads the court, venue timezone and policy (same query shape as `CreateHold`), the operating windows in force on that local date, the occupancy rows overlapping `[day start, day end + buffer)`, and the venue's published price rules, then calls the pure builder. Errors: `occupancy.ErrCourtNotBookable`, `availability.ErrInvalidDate`.
- `func Build(in Input) Grid`: pure, no database. Slots start at the first slot-aligned local time at or after each window's open and end at or before its close, in order, never overlapping, windows merged by time. For each slot, in this order: `occupancy.ValidateRequest` fails with `past` or `horizon` → `past` / `beyond_horizon`; `pricing.Resolve` fails with `ErrNoRule` → `no_price` (other pricing errors surface as errors, not as free slots); padded range overlaps an occupancy row whose `hold_expires_at` is null or not before `now` → `occupied`; else available. Price is computed before the occupancy check so a taken slot still shows its price.
- A day with no operating window returns an empty slot list, not an error. Dates are validated as real calendar dates.

**Contract (`contracts/openapi/openapi-v1.json`)**: add `GET /courts/{court_id}/availability?date=YYYY-MM-DD` (`x-implemented: false`, shared error response, money shape `{amount_minor, currency}` with the price nullable, instants with offset plus the timezone identifier). `ErrCourtNotBookable` maps to 404 and `ErrInvalidDate` to 400 in `x-domain-errors`; the contract tests that scan service errors are extended to the new package.

## Tests (written first; each with a named negative control)
- Pure builder: slot generation across two windows and an effective-date change; DST-free Bangkok boundary and a midnight-ending slot; alignment from local midnight; `past` and `beyond_horizon` at the exact boundary instant; `no_price` when a rule gap exists; price per slot across an 18:00 band change; a slot straddling a price band boundary; no window gives an empty grid; invalid date.
- Database: **consistency with `booking.Create`** for every slot of a day containing a confirmed-style booking with buffer, a live hold, an expired hold, a blackout, a past slot and a price gap, plus probes outside the windows (must be refused by the hold, absent from the grid); cross-tenant court id fails closed with `ErrCourtNotBookable`; the grid never contains a booking, user or organization identifier (checked by marshalling and scanning for the seeded IDs); an expired hold shows free (`@T1-AC-235`); every instant has the timezone identifier in the result (`@T1-AC-097`).
- Contract: the new operation is present, references the shared error response and appears in the domain-error mapping.
- Negative controls: ignore the buffer when testing overlap; treat expired holds as occupied; skip `ValidateRequest`; omit the price-rule check; map every reason to `occupied` is *not* wanted so instead return the occupant's booking ID in a slot (leak test). Each must fail a named test, then be restored.

## Left to the builder (my calls, changeable)
Field names and JSON casing follow the contract style (`snake_case`); the internal `Input` struct; how the loader batches its queries; whether `Grid` is also JSON-tagged in the package or only in the contract.

## Open points to record in the handoff
Public read of published venues; per-role horizon (TJ-R2); that the grid price is advisory and the server re-quotes at hold (BR-005); no performance measurement; the contract entry is a proposal for the API review.
