# Phase 1 slice 24: make the routes and the contract agree on errors (design)

Status: awaiting approval, 2026-12-30. Changes client-visible statuses and error codes of existing routes. The owner chose scope B on 2026-12-30. No migration, no new feature.

## Intent and why
The OpenAPI file lists, per domain error, the HTTP status and a code a client can act on (`x-domain-errors`, slice 8). The routes (slices 17 to 23) do not follow it: they answer by status only (`CONFLICT`, `VALIDATION_FAILED`) and several statuses differ from the table. A client generated from the contract cannot tell "reschedule limit reached" from "slot taken", and some statuses it was promised are not what it gets. Fix it once, before more routes copy the divergence, and add a test that stops it coming back.

## What I found
- Statuses where routes and table disagree (table value first, route value second): check-in window 422 / 409; reschedule notice 422 / 409; price differs 422 / 409; no cancellation policy 422 / 409; idempotency key reused 422 / 409; self approval 403 / 409; court not bookable 422 / 404; service invalid input 400 / 422.
- Every route error body carries the generic code of its status. The table's codes (`RESCHEDULE_LIMIT_REACHED`, `BOOKING_SLOT_UNAVAILABLE`, `DUPLICATE_SLIP`, `HOLD_EXPIRED` and the rest) are never sent.
- `player.ErrTooManyHolds` (409) has no table entry, and the contract test does not scan the `player` package, so nothing forces one.
- Danger found while reading: the 404 answers for "somebody else's booking" and "unknown id" are made byte-identical on purpose (slices 21 to 23, enumeration). If a 404 took a domain code from one path (service not found) and the generic code from another (guard, audience), the two bodies would differ and reveal which ids exist.

## Goals
1. One table in code (error, status, code), used by `serviceFailure` and the two routes that map errors by hand (reschedule court errors, refund 409s). The contract's `x-domain-errors` is the authority for status.
2. The error body carries the domain `code` for every mapped error except 404, with the same envelope, message and `field_errors` as today.
3. A test compares the code table with `x-domain-errors` in both directions (an unserved error needs a written reason) and fails on any difference; the contract test also scans `player`.
4. Tests of existing routes that pin the old statuses change to the table's; every status change is listed in the change record.

## Non-goals
New routes or features; reschedule by players; changing 401, 403-for-missing-function or the 404 rules of the guards; localised or longer messages; paging; any change to what a player may see.

## Anti-goals
A 404 whose body depends on the cause (anything that makes unknown and somebody-else's ids distinguishable); a domain code that reveals state the caller may not see; a status changed for routes whose errors the table does not list.

## Constraints
Stdlib only; no new dependency, role, toolchain or service; no migration; `scripts/check.sh` green, tests first, negative controls, handoff and docs.

## Approaches considered
- **E1, chosen:** the contract table is the authority; routes change to match it; one code table plus a two-way test.
- E2: change the table to match the routes. Fewer edits, but it rewrites a published contract to fit accidents, and still sends no domain codes.
- E3: codes only, no status changes. Leaves the statuses a client was promised wrong.

## Decisions I made (correct me)
1. **404 stays generic.** The table's 404 entries (`BOOKING_NOT_FOUND`, `PAYMENT_NOT_FOUND`) stay in the table as documentation; routes answer `NOT_FOUND` as today so unknown and somebody-else's ids stay identical.
2. **Status changes** to the table's: check-in window, reschedule notice, price differs, no cancellation policy, idempotency key reused: 409 to 422; self approval 409 to 403; court not bookable 404 to 422 (the court is the caller's input; unknown and other-organization courts give the same 422); service invalid input 422 to 400 (the routes' own field validation keeps 422).
3. **Field errors kept:** reschedule court errors keep `field_errors: [new_court_id]` and now also carry `RESCHEDULE_WRONG_VENUE` or `COURT_NOT_BOOKABLE`.
4. **Player package:** add `player.ErrTooManyHolds` as 409 `TOO_MANY_HOLDS` and scan `player` in the contract test; `player.ErrNotFound` is 404 generic and `player.ErrNotCancellable` is the same value as `booking.ErrNotCancellable`.
5. **Message:** unchanged generic text of the status.

## Left to the builder
Where the table lives (one file in `httpapi`); how the two-way test reads the contract; wording of the change record and handoff.

## Questions for the owner
1. The contract table is the authority and the listed statuses change to it, including self approval becoming 403 and court not bookable becoming 422.
2. Error bodies carry the domain code except for 404, which stays generic to keep unknown and somebody-else's ids identical.
3. Service-level invalid input moves from 422 to 400 as the table says (routes' own field validation stays 422).
