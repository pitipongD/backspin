# Phase 1 slice 43 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice43-review-package-4`, cut from `main` (`9681564`); its pull request targets `main`. **Documents only:** `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_4.md`, this note, and the design and plan files. No code, migration, contract, waiver or shared file was changed, and no pull request was touched.

## What was produced
Review package 4 for slices 40 to 42 (pull requests 45 to 47): the stack and sizes, the one production change (slice 42's check in `ApplyBlackout`), risk areas with ways to try to break each, one list of open items from all handoffs, questions for the reviewer, a proposed merge order, the integration trial, and statements that earlier documents make wrong (listed, not rewritten).

## Verified by actual runs (this slice)
- Facts: `git diff --shortstat` per branch, migrations (none in 41 or 42), `gh pr view`/`gh pr list` read-only, `git merge-tree` of the slice 42 head against `main` (clean) and slices 27, 28, 30 (8, 12, 10 files; the same lists as for the slice 39 head).
- Integration trial (throw-away worktree, slice 42 head plus 27, 28, 30): conflicts 8, 13, 12 while merging; `gofmt -w` on three files; build and vet clean; Go `-race -p 1`: **690 passed, 2 failed, 0 skipped**, the same two failures as packages 2 and 3 (nine unwrapped POST routes; slice 28's error exemption against slice 29); SQL tests 21 files exit 0; the trial's `check.sh` exit 1 from those two failures, its secret scan found no leaks. Slice 41's and 42's tests passed in the merged tree. Nothing fixed.
- Cleanup checked: no worktree, no `trial43*` branch, no remote ref, copied `tools/gitleaks` and the `.env` link removed, local database still at migration 0027 with no leftover test rows.

## Honest result of this slice's own gate
`bash scripts/check.sh` on this branch: **exit 3** at the SQL step (`rls_customer_actor_test.sql`: "table idempotent_responses has row-level security but no actor-mode classification"). The cause is the environment: the shared local database is at migration 0027 while this branch, cut from `main`, knows migrations only to 0022 (the same as slices 36 and 40). Nothing in this branch touches code or SQL. The database was not reset. The merged trial tree (which has all the migrations) ran the SQL tests with exit 0.

## Rulings made while building
1. The package covers 40 to 42, not 37 to 42 as first said in chat, because 37 to 39 are in package 3 (approved in the design, question 3).
2. The trial resolved conflicts with the scripts of the earlier trials; they applied without new hand edits this time (the conflict shapes were the same).
3. Package 4 states for slice 41 that the question "is a repeat harmless on each money route" is answered for the examined routes only, with the limits stated, instead of saying it is settled.

## Limits
- Written by the author of all the code; no independent review; no verdict.
- The trial is one order, one date; trial commits skipped the commit-time secret scan hooks (the tree scan inside `check.sh` ran and found nothing).
- Some risk-area cases in the package are marked "not tested" on purpose; they are suggestions for the reviewer, not results.

## Not done
No edit to packages 2 or 3, the backlog, gate status or changelog, and no GitHub action on any pull request.

## Decisions that can force rework
The owner's: the open items in section 5 of the package (window, DB-enforced age rule, DR-21, nine unwrapped routes, blackout late-retry answer, ghost closures) and the merge order.
