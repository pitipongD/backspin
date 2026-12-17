# Phase 1 slice 49 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice49-integration-idempotent`, cut from the slice 46 head (`b497c93`) with slices 27, 28 and 30 merged in. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-49-waiver-extension.md`. An **integration candidate**: nothing is merged into `main`; the owner has not decided the real merge order.

## What was built
- Three merges, each a local merge commit, resolved by hand with the rules recorded in `PHASE_1_MERGE_TRIAL_2.md` (conflicts in 10, 13 and 12 files; the same hand fixes: closing braces supplied in `payment/audit_integration_test.go`, `staff_routes.go` and `resolve.go`; `contracts/openapi/openapi-v1.json` merged by key; the three stale `court.*` internal-error exemptions of slice 30 dropped).
- The nine POST routes wrapped with `idempotent(...)` in the `add` helper of `court_setup_routes.go`, `price_rule_routes.go`, `policy_routes.go` and `venue_routes.go`; guards stay outside.
- Tests (`idempotent_setup_integration_test.go`): replay and effect count for each of the nine routes, key reuse across routes (422), a failed write is not stored (court status 409 then success with the same key), a refused request stores nothing, eight simultaneous creates make one court.
- Contract: description and `Idempotent-Replay` header on the nine operations.

## Verified by actual runs
- Before the change (after the merges): 731 passed, 1 failed, the failure being the walk test naming exactly the nine routes.
- After: **736 Go tests passed, 0 failed, 0 skipped**; `scripts/check.sh` **exit 0** (including the SQL tests on the database at migrations 0001 to 0028).
- Controls: wrap removed from the policy route, then from the venue routes: the walk test and the family test failed each time; files restored and diff-checked.

## Existing tests changed (read these)
- `TestCourtSetup_RepeatedCreateWithTheSameKeyMakesASecondCourt` documented the old behaviour; renamed `...MakesNoSecondCourt` and inverted.
- `TestVenues_ReadinessGates`, `TestVenues_SubmitPublishUnpublishLifecycle` and `TestVenues_PublishAndUnpublishDecideBookability` sent different requests under one key; they now use `freshKey(...)`.

## Limits
One merge order; resolutions by the code's author; self-review only. PATCH and PUT routes of slices 27, 28 and 30 are not wrapped and not covered by the walk test. `AUTHORIZATION_MATRIX.md` still says blackouts have no route (stale text from slice 28's paragraph). The merge commits are local; nothing pushed.

## Decisions that can force rework
The real merge order; whether PATCH and PUT writes also need replay; the 24-hour window (decision 8).
