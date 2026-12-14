# Phase 1 slice 27 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice27-court-setup`, cut from `main` (slices 9 to 26 are in `main` through pull request 29, unreviewed). Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-27-waiver-extension.md` (Extension 28). Design: `docs/superpowers/specs/2026-12-31-phase1-slice27-court-setup-routes-design.md`; plan: `docs/superpowers/plans/2026-12-31-phase1-slice27-court-setup-routes.md`.

**This is the author's own account. No one else has reviewed it.** Slices 9 to 26 under it are also unreviewed (`PHASE_1_REVIEW_PACKAGE.md`).

## What was built
- `internal/court/setup.go`: `Create`, `Edit`, `Load`, `ChangeStatus`, `ChangeHours` take the acting user and write one audit event (`court.create`, `court.update`, `court.status`, `court.hours_replace`) in the same transaction. New errors `ErrArchived`, `ErrHoursConflict`, `ErrNotActivatable` (an `ActivationError` unwraps to it).
- `httpapi/court_setup_routes.go`: `POST /api/v1/venues/:id/courts`, `PATCH /api/v1/courts/:id`, `POST /api/v1/courts/:id/status` (function `courts.manage`), `PUT /api/v1/courts/:id/operating-hours` (function `hours.manage`); guard, resolver, strict body, Idempotency-Key as on the other staff routes. An activation that lacks something answers 422 `COURT_NOT_ACTIVATABLE` with one field error per missing item (`serviceFailure` handles `*court.ActivationError` first).
- Contract: four operations, schemas, six `x-domain-errors` entries; the contract test now compares PATCH and PUT routes and scans the `court` package.

## Verified by actual runs (2026-12-31)
- Reproduction first: `ReplaceOperatingHours` called twice for one date fails with a check-constraint violation (`court_operating_hours_check1`, SQLSTATE 23514), which a route would have answered as 500. `TestReplaceOperatingHours_TheSameDateTwiceFails` records it; `ChangeHours` answers `ErrHoursConflict` (409) instead.
- Red before green for every new test (build failures, then stubs returning an error, then 404/405 from the router for the routes).
- `go test -race -p 1 -count=1 -v ./...`: **521 top-level passed (27 new), 0 failed, 0 skipped, 21 packages ok**; 18 SQL test files (no migration). `-count=5` on `court`, `httpapi` and `contract`: exit 0. `bash scripts/check.sh`: exit 0 ("all local checks passed"), run after all code and documents except this line were final.
- Negative controls (each restored, restore checked by diff and a green run): conflict check removed (3 tests fail); tomorrow taken from the UTC date (fails); audit call dropped (coverage test and the status test fail); archiving allowed in the service (fails); court row lock removed (parallel test fails); guard function swapped on create and on hours (separation tests fail); `archived` accepted by route validation (fails); the 404 branch of `serviceFailure` given a domain code (caught only by the direct branch test, not by the route tests, because the guard answers 404 first; a `notfound-court` case was added to that test); the `ErrNotActivatable` row removed and a contract entry removed (table and contract tests fail); actor taken from the wrong id (the first version of the test did not catch it because it counted events by target; an actor assertion was added and then failed as expected); hours route clock replaced by `time.Now` (fails); date refusal answered on the wrong field (fails).

## Rulings made while building
1. **A court with no windows yet may start its hours today** (default today), which deviates from design decision 2 ("tomorrow or later"). Reason: activation needs hours in force today, so with a strict "tomorrow" rule a new court could not be activated on the day it is created. With windows on record the rule is as approved: later than the venue-local today, default tomorrow. Cost if wrong: a first set of hours dated today cannot be refused afterwards (it can only be followed by a later change).
2. The `court` package was added to the contract test's scan and the two hours rows (`ErrInvalidWindows`, `ErrHoursConflict`) were added in Task 2, not Task 3, because the scan flags every unmapped `Err` of a scanned package.
3. The hours route checks windows itself with `court.ValidateWindows` (field `windows`); an `ErrInvalidWindows` that comes back from the service is therefore the date rule and is answered on the field `effective_from`. A second sentinel for the date would have needed its own contract entry.
4. No per-task commits (the plan said commit per task): the owner commits on request, as in every earlier slice.
5. `PATCH` is last-write-wins (no If-Match); the `version` column is incremented; each change has an audit event with old and new values.
6. Names and surfaces are trimmed and limited to 120 and 60 characters; capacity 1 to 100. These limits are mine, not from a requirement.

## Review Focus of the plan, and what pins each
1. Function separation and other-organization 404: `TestCourtSetup_FunctionsAreSeparate`, `TestCourtSetup_OtherOrganizationAndUnknownIdsAnswerIdentically`, `TestCourtHours_FunctionsAreSeparateAndOtherOrganizationIs404`.
2. Same date twice, today, earlier, before a planned change: `TestCourtHours_TodayEarlierAndConflictingDatesAreRefused`, `TestChangeHours_*` in `internal/court`, parallel test run with `-count=5`.
3. Venue-local tomorrow at 23:30 UTC: `TestChangeHours_VenueLocalDayAtTheUTCBoundary`, `TestCourtHours_TomorrowIsTheVenueLocalDay`.
4. Archived refused, editing an archived court 409, activation names what is missing: `TestCourtSetup_FieldValidation`, `TestCourtSetup_ArchivedCourtCannotBeEdited`, `TestCourtSetup_StatusFollowsTheMachineAndNamesWhatIsMissing`.
5. Repeated create with the same key makes a second court: `TestCourtSetup_RepeatedCreateWithTheSameKeyMakesASecondCourt` (it names the behavior; it will fail when a key store exists, on purpose).

## Not built, not verified
Venue create, edit, policy values, submit, approve and publish; blackouts and maintenance conflicts (DR-17); price rules; archiving a court (needs an organization-role check); deleting or correcting a future-dated hours change (needs a delete grant, a migration); a key store for HTTP writes; optimistic locking. Activation over HTTP needs an operator to publish the venue and a published price rule. Not run: several processes against one database (the parallel test uses goroutines in one process); a venue in a time zone other than Asia/Bangkok (the boundary tests use Bangkok only); a real client or proxy; timing differences between 403 and 404. The window limit of 28 entries per request and the name, surface and capacity limits are untested against a requirement. No independent review of this slice or of the stack under it.

## Decisions that can force rework
Whether staff with only `courts.manage` should be able to move a court to `suspended` (the matrix says suspension of a venue is a platform action; for a court it is silent); whether a court in `maintenance` with future bookings needs a conflict list before the change is allowed (DR-17); whether the owner wants a delete grant (migration) so that a mistaken future hours change can be corrected.
