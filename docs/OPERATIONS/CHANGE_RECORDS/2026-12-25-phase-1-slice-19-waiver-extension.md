# Change record: Extend the Phase 1 entry-gate waiver to slice 19 (player read access, customer database role)

- **Date:** 2026-12-25
- **Decision or change ID:** ADR-013 (tenant isolation), DR-11 (authorization matrix); REQ-001 T1-AC-002, 003; extends `2026-11-30-phase-1-entry-gates-waiver.md`; design `docs/superpowers/specs/2026-12-25-phase1-slice19-player-access-design.md`; plan `docs/superpowers/plans/2026-12-25-phase1-slice19-player-access.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-25: asked for the next slice, chose a written design for the customer role, approved the new database role `backspin_customer`, the provisional cap of 3 active holds per player (built in slice 20) and that every player route needs a signed-in user ("อนุมัติ ทั้งสามข้อตามที่เสนอ"), then asked to continue with the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- Migration 0020: database role `backspin_customer` (NOLOGIN, no superuser, no BYPASSRLS) with SELECT-only grants and customer row-level-security policies: published venues and what hangs off them (policy, active or maintenance courts, operating hours, published price rules, published cancellation policy), busy intervals of visible courts through the columns `court_id`, `during`, `hold_expires_at` only (no source id, source type or organization), and the caller's own `bookings` plus the intents, events and refunds of those bookings (staff-only columns left out). `backspin_app` is a member with `INHERIT FALSE, SET TRUE` and switches with `SET LOCAL ROLE`; no new login, password, pool or setting.
- `database.Pool.WithCustomerTx(ctx, userID, fn)`.
- Routes under `/api/v1`, any signed-in user: `GET /venues`, `/venues/:id`, `/venues/:id/courts`, `/me/bookings`; `GET /bookings/:id` and `GET /courts/:id/availability` now serve both audiences (guard `StaffOrPlayer`). `GET /bookings/:id` answers `{booking}` as the contract's `BookingResult` says.
- OpenAPI contract: four new operations, `getBooking` implemented.

Not waived and not started: player writes (hold, pay, cancel) and the hold cap (slice 20), anonymous browsing, MFA, refunds, venue and court CRUD.

## Why
The staff-side shortcut (tenant context set to the venue's organization) would make the database treat a player as a member. The customer role lets the database itself refuse a handler mistake such as a missing `WHERE user_id`.

## Impact and risk
A new database role and a new reading path over booking rows. The role protects against handler mistakes, not against SQL injection in the API process (which could `RESET ROLE`, though it already runs as `backspin_app`). The hold expiry of a player's own booking is not readable (it lives in occupancy rows whose source ids stay hidden) and is omitted from the player view until slice 20 decides how to expose it. No independent review.

## Follow-up
Enter approver name and end date; independent review of the migration and policies; slice 20 (player writes, hold cap, hold expiry in the player view); review of slices 14, 15, 17 and 18.
