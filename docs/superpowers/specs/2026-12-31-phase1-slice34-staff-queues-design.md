# Phase 1 slice 34 (Troops): staff work queues (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice34-staff-queues`, cut from `phase1-slice33-idempotent-replay` (pull request 38; chain 34, 36, 37, 38, none merged). Requirements: T1-REQ-005 (availability and booking, staff view), T1-REQ-006-area payment verification (manual slip), AUTHORIZATION_MATRIX "View booking" (`bookings.view`) and the slip decision (`bookings.manage`).

## Intent and why
At the Troops desk a clerk has to answer two questions every day: "which bookings does this venue have today?" and "which slips are waiting for me to check?". The system can verify or reject a slip and check a player in, but the only staff reads today are the availability grid, the daily report (counts and money) and the refund list. To act on a payment or a booking the clerk must already know its id. The goal is two read-only lists that give the clerk the ids and the facts needed to act.

## Findings from the code
- Staff reads today: `GET /venues/:id/reports/daily`, `GET /venues/:id/refunds`, `GET /courts/:id/availability`, `GET /bookings/:id`, `GET /courts/:id/blackouts`. No list of bookings and no list of payments.
- Verify and reject answer to `bookings.manage` through `PaymentResolver`; viewing a booking answers to `bookings.view` through `BookingResolver`; venue-level reads use `VenueResolver`. The refunds list is the pattern to follow: guard, tenant transaction, fixed limit, `{items}`, no user ids.
- `bookingJSON` (the contract's `Booking`) has no user or organization id; `payment_intents` has `slip_ref` (where the image is kept), `slip_sha256` (duplicate guard), `verified_by` and `rejection_reason`.
- `bookings` has an index on `(court_id, starts_at)` and `(organization_id, status, starts_at)`; a day list for a venue can join its courts and use them. The report already turns a venue-local date into a UTC window (`report.Day`, `dayWindow`).

## Goals
- `GET /api/v1/venues/{id}/bookings?date=YYYY-MM-DD[&status=...]`: the venue's bookings whose start is on that venue-local day, earliest first, each in the contract's `Booking` shape plus `court_id` (already in it) and the payment status of its latest intent. Function `bookings.view`.
- `GET /api/v1/venues/{id}/payments?status=pending|succeeded|failed`: payment intents of the venue; default `pending` (a slip was submitted and nobody decided), oldest submission first so the queue is first in, first out. Each item: payment id, booking id, amount, currency, status, submitted time, slip reference, rejection reason when failed. Function `bookings.manage` (the function that verifies).
- Same answers for the other organization's venue as everywhere: generic 404; a caller without the function: 403 and a denial event (existing guard).

## Non-goals and anti-goals
- No write, no new function, no new role, no migration. If a query needs an index I stop and ask.
- Anti-goal: no user id, email, phone or name in either list, and no `organization_id` (T1-AC-066); no `slip_sha256` and no `verified_by`.
- No search, no paging cursor, no export (limits only).

## Approaches
- **A. Two read routes next to the refund list (recommended).** Small, follows the existing pattern, no schema change. Trade-off: fixed limits instead of paging; a very busy day is cut at the limit and flagged.
- **B. One combined "desk" endpoint.** One call for the screen. Trade-off: mixes two functions (`bookings.view` and `bookings.manage`) in one answer, so the caller would see a partial answer or a refusal depending on role, and the clerk needs the two lists in different moments.
- **C. Add filters to `GET /bookings/:id` family (search by user, by status across days).** Most flexible. Trade-off: needs user-facing search over personal data and probably an index; not needed for a one-venue pilot.

I recommend A.

## Design (approach A)
- Routes in a new file `staff_queue_routes.go`, registered from `registerStaffRoutes` (one call), using the same `add` helper, `VenueResolver` and `WithTenantTx` as the refund list.
- Bookings list: `date` required (422 `date` invalid as the report does); window from the venue's time zone; `status` optional, one of the booking statuses (422 otherwise); at most 200 rows, with `truncated: true` when more exist; payment status from the booking's most recent intent (left join, `none` when there is no intent).
- Payments list: at most 100 rows; ordering `submitted_at` ascending for `pending`, descending otherwise; `slip_ref` shown (the clerk needs to open the slip to verify it; it is the reference to a stored image, not the image).
- Contract: operations `listVenueBookings`, `listVenuePayments`, schemas `StaffBookingRow` and `PaymentQueueItem`; authorization matrix status line.

## Constraints
- Stdlib only; no migration, grant, role or dependency; no writes. Tests first and watched red, negative controls restored and diff-checked, `scripts/check.sh` exit 0 before wrap-up.

## Left to the builder
Exact SQL, field order, how truncation is detected (query one more than the limit).

## Questions for approval
1. May this branch stack on the slice 33 branch (pull request against it), with no migration, and stop to ask if a query turns out to need an index or a new grant?
2. Are the functions and fields right: bookings list under `bookings.view`; payment queue under `bookings.manage`; no user data in either; `slip_ref` shown in the payment queue but never the slip hash?
3. Are the limits right: bookings 200 per day with a `truncated` flag, payments 100 oldest first, `date` required and read in the venue's time zone, no paging in this slice?
