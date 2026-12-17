# Phase 1 slice 27: staff set up courts and operating hours over HTTP (design)

Status: awaiting approval, 2026-12-31. The owner chose scope A on 2026-12-31. Branch from `main` (slices 9 to 26 are already in `main` through pull request 29; this slice is not stacked). Adds routes, one contract change set, audit events and one fix to an existing function; no migration, role, dependency or service.

## Intent and why
Today a court can be read over HTTP but not created or changed: `court.CreateCourt`, `SetCourtStatus` and `ReplaceOperatingHours` exist only as service functions that tests and a seed script call. The pilot venue (Troops) cannot set up or adjust its own courts without an operator working in the database. This slice gives venue staff the routes the authorization matrix already promises them: create and edit a court and change its status (function `courts.manage`), and change weekly operating hours (function `hours.manage`).

## What I found
- Services exist and are tested: `court.CreateCourt` (always `draft`), `SetCourtStatus` (state machine plus activation checks: surface, capacity, published venue, operating hours in force today, a published price rule), `ReplaceOperatingHours`. Nothing edits a court's name, surface or capacity after creation.
- None of them writes an audit event. Every other state-changing service does (slice 6). Court setup is a privileged action, so the routes need audit events written in the same transaction.
- The guard is venue-scoped: `RequireFunctionFor(a, function, "id", VenueResolver())` for create under a venue, `CourtResolver()` for a court. Both exist and answer 404 for invisible or unknown ids, 403 for visible but denied.
- `membership.Can` answers by function and cannot tell a manager from a staff member who was granted `courts.manage`. The matrix lets only managers and owners **archive** a court. A function guard alone cannot enforce that.
- `ReplaceOperatingHours` closes windows that are still open on the day before `from` and inserts the new ones. Called twice with the same `from`, the second call would close the just-inserted windows to `from - 1`, which violates the table's `effective_to >= effective_from` check. I have not run it; the first test of the plan reproduces it. There is no DELETE grant on the table, so a window cannot be removed, only closed.
- Activation needs `venue_published`, and there is no route to publish a venue (the review flow needs platform roles that do not exist). Through HTTP, a court can therefore reach `active` only after an operator publishes the venue and a price rule exists. This is a real limit of the slice, not a bug in it.
- Errors: `court.ErrNotFound`, `ErrInvalidTransition`, `ErrInvalidWindows` and `*ActivationError` (a type that lists what is missing) have no row in the error table or the contract.

## Goals
1. `POST /api/v1/venues/{id}/courts` (function `courts.manage`): body `name`, optional `surface`, optional `capacity`. Answers 201 with the court in `draft`.
2. `PATCH /api/v1/courts/{id}` (function `courts.manage`): any of `name`, `surface`, `capacity`. A court that is `archived` cannot be edited.
3. `POST /api/v1/courts/{id}/status` (function `courts.manage`): body `status`, one of `active`, `maintenance`, `suspended`. `archived` is refused over this route (decision 3). An activation that lacks something answers 422 with the list of what is missing.
4. `PUT /api/v1/courts/{id}/operating-hours` (function `hours.manage`): body `windows` (weekday, open, close) and optional `effective_from`. Decision 2 fixes the date rules.
5. Every write needs an `Idempotency-Key` (8 to 128 characters, as everywhere), writes one audit event in the same transaction (actor, court, what changed, a reason line such as `court created`), and uses the existing guard, resolvers and error table.
6. Domain errors in the table and in the contract's `x-domain-errors`: 404 generic `NOT_FOUND`, 409 invalid transition, 422 invalid windows, 422 activation with `missing`. The contract test and the two-way table test keep passing.
7. A test first reproduces the double-replace failure of hours, then passes.
8. Court editing and creation never cross organizations: a court of another organization answers like an unknown id.

## Non-goals
Venue create, edit, submit for review, approve and publish; venue policy values (slot minutes, horizon, hold time, buffer); blackouts and maintenance conflicts; price rules; archiving a court; deleting anything; a list of operating hours; photos; any change to the player-facing grid; MFA; platform roles.

## Anti-goals
A staff member with only `courts.manage` archiving a court; an activation that skips a check the service makes; a status change that silently cancels or moves a booking; a court of one organization visible or changeable from another; an error body that says why an id is invisible; any money or ledger change.

## Constraints
No migration, no new role or grant, no dependency, no new service. Go stdlib plus what the repository already uses. Tests first and watched red; `scripts/check.sh` exit 0; Go tests with `-p 1`; the response and request shapes follow the existing contract style (money and time shapes are unaffected).

## Approaches
**A1 (chosen): HTTP routes over the existing services, with audit.** Add `UpdateCourt` to the court service, audit calls around each write, four routes, the contract entries and the error rows. Small, uses the guard exactly as the other staff routes do. Cost: the hours fix needs a rule (decision 2) and activation still depends on an operator publishing the venue.
**A2: also venue create, edit and publish.** Needs an organization-level role check (the guard is venue-scoped) and the admin review flow, which needs platform roles. Rejected for this slice: it pulls in the unbuilt part.
**A3: a migration that lets a future window be deleted and replaced.** Fixes the typo case fully but changes the privileges of a database role on an existing table. Rejected for now (decision 2 states the consequence).

## Decisions I made (you can change any of them)
1. **Scope as listed in the goals.** Consequence: a venue's first activation still needs an operator to publish the venue and a published price rule.
2. **Operating hours dates (no migration).** `effective_from` defaults to the venue-local day after today and must be later than today (changes apply from the next day, never retroactively; availability already served is not rewritten). If a window already starts on that date or later, the route answers 409 `HOURS_CHANGE_CONFLICT` and the owner picks a later date. Consequence: a typo in a future-dated change cannot be corrected except with a later date until a later slice adds a delete grant (A3).
3. **Status changes and bookings.** A court can go to `maintenance` or `suspended` while future bookings exist; the bookings are not touched and only new holds are refused (`COURT_NOT_BOOKABLE`, already so). What to do with the existing bookings is the maintenance conflict rule that DR-17 leaves undecided. `archived` is refused over this route with 422 `VALIDATION_FAILED` on the `status` field, because archiving is for owners and managers only (matrix) and this slice builds no organization role check.
4. **No optimistic locking** on `PATCH` (no `If-Match`): last write wins; each change has an audit event. The `version` column is still incremented.
5. **Reasons in audit events** are fixed phrases per action (`court created`, `court updated`, `court status changed`, `operating hours replaced`), with the changed fields and old and new status in `Detail`, never free text from the request.

## What is left to the builder
File and test names; the exact JSON field names (follow the existing contract's snake case); the audit action constants; whether `UpdateCourt` takes a struct of optional fields; how `*ActivationError` is added to the table (an `errors.As` row type is likely, since the table holds sentinel errors) and what the 422 body looks like (`missing` as a list of the five known strings).

## Open and unverified after this slice (stated now)
The double-replace failure is a prediction until the first test runs. Not run: several staff changing one court at once beyond one parallel test; a venue in a time zone other than Asia/Bangkok; any real client. No independent review of this slice or of the stack it builds on.

## Three questions for the owner
1. Is the scope in the goals and non-goals the whole slice: four court and hours routes with audit, and nothing for venues, blackouts, prices or archiving?
2. Do you accept the hours rule of decision 2 (changes start tomorrow or later, never today or earlier, no deleting a future change, a conflicting date answers 409) instead of adding a migration for deletes?
3. Do you accept decision 3 (a court can be put into maintenance or suspension while future bookings exist, those bookings stay untouched, and archiving is not available over HTTP yet)?
