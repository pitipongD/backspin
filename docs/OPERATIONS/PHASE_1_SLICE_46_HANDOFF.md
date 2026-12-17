# Phase 1 slice 46 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice46-list-members`, **stacked on `phase1-slice45-my-organizations`** (pull request 50; none of the stack is merged); its pull request targets the slice 45 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-46-waiver-extension.md` (Extension 46). Design and plan under `docs/superpowers/`.

## What was built
- `membership.ListMembers` (two queries: the caller's own active rows decide owner / managed venues / forbidden / not found; then the scoped list joined to users) and `GET /api/v1/organizations/{organization_id}/members`; contract operation `listMembers`. No migration.
- Tests: eight in `internal/membership` (owner sees all in order with email, manager scoped to own venue and no owners, `staff.manage` staff scoped, staff without it forbidden, non-member and unknown organization not found, manager of one venue and staff of another sees only where it qualifies, revoked/expired/disabled absent, cap constant); seven route tests (owner list, manager scope, 403, 404 identical for a non-member and an unknown organization, bad id 404, 401, no email in the logs).

## Verified by actual runs
See the gate lines in `PHASE_1_GATE_STATUS.md`. Controls (each restored and diff-checked): venue scoping removed (four tests failed, including the manager route test); expiry condition on listed rows removed (the revoked/expired test failed); the forbidden branch removed (the staff 403 tests failed at both levels).

## Honest notes
- Three route tests (bad id, 401, no email in logs) passed on first run before the route existed, because the missing route already answers 404 or 401; they are guards for the finished route rather than red-first tests. The scope, 403 and 404-identity tests were red first.
- The list contains personal data (email). Not logged (tested); not shown to staff without `staff.manage`.

## Limits
Cap 200 with no pagination; no grant, revoke, invitation or search; a member holding `staff.manage` on a venue also sees other managers of that venue; self-review only; stacked.

## Decisions that can force rework
Whether managers should see each other's rows; whether email should be masked; pagination.
