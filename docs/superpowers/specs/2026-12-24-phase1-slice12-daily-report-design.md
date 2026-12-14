# Design: Phase 1 slice 12 (Troops) — daily report for one venue: money and bookings

Status: **Draft for approval** (2026-12-24). Design only; nothing is built. Same slice pattern as 1–11: waiver-extension change record, plan under `docs/superpowers/plans/`, handoff note. Branch to be cut from the tip of `phase1-slice11-late-payment-reclaim` (PRs 10, 11, 12 are unmerged).

## Intent and why
Troops' admin keeps a Google Sheet of what came in, what went out and who played, every day. The platform now holds all of it (slip receipts, refunds, bookings and their states) but cannot answer "what happened at this venue on this date". This slice adds that answer as a read: one venue, one venue-local date, two sections.

## Decisions already made (product owner, 2026-12-24)
- Two sections, each counted on its own day: **money** by the day it was posted to the ledger, **bookings** by the day they are played. They are never forced onto one day, because money posted today may belong to a booking next week.
- Computed live from SQL (no snapshot table, no view, no migration).

## Goals
- `report.Day(ctx, tx, venueID, date, now)` returns, in the venue's time zone and the caller's tenant transaction:
  - **Money:** per currency: `received_minor` (debits on `bank_received` of ledger transactions of kind `receipt` posted that day), `refunded_minor` (credits on `bank_received` of kind `refund`), `net_minor`, and counts; refunds split by refund kind (`cancellation`, `late_payment`).
  - **Bookings (starting that day):** count per status (`confirmed`, `checked_in`, `completed`, `no_show`, `cancelled`, `expired`, `held`, `awaiting_payment`, ...), and `booked_value_minor` = sum of `price_total_minor` of bookings in `confirmed`, `checked_in`, `completed` and `no_show`, labelled as booked value, **not revenue** (DR-13/DR-14 have not defined revenue).
  - **Open items now (as of `now`, not date-bound):** open `payment_exceptions` by kind with the amount, and refunds in `requested` or `approved` with count and amount, for the venue.
- Every money figure can be reproduced from `ledger_entries` alone (TJ-AC-23): a test sums the ledger directly and compares.
- Draft contract operation `GET /venues/{id}/reports/daily?date=YYYY-MM-DD` (`getVenueDailyReport`, `x-implemented: false`) with its schema and error mapping, as slice 10 did for availability.

## Non-goals
HTTP handler and authorization (DR-04); per-court or per-coach splits; revenue recognition and accounting accounts (DR-13/14); date ranges, CSV or PDF export; period closing and correction entries (TJ-AC-24); caching or snapshots; the coach monthly settlement (TJ-R9); comparing against the bank statement.

## Anti-goals
- A refund counted as a negative receipt and again as money out, or a receipt counted twice.
- Another venue's or another tenant's money in the totals (RLS and the venue filter must both hold).
- A day boundary computed in UTC instead of the venue's time zone.
- The word "revenue" or "income" anywhere in the output: the figures are cash movements and booked value.

## Facts found in the code
- Only two ledger kinds exist today: `receipt` (reference type `payment_intent`) and `refund` (reference type `refund`). Two accounts exist: `bank_received` and `booking_funds_held`, both provisional (migration 0008). A receipt debits `bank_received`; a refund credits it.
- A payment intent and a refund each carry `booking_id`, and a booking carries `venue_id`; so ledger transactions reach a venue through those joins. `venues.timezone` gives the local day.
- Cancellation has no ledger kind of its own; only the refund it triggers posts (kind `refund`). Late-payment receipts are ordinary `receipt` postings (the booking stays unconfirmed; the exception tracks it).
- `availability.Day` is the pattern: one function, caller's tenant transaction, `ErrInvalidDate` before any DB access, a hidden or missing venue fails closed.

## Approaches
A. **Live SQL in a new `report` package (chosen).** No migration, always current, checkable against the ledger. Slower only if data grows large, which Troops' volume does not suggest.
B. A database view. One place for the counting rules, but a migration, and a per-venue time zone is awkward inside a view.
C. A daily snapshot table filled by a scheduled job. Fast and supports closing a period, but the report can be stale, needs a table, a job and a correction story; nobody has asked for closing yet. Can be layered on A later.

## Design (as proposed)
- Package `backend/internal/report`: `report.go` (types, `Day`, `ErrInvalidDate`, `ErrVenueNotFound`). `Day` loads the venue (time zone; RLS-hidden or missing returns `ErrVenueNotFound`), computes `[local midnight, next local midnight)` in the venue time zone, and runs a small fixed number of aggregate queries. Money queries aggregate `ledger_entries` joined to `ledger_transactions` and to the account type `bank_received`, restricted to transactions that reach the venue; they group by currency. No loops per row.
- Types are plain structs with JSON tags (`Report{VenueID, Timezone, Date, Money []MoneyByCurrency, Bookings, Open}`), money as integer minor units with a currency code; map keys are stable and sorted for a deterministic output.
- `date` must be `YYYY-MM-DD`; anything else is `ErrInvalidDate`. No range check beyond that (past and future days are allowed; a future day shows zeros and bookings only).
- Contract: operation, `DailyReport` schema, `report.ErrInvalidDate` → 400 `INVALID_REQUEST`, `report.ErrVenueNotFound` → 404 `NOT_FOUND`; the contract test scan list gains `report`.

## Tests (written first; each new check gets a named negative control)
- Pure input checks: `ErrInvalidDate` for bad strings, before any database access.
- Scenario test (database): through the real services, create bookings on two courts of one venue and one booking at another venue of the same organization and one in another organization; pay, verify, confirm, cancel with a refund, complete a refund, leave one late-payment exception open and one refund requested. Assert every number of the report for the venue's day, and zeros/other tenant isolation.
- Oracle: the money figures equal a direct sum over `ledger_entries` for the same venue and day, computed in the test with its own SQL; net across all days equals the `bank_received` balance of that venue's transactions.
- Time zone: a posting at 23:30 Bangkok time (16:30 UTC) belongs to that local day; one at 00:30 local belongs to the next; the same instants must not move in a venue in another time zone.
- Idempotence: calling `Day` twice returns the same value; the report changes nothing (row counts before and after).
- Negative controls: UTC day boundary; refund counted as received; venue filter removed; booked value including `cancelled` and `expired`; open items including resolved exceptions. Each must fail a named test, then be restored.

## Left to the builder (my calls, changeable)
File and field names; JSON key spelling; whether open items use one query or two; the exact status list order in the output (proposed: the full status list, zero counts included, in the state-machine order).

## Open points for the handoff
No authorization until DR-04; "revenue" is undefined until DR-13/14 (the report says cash movements); refunds are dated by their ledger posting, not by their request; the report is not a closed period; the coach settlement report (TJ-R9) needs the payee model and is separate.
