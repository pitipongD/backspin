# Change record: Extend the Phase 1 entry-gate waiver to slice 24 (error statuses and codes follow the contract)

- **Date:** 2026-12-30
- **Decision or change ID:** API standards (contract `x-domain-errors`, slice 8); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 23 extension; design `docs/superpowers/specs/2026-12-30-phase1-slice24-error-contract-alignment-design.md`; plan `docs/superpowers/plans/2026-12-30-phase1-slice24-error-contract-alignment.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-30: asked for the next slice, chose scope B (routes and contract agree on errors), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes (client-visible)
- Error bodies of mapped service errors carry the domain code in `error.code` (for example `RESCHEDULE_LIMIT_REACHED`, `BOOKING_SLOT_UNAVAILABLE`, `DUPLICATE_SLIP`, `HOLD_EXPIRED`, `TOO_MANY_HOLDS`) instead of `CONFLICT` or `VALIDATION_FAILED`. Envelope, message and `field_errors` shape are unchanged. 404 answers keep the generic `NOT_FOUND` so an unknown id and somebody else's id stay identical.
- Status changes to the contract table: check-in window 409 to 422; reschedule notice 409 to 422; reschedule price differs 409 to 422; no cancellation policy 409 to 422; idempotency key reused 409 to 422; refund self approval 409 to 403; hold on an unknown or non-public court 404 to 422 (`COURT_NOT_BOOKABLE`, one body for both); service-level invalid input 422 to 400.
- Added route-level checks so that body problems stay 422 field errors: hold end not after start, slip reference over 200 characters, blank no-show reason, blank slip rejection reason.
- Contract: `player.ErrTooManyHolds` (409 `TOO_MANY_HOLDS`), `player.ErrNotFound` and `player.ErrNotCancellable` added to `x-domain-errors`; the contract test now scans `player`. One table `domainErrors` in code; a test fails when it and the contract differ.
- No migration, no new function, no new role, no new route.

## Why
A client generated from the contract could not tell one 409 from another and some statuses differed from what the contract promised.

## Impact and risk
Any client that matched on `CONFLICT` or on the old statuses for these errors breaks; no client exists yet. Not changed on purpose: the availability grid's 404 for a court it cannot show (it hides which ids exist); date checks of the availability and report routes answer 422 field errors while the table says 400. No independent review.

## Follow-up
Decide the date-check status; decide whether pricing errors can reach a route (they are not mapped and would answer 500); enter approver name and end date; independent review of slices 14 to 24; reschedule by players.
