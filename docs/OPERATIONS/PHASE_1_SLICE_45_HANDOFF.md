# Phase 1 slice 45 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice45-my-organizations`, **stacked on `phase1-slice44-create-organization`** (pull request 49; none of the stack is merged); its pull request targets the slice 44 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-45-waiver-extension.md` (Extension 45). Design and plan under `docs/superpowers/`.

## What was built
- `membership.MyOrganizations` (one query: memberships joined to organizations and users, roles aggregated and sorted, ordered, limit 100) and `GET /api/v1/me/organizations`; contract operation `listMyOrganizations`. No migration.
- Tests: seven in `internal/membership` (names and roles, two roles once and sorted, expired and revoked absent, expired role absent where a live one remains, other users' organizations never shown, disabled user empty, ordering and cap constant); five route tests (what a person belongs to, an organization just created is listed as owner, empty is `[]`, 401, another user's organization never appears).

## Verified by actual runs
See the gate lines in `PHASE_1_GATE_STATUS.md`. Controls (each restored and diff-checked): the expiry condition removed (one test failed, the sharper expired-role test); the user filter removed (two membership tests failed).

## Honest notes
- The first expiry control failed **no** test: with only an expired membership the organization is already hidden by row-level security, so the expiry condition was not the only guard. I added the test where a live role remains in the same organization; it fails without the condition.
- With the user filter removed, the route tests still passed (row-level security and the tenant context hide other organizations); only the two membership tests that look at roles failed. The route tests therefore do not pin the filter by themselves.

## Limits
Cap of 100 with no pagination; no member lists, grant, revoke or invitation; self-review only; stacked, cannot merge before pull requests 49 and the ones it rests on.

## Decisions that can force rework
Whether the list should include per-organization venue scope, and whether to paginate.
