# Phase 1 slice 25: pricing errors and date checks answer as the contract says (design)

Status: awaiting approval, 2026-12-31. Closes the two open items left by slice 24. Changes the status of two existing validation answers if the owner agrees. The owner chose scope B on 2026-12-31. No migration, no new route.

## Intent and why
Slice 24 made service errors answer with the contract's status and domain code, and listed what it left out. Two items matter to a person using the product:
1. A slot whose price no rule covers is shown in the availability grid as "no price" (`ReasonNoPrice`) and is not bookable. A player or staff member who nevertheless asks to hold or reschedule onto it should get "no price for this interval". By reading the code path (`booking.Create` and `booking.Reschedule` both go through `priceQuote`, which returns `pricing.ErrNoRule` unchanged) the request ends in a 500 today, because `serviceFailure` has no row for the pricing errors. This is read from the code and not yet reproduced by a test. The pilot's price rule covers every open hour, so nobody has met it; a venue with a gap in its prices would.
2. The availability grid and the daily report answer a bad `date` query with 422 and a field error, while the contract's table lists `availability.ErrInvalidDate` and `report.ErrInvalidDate` as 400. Everything else a route validates itself answers 422.

## What I found
- `pricing.ErrNoRule`, `ErrCurrencyMismatch` and `ErrInvalidInterval` are in the contract (422 `NO_PRICE_FOR_INTERVAL`, 422 `PRICE_CURRENCY_MISMATCH`, 400 `INVALID_INTERVAL`) and listed in `notServedByTheTable` with "no route is known to raise it". Both quote paths can raise them.
- `pricing.ErrOverlap` (two rules of equal specificity cover the same minute) also comes out of the quote as a wrapped error. It is a data fault of the venue's price rules, not a client mistake: it should stay a 500 with the error text only in the log. The contract test already lists it as internal ("price rule administration is not in this contract").
- The two date errors are mapped inside their routes with `writeFieldErrorStatus(422, "date")`, not through `serviceFailure`.

## Goals
1. Hold, reschedule and any other route that quotes a price answer 422 `NO_PRICE_FOR_INTERVAL` when no rule covers the interval, 422 `PRICE_CURRENCY_MISMATCH` when the covering rules differ in currency, and 400 `INVALID_INTERVAL` for an interval that is not whole minutes with start before end; each through the table, so the two-way test keeps them honest.
2. A price overlap stays a 500; the body is the generic one and carries nothing of the rules.
3. A test first reproduces the 500 (a court open longer than its prices cover), then passes.
4. The two date checks and the contract agree. See decision 2.

## Non-goals
Price administration routes; changing how the grid shows prices; a price in an error body; any new route, role or migration; reschedule by players.

## Anti-goals
An error body that says which rules or amounts exist; a 422 for a price overlap (that is a fault of the venue's data, not of the request); a change to what the grid shows.

## Constraints
Stdlib only; no new dependency, role, toolchain or service; no migration; `scripts/check.sh` green, tests first, negative controls, handoff and docs.

## Approaches considered
- **P1, chosen:** add the three pricing rows to the table and the contract mapping; keep overlap as 500.
- P2: map the errors inside the hold and reschedule routes by hand. Two places to forget; the two-way test could not see it.
- P3: stop the request earlier by checking the price against the grid. Duplicates the quote and would still need the mapping for races.

## Decisions I made (correct me)
1. **Pricing rows:** the three rows above, statuses and codes exactly as the contract has them; the test's `notServedByTheTable` entries for them are removed.
2. **Date checks:** keep the routes at 422 with the field error `date` and change the contract's two entries to 422 `VALIDATION_FAILED`. Reason: an invalid query value is the same class as an invalid body field, which answers 422 on every route; making two routes 400 would split one rule in two. The contract changes, which slice 24's rule ("the contract table is the authority") did not foresee; it is one deliberate exception, written down. The two entries then move from `notServedByTheTable` into the table, mapped by their routes (the table gets rows with those names so the two-way test covers them).
3. **No new reason text:** the body carries the code, the generic message and, for dates, the `date` field error, as today.
4. **Overlap stays internal** (500, logged with the correlation id).

## Left to the builder
How to build a fixture whose open hours exceed its price rule (a small helper next to the existing ones); test names; whether the date rows are checked by the route tests or by one direct test of the mapping; wording of the change record and handoff.

## Questions for the owner
1. Hold and reschedule onto a slot with no price answer 422 `NO_PRICE_FOR_INTERVAL` (and the other two pricing errors as the contract says); a price overlap stays a 500.
2. The date checks stay 422 and the contract's two entries change to 422 `VALIDATION_FAILED` (instead of changing the routes to 400).
3. The first step is a test that reproduces the 500; if it does not reproduce, I report that and drop goals 1 and 3 instead of building the mapping.
