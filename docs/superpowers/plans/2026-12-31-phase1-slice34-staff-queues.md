# Phase 1 Slice 34: Staff Work Queues Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (inline, "Native"). Steps use checkbox (`- [ ]`) syntax. **No commit steps**: the user commits, pushes and opens the PR only when told ("commit สไลซ์ 34", "เปิด PR สไลซ์ 34").

**Goal:** Two read-only staff lists: a venue's bookings for one local day, and a venue's payment queue (slips waiting for a decision), so a clerk can find the ids to act on.

**Architecture:** One new file `internal/platform/httpapi/staff_queue_routes.go`, registered by one call from `registerStaffRoutes`, built on the refund list's pattern (`add`, `RequireFunctionFor`, `VenueResolver`, `WithTenantTx`, `{items}`). A tiny exported `report.DayWindow` gives the venue-local day window the report already computes.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice34-staff-queues-design.md` (approved: "อนุมัติ ทั้งสามข้อตามที่เสนอ").

## Global Constraints
- **No migration, grant, role, dependency or write.** If a query needs an index or a new grant: stop and ask.
- Functions: bookings list `bookings.view`; payment queue `bookings.manage`. Guard failures are the existing 403 plus denial event; another organization's venue is the generic 404; no token is 401.
- Responses carry no `user_id`, email, phone, name, `organization_id`, `slip_sha256` or `verified_by` (T1-AC-066 contract test).
- Limits: bookings 200 per day with `truncated`; payments 100; `date` required (422 field `date`), read in the venue's time zone; no paging.
- Tests first and watched red; negative controls restored from a scratchpad backup and diff-checked; `scripts/check.sh` exit 0 and the full `go test -race -p 1 -count=1 -v ./...` (base 556, none skipped) before wrap-up; only one database run at a time.
- Reply to the user in Thai; no commit, push or PR until told; no subagents.

## Review Focus
1. A booking at 23:30 local belongs to its local day and one at 00:30 to the next, whatever UTC says (Task 1 test).
2. Same organization, other venue: its bookings and payments never appear in this venue's lists (Tasks 1 and 2 tests; row level security is organization-wide, so the venue filter is the only guard).
3. The function split holds: `bookings.view` alone cannot read the payment queue; `bookings.manage` alone is not asked for the bookings list (Task 2 test).
4. The pending queue holds only submitted, undecided intents, oldest first; an intent that was created but never got a slip, or was decided, is absent (Task 2 test).
5. No personal or internal field in either list (Tasks 1 and 2 tests scan the raw body for the banned names).
6. Truncation is flagged, not silent (Tasks 1 and 2 tests lower the limit variable).

## File map
- Create `backend/internal/platform/httpapi/staff_queue_routes.go`, `staff_queue_integration_test.go`.
- Modify `backend/internal/report/report.go` (add `DayWindow`), `backend/internal/platform/httpapi/staff_routes.go` (one registration call), `contracts/openapi/openapi-v1.json`, docs (Task 3).

---

### Task 1: Bookings of a venue for one day

**Files:** Create the two new files; Modify `report.go`, `staff_routes.go`.

**Interfaces:**
- Produces: `func DayWindow(tz *time.Location, date string) (from, to time.Time, err error)` in `internal/report` (wraps `dayWindow`, returns `ErrInvalidDate`); `var maxDayBookings = 200` in `httpapi`; route `GET /api/v1/venues/:id/bookings?date=YYYY-MM-DD[&status=<booking status>]`, guard `RequireFunctionFor(a, "bookings.view", "id", VenueResolver())`. Answer `{"items": [...], "truncated": bool}`; item = `bookingJSON` fields (`id`, `court_id`, `status`, `starts_at`, `ends_at`, `total`, `hold_expires_at` when set) plus `payment_status` (status of the booking's latest intent by `created_at`, or `"none"`).
- Consumes: `staffWorld` (`bA1` awaiting-payment booking with slip on `cA1` of `vA1`, tomorrow 17:00-19:00; `bA2` on `vA2`; `bB` in the other organization), tokens `owner`, `mgr1`, `finStaff`, `deskStaff`, `noGrant`; helpers `bookWithSlip`, `do`, `bearer`, `wantError`, `w.at`.

- [ ] **Step 1: Write tests** (names and assertions):
  - `TestStaffQueue_BookingsOfTheDayEarliestFirstWithPaymentStatus`: add a second booking on `vA1` earlier that day via `bookWithSlip`; the list for tomorrow's venue-local date returns exactly the two, earliest first, each with `payment_status` `pending`; `bA2` (venue `vA2`) is absent.
  - `TestStaffQueue_BookingsDayBoundaryIsTheVenuesLocalDay`: bookings (made through the owner SQL or `booking.Create` on a court whose hours allow it) at 23:30 and 00:30 local around a midnight land on different days of the list. If the fixture's operating hours forbid those times, insert the booking rows with owner SQL and say so in the test.
  - `TestStaffQueue_BookingsDateAndStatusAreValidated`: missing `date`, `2026-13-01`, `tomorrow` each 422 field `date`; `status=bogus` 422 field `status`; `status=awaiting_payment` filters; a cancelled booking shows with its status.
  - `TestStaffQueue_BookingsGuards`: `deskStaff` (`bookings.view`) 200; a staff member with only `checkin` 403 and a denial event; `noGrant` 403; `bB`'s venue with `owner` 404 (same bytes as an unknown id); no token 401; `mgr1` of `vA2`-less scope on `vA2` is refused as the refund list tests do.
  - `TestStaffQueue_BookingsHoldNoPersonalOrInternalFields`: raw body contains none of `user_id`, `organization_id`, `email`, `phone`, `idempotency`.
  - `TestStaffQueue_BookingsTruncationIsFlagged`: set `maxDayBookings = 1` (restore with `t.Cleanup`), two bookings that day: one item, `truncated` true; with the real limit `truncated` false.
- [ ] **Step 2:** Run `go test -p 1 -count=1 ./internal/platform/httpapi -run TestStaffQueue_Bookings`. Expected: FAIL (404 route not found).
- [ ] **Step 3: Implement** `report.DayWindow`, the route (query: venue's courts joined to bookings, `starts_at >= from AND starts_at < to`, optional status, `ORDER BY starts_at, id LIMIT limit+1`; latest intent by lateral subselect), and the registration call. The venue's time zone comes from `venues.timezone`.
- [ ] **Step 4:** Same command. Expected: PASS.
- [ ] **Step 5: Controls** (backup the route file; restore with `diff`): venue filter removed (other venue's booking appears); local-day window replaced by UTC date; status filter ignored; limit raised so truncation never fires; `bookings.manage` instead of `bookings.view`. Each must fail a named test; record any that do not.

### Task 2: Payment queue of a venue

**Files:** Modify `staff_queue_routes.go`, `staff_queue_integration_test.go`.

**Interfaces:**
- Produces: `var maxPaymentQueue = 100`; route `GET /api/v1/venues/:id/payments?status=pending|succeeded|failed` (default `pending`), guard `RequireFunctionFor(a, "bookings.manage", "id", VenueResolver())`. Answer `{"items": [...], "truncated": bool}`; item `{payment_id, booking_id, amount: {amount_minor, currency}, status, submitted_at, slip_ref, rejection_reason?}` where `status` is the intent status and `rejection_reason` appears only on failed intents. `pending` lists intents with status `pending` ordered `submitted_at` ascending; the other statuses descending.
- Consumes: Task 1's test helpers; `w.confirm` (verifies a payment) and the reject route for the other statuses.

- [ ] **Step 1: Write tests:**
  - `TestStaffQueue_PaymentsPendingQueueOldestFirst`: three submitted intents on `vA1` with `submitted_at` set by owner SQL to known times; the queue returns them oldest first; `pA2` (venue `vA2`) is absent; an intent that was created but has no slip (status `created`) is absent.
  - `TestStaffQueue_PaymentsDecidedOnesMoveToTheirOwnStatus`: after `w.confirm` of one and a reject of another, `pending` no longer lists them, `status=succeeded` and `status=failed` do; the failed item shows `rejection_reason`, the others do not; `status=bogus` is 422 field `status`.
  - `TestStaffQueue_PaymentsFieldsAndGuards`: item has `slip_ref` and no `slip_sha256`, `verified_by`, `user_id`, `organization_id`; `finStaff` (`bookings.manage`) 200; `deskStaff` (`bookings.view`, no manage) 403 with a denial event; other organization 404; no token 401.
  - `TestStaffQueue_PaymentsTruncationIsFlagged`: `maxPaymentQueue = 1` with two pending: one item, `truncated` true.
- [ ] **Step 2:** Run `-run TestStaffQueue_Payments`. Expected: FAIL (404).
- [ ] **Step 3: Implement** the route (join `payment_intents` to `bookings` on `booking_id` and `organization_id`, `bookings.venue_id = $1`; `LIMIT limit+1`).
- [ ] **Step 4:** Run `-run TestStaffQueue`. Expected: PASS.
- [ ] **Step 5: Controls:** venue filter removed; status filter ignored (everything listed); order reversed; `slip_sha256` added to the item; `bookings.view` instead of `bookings.manage` (guard test must fail); limit ignored. Each must fail a named test.

### Task 3: Contract, records, gate, self-review

- [ ] **Step 1: Contract.** Add operations `listVenueBookings` (`GET /venues/{id}/bookings`, params `id`, `date` required, `status`) and `listVenuePayments` (`GET /venues/{id}/payments`, `status`); schemas `StaffBookingRow` (Booking plus `payment_status` enum `none|created|pending|succeeded|failed|expired|cancelled`) and `PaymentQueueItem`; responses 200, 401, 403, 404, 422, default as the refund list; `x-implemented: true`. Run `go test ./internal/contract ./internal/platform/httpapi`.
- [ ] **Step 2: Records.** Change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-34-waiver-extension.md` (Extension 35; read-only routes, no migration, no role, no grant, the two functions, the fields not shown); pointer line in `2026-11-30-phase-1-entry-gates-waiver.md`; rows in `PHASE_1_BACKLOG.md` (before "3, 4 (identity, authorization)") and `PHASE_1_GATE_STATUS.md` (before "Traceability"); `CHANGELOG.md` bullet (before the slice 33 bullet); status line in `docs/SECURITY/AUTHORIZATION_MATRIX.md` (the two routes and their functions); handoff `docs/OPERATIONS/PHASE_1_SLICE_34_HANDOFF.md` (stacked on 34/36/37/38; self-review only; limits; controls including unpinned ones; `slip_ref` shown to `bookings.manage`; any existing test adapted).
- [ ] **Step 3: Gate.** `gofmt -l backend` empty; `bash scripts/check.sh` exit 0; full `go test -race -p 1 -count=1 -v ./...` (count against 556, none skipped); `-count=5 -race` on `./internal/platform/httpapi ./internal/contract ./internal/report`.
- [ ] **Step 4: Self-review** of the diff against Review Focus; state honestly it is a self-review.
- [ ] **Step 5:** `mcp__ccd_turn__wrap_up` asking "commit สไลซ์ 34"; no commit, push or PR.
