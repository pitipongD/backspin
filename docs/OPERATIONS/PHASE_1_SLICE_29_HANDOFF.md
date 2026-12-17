# Phase 1 slice 29 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice29-blackout-routes`, cut from `main` at `9681564` (not stacked on slices 27 and 28). Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-29-waiver-extension.md` (Extension 30). Design: `docs/superpowers/specs/2026-12-31-phase1-slice29-blackout-routes-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice29-blackout-routes.md`. Nothing committed or pushed when this was written.

## What was built
- Migration `0023_court_blackout_lift.sql`: lift columns, trigger `court_blackouts_lift_only`, update policy, column grant to `backspin_app` (see the change record). Applied to the local database only.
- `occupancy.ApplyBlackout` (actor and audit `court.blackout`), `occupancy.LiftBlackout` (audit `court.blackout_lift`), three routes, `BlackoutResolver`, six error rows, contract operations `createCourtBlackout`, `listCourtBlackouts`, `liftBlackout`.
- Tests: SQL `rls_court_blackouts_test.sql` (19th SQL file), 7 in `occupancy` (`blackout_lift_integration_test.go`), 8 in `httpapi` (`blackout_integration_test.go`), two audit exercisers, one added row in the error branch test, contract entries.

## Verified by actual runs (2026-12-31)
- `bash scripts/check.sh` exit 0 ("all local checks passed"; migrations applied, 19 SQL test files).
- `go test -race -p 1 -count=1 -v ./...` exit 0: **509 top-level passed (494 on `main` plus 15 new), 0 failed, 0 skipped**, 21 packages ok.
- `-count=5` with `-race` on occupancy, httpapi, contract, payment, audit: exit 0.
- Migration controls (broken statement applied by hand with `scripts/db.sh psql`, SQL test run, then restored; the final state was checked): trigger dropped, the test failed ("a second lift was accepted"); whole-table update grant, the first version of the test did **not** fail, so a direct privilege check (`has_column_privilege`, no delete, worker and customer) was added and then failed as expected; organization condition of the policy dropped, the test did **not** fail (see not pinned); worker granted `UPDATE (reason)`, the first check used the table-level function and did not fail, changed to `has_any_column_privilege` and then failed.
- Code controls, each restored and diff-checked: delete regardless of end time (failed); delete by court and range instead of by source (first test too weak, strengthened with a second booking, then failed); court row lock removed (did **not** fail, see not pinned); audit removed from lift and from create (failed); ended blackout allowed (failed); wrong function guard (failed); 90-day and 365-day guards removed (failed); conflict list including blackouts (first test did not reach the case, changed to an overlapping blackout, then failed); 409 rows removed (first run deleted nothing because BSD `sed` has no `\|`, redone, failed); create recorded as a system event (first build failed on an unused variable, redone, failed); generic 404 branch disabled (failed in `TestDomainErrors_ServiceFailureBranches`); contract entry removed (failed in both contract tests).

## Rulings made while building
1. Lifting needs only `blackouts.manage`; there is no separate lift function (as designed).
2. A blackout over time already held by another blackout is not a conflict; only bookings are reported.
3. The list shows blackouts whose end is after now, lifted ones included with `lifted_at`.
4. Contract operation docs say bookings are "reported, never changed (DR-17 is open)".

## Not pinned, not built, not verified
- **Not pinned:** the organization condition in the update policy (a cross-organization update changes 0 rows in the SQL test, but the select policy, which an update needs to pass first, already hides foreign rows, so replacing the update policy with `true` was not detected: the control passed); the court row lock in `LiftBlackout` (the control passed: lift and hold are serialized by the conditional delete and the exclusion constraint as well).
- **Not built:** DR-17 handling of bookings inside a blackout; notifications; recurring or venue-wide blackouts; editing a blackout; deleting future operating hours; tournament blocks.
- **Not verified:** the migration on any database but the local one; no independent review; this is a self-review by the author, not a fresh reviewer.

## Decisions that can force rework
DR-17 (what happens to the bookings inside a blackout); whether lifting should need a stronger function than creating; slices 27, 28 and 29 touch the same registration, error table, contract and audit files, so whichever merges later rebases.
