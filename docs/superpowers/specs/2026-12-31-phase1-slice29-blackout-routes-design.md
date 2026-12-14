# Phase 1 slice 29: staff close a court for maintenance, and lift it, over HTTP (design)

Status: awaiting approval, 2026-12-31. The owner chose scope B and **allowed one new migration** (2026-12-31, "เลือก B อนุญาต migration"). Branch from `main` (slices 27 and 28 are in pull requests 32 and 33, not merged). No new database role, no dependency, no toolchain change, no new service.

## Intent and why
A court needs to be closed for repairs, weather or events, and the closure must be correctable. The service `occupancy.ApplyBlackout` exists and blocks the time through the occupancy table, but it writes no audit event, does not know who acted, has no route, and **a blackout can never be lifted**: the runtime role may only select and insert in `court_blackouts` (migration 0007 says lifting is "a later, separately designed action"). A wrong date therefore needs a database fix. The matrix gives "Create blackout / maintenance" to owners, managers and staff holding `blackouts.manage`.

## What I found
- `ApplyBlackout` locks the court row, clears expired holds in the interval, reports existing bookings in the interval as conflicts without touching them (T1-AC-010), writes the blackout and one occupancy row per free sub-range. The result carries `ConflictSourceIDs`, which are booking ids (other blackouts are filtered out).
- `court_occupancy` already allows the runtime role to `DELETE` its rows (row-level security by organization). So lifting needs no new right on that table; it needs a way to mark the blackout record as lifted and to say who lifted it and why.
- `court_blackouts` is immutable for the runtime role: grants are `SELECT, INSERT`, no update policy. In actor mode (customers) it is denied entirely by a restrictive policy from migration 0021; that stays.
- The test harness cleans tables as the table owner, so a new nullable column does not disturb it.
- No service writes an audit event for a blackout; the audit coverage test will demand exercisers for any new action.
- What happens to a booking that falls inside a blackout is an open decision (DR-17); today the service only reports it. That stays as it is.

## Goals
1. Migration `0023`: add `lifted_at timestamptz`, `lifted_by uuid`, `lift_reason text` to `court_blackouts`, all null while active; a table trigger that allows exactly one change to an existing row, null to set on those three columns together (with a non-blank reason), and refuses every other update; an update policy for `backspin_app` by organization; `GRANT UPDATE (lifted_at, lifted_by, lift_reason)` to `backspin_app`. No new role, no delete right on `court_blackouts`, nothing for `backspin_worker`. A SQL test file for it (the nineteenth).
2. `occupancy.ApplyBlackout` takes the acting user and writes one audit event `court.blackout` in the same transaction (an empty actor records a system event whose reason says so, as pricing does; the route always sets it). New `occupancy.LiftBlackout(ctx, tx, actorID, blackoutID, reason, now)`: marks the record lifted and deletes the blackout's occupancy rows that end after `now` (rows that ended are kept as history), one audit event `court.blackout_lift`.
3. `POST /api/v1/courts/{id}/blackouts` (function `blackouts.manage`): body `starts_at`, `ends_at` (RFC 3339), `reason`. Answers 201 with the blackout and `conflicts`: the ids of bookings inside the interval, which the route does not touch.
4. `GET /api/v1/courts/{id}/blackouts` (function `blackouts.manage`): the court's blackouts that have not ended, lifted or not, newest first, at most 100.
5. `POST /api/v1/blackouts/{id}/lift` (function `blackouts.manage`): body `reason`. 200; a blackout already lifted answers 409 `BLACKOUT_STATE_CONFLICT`; one that has already ended answers 409 as well.
6. Every write needs an Idempotency-Key and strict JSON; another organization's ids answer the same generic 404 as unknown ids; domain errors in the table and in `x-domain-errors`; contract operations and schemas.
7. Tests first, watched red; negative controls; `scripts/check.sh` exit 0; the migration is forward-only and the existing SQL and Go suites stay green.

## Non-goals
Deciding what happens to bookings inside a blackout (cancel, move, refund: DR-17); notifying anyone; recurring blackouts; blackouts for a whole venue (one call per court); editing a blackout (lift and create again); deleting future operating hours or any other new right (the slice 27 correction path is its own slice); tournament blocks.

## Anti-goals
A blackout that cancels, moves or refunds a booking; a lift that frees time another source now holds (it deletes only rows whose source is that blackout); a lift that rewrites what the blackout was (start, end, reason, creator stay); a runtime role that can update any other column or delete blackouts; an error body that names bookings of other organizations; a lifted blackout that still blocks a hold.

## Constraints
Migration forward-only, in its own file, no edit of earlier migrations. The runtime role gets the narrowest grant that does the job (column-level update on three columns). Go tests with `-p 1`. 404 bodies identical for unknown and foreign ids. No password-like literals in tests.

## Approaches
**B1 (chosen): record the lift on the blackout row, delete only its occupancy rows.** Keeps history, one new grant on three columns, reuses the delete right occupancy already has.
**B2: delete the blackout row and its occupancy.** Needs a delete grant on the blackout table and loses the record of who closed the court and who reopened it. Rejected.
**B3: a `status` column with a state machine.** More general but more surface than a one-way lift needs. Rejected for now.

## Decisions I made (you can change any)
1. **Interval rules:** `starts_at` may not be before now (a one-minute grace, as for policies); `ends_at` must be after `starts_at`; the interval is at most 90 days; the start is at most 365 days ahead. These stop a typo in the year from closing a court for years; they are guards, not requirements.
2. **Reason** 1 to 200 characters after trimming, for both create and lift.
3. **Bookings inside the interval are reported, never changed.** The 201 body lists their ids so staff can handle them; whether the system should do more is DR-17.
4. **A lift deletes only occupancy rows that end after now.** Past rows stay as history. Lifting a blackout that has ended is refused (nothing to lift).
5. **Lifting is open to every holder of `blackouts.manage`**, not only to the person who created the blackout.
6. **Fixed audit reasons:** `court blackout created: <reason>` and `court blackout lifted: <reason>` (the staff member's text, as for price rule retire).
7. **List shows `lifted_at` as a timestamp or null**, never the lifter's user id.
8. **Court status does not matter:** a blackout can be set on a court in any status as long as the court exists (archived courts included; harmless).

## What is left to the builder
File and test names; the trigger's exact form; JSON field names (snake case); how `ConflictSourceIDs` is limited in size (cap the list at 100 and say so in the body if cut); where the migration's SQL test lives among the existing ones.

## Open and unverified after this slice (stated now)
The migration will be run on the local database through `scripts/db.sh` and the existing SQL tests; I will not claim anything about production roles beyond the grants in the file. Not run: several processes blacking out one court at once (the court row lock is existing behavior; one parallel test in one process); time zones other than Asia/Bangkok (the interval is absolute time); a real client. No independent review of this slice, of the migration, or of the stack in `main`.

## Merge order
Slices 27 and 28 and this one edit shared files (`staff_routes.go`, `domain_errors.go`, the OpenAPI file, `contract_test.go`, the audit files, docs index files). Behavior is independent; whichever merges later rebases. The migration number 0023 is free on `main` and in both open pull requests; if another slice adds a migration first, this one is renumbered.

## Three questions for the owner
1. Is the scope the whole slice: create, list and lift a blackout for one court, with the migration of goal 1 (three nullable columns, a one-way update, a column grant) and nothing else, no change to bookings inside a blackout?
2. Do you accept decisions 1 to 3 (interval guards of 90 days length and 365 days ahead, reason of 1 to 200 characters, bookings inside the interval reported and never changed)?
3. Do you accept decisions 4 and 5 (a lift deletes only the blackout's occupancy that ends after now and is refused for a blackout that has ended, and any `blackouts.manage` holder may lift any blackout of the court)?
