# Change record: Extend the Phase 1 entry-gate waiver to slice 34 (staff work queues)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirement T1-REQ-005 (staff view of bookings), manual slip verification; design `docs/superpowers/specs/2026-12-31-phase1-slice34-staff-queues-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice34-staff-queues.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_34_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 34"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": stacked on the slice 33 branch with no migration; `bookings.view` for the bookings list and `bookings.manage` for the payment queue, no user data; limits 200 and 100 with a truncated flag, date required in the venue time zone) and told me to execute the plan ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Two read-only staff routes** (no write, **no migration, role, grant or dependency**): `GET /api/v1/venues/{id}/bookings?date=&status=` (function `bookings.view`; bookings whose start falls on the venue-local day, earliest first, with the latest payment status; at most 200, `truncated` flag) and `GET /api/v1/venues/{id}/payments?status=` (function `bookings.manage`; default pending, oldest submission first; decided ones newest first; at most 100, `truncated` flag).
- `report.DayWindow` exports the venue-local day window the daily report already used. Contract updated.
- **Deviation from the approved design:** the payment queue does **not** show `slip_ref`. The contract test T1-AC-066 forbids it in any response; I kept that rule and recorded the ruling (see the handoff). The clerk gets payment and booking ids, amount, status and submission time.

## Why
A clerk could verify a slip or check a player in only after knowing the id; no staff read listed the day's bookings or the slips waiting.

## Impact and risk
Read-only; no user ids, slip hash, slip reference or verifier appear. The venue filter is the only guard between venues of one organization (row level security is organization-wide); tests pin it. A very busy day is cut at the limit and flagged.

## Follow-up
Enter approver name and end date; decide whether the payment queue should carry a slip reference (needs a change to the T1-AC-066 rule and a decision on who may see slip images); paging; the pull request is stacked on slice 33 (pull request 38, on 37, 36, 34).
