# Phase 1 slice 34 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice34-staff-queues`, **stacked on `phase1-slice33-idempotent-replay`** (pull request 38, on 37, 36, 34; none merged); its pull request targets the slice 33 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-34-waiver-extension.md` (Extension 35). Design: `docs/superpowers/specs/2026-12-31-phase1-slice34-staff-queues-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice34-staff-queues.md`. Nothing committed or pushed when this was written.

## What was built
- `GET /api/v1/venues/{id}/bookings?date=YYYY-MM-DD[&status=]` (`bookings.view`): bookings whose start is on that day of the venue's calendar, earliest first; item = contract `Booking` fields plus `payment_status` (latest intent, or `none`); at most 200, `truncated`.
- `GET /api/v1/venues/{id}/payments?status=pending|succeeded|failed` (`bookings.manage`): default pending, oldest submission first (first in, first out); decided ones newest first; item = payment id, booking id, amount, status, submitted time, rejection reason on failed; at most 100, `truncated`.
- `report.DayWindow` (exported wrapper of the daily report's window). One registration call in `registerStaffRoutes`. Contract: `listVenueBookings`, `listVenuePayments`, schemas `StaffBookingRow`, `PaymentQueueItem`.
- Tests: 11 new in `httpapi` (7 bookings, 4 payments). No existing test changed. No migration (21 SQL files as before).

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` exit 0: **567 top-level passed (556 on the slice 33 base plus 11 new), 0 failed, 0 skipped**, 22 packages ok. `-count=5 -race` on httpapi, contract, report: exit 0. `bash scripts/check.sh` exit 0 ("all local checks passed").
- Controls, each restored and diff-checked, that failed the intended tests: bookings (venue filter removed; UTC day window instead of the venue's; status filter ignored; limit never fires; wrong function; `none` default dropped); payments (venue filter removed; status filter ignored; order reversed; wrong function; limit never fires; `slip_ref` added to an item).
- **Not pinned (did not fail):** the `st == "failed"` condition on `rejection_reason` (only failed intents have one, so the condition is redundant); adding the slip hash to the select produced a scan error rather than the field assertion (the ban list still names it).
- First attempts that did not work: the UTC-window control did not build (variable unused) and was redone; the "none" control passed until a test for a booking without an intent was added.

## Rulings made while building
1. **`slip_ref` is not shown**, contrary to design question 2. The existing contract rule T1-AC-066 (`TestContract_NoActorOrTenantInRequestsAndNoSecretsInResponses`) forbids `slip_ref` in any response, and I kept the rule instead of weakening a test I had not been asked to change. Cost if wrong: the clerk's list has no pointer to the slip image. To change it, the rule and the question of who may see slip images need a decision.
2. A caller with no membership at all gets the plain 404 with a denial event (the venue is invisible to them), not 403; a member without the function gets 403.
3. `date` is checked after the guard and the status, inside the transaction (it needs the venue's time zone for the window); an invalid date is 422 field `date`.

## Not built, not verified
- **Not built:** paging, search, slip image access, a staff list of refunds by booking, user names on rows (deliberately).
- **Not verified:** no independent review (self-review by the author); performance on a large venue (the day list reads bookings by venue and start time, which the existing indexes only partly cover: `(court_id, starts_at)` and `(organization_id, status, starts_at)`); the pull request is stacked and cannot merge before pull requests 34, 36, 37 and 38.

## Decisions that can force rework
Whether the queue must carry a slip reference (and the T1-AC-066 rule); paging; a venue-level index if a venue grows.
