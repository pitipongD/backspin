# Phase 1 slice 47 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice47-review-package-5`, cut from `main` at `9681564`; documents only. Design and plan under `docs/superpowers/`. No change record: no code, migration, grant or contract change.

## What was built
`docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_5.md`: a map of slices 44 to 46 (pull requests 49 to 51) for an independent reviewer, with **one page of twelve owner decisions** (section 2), risk areas and ways to try to break each (slice 44 first), conflicts measured against slices 27, 28 and 30 (10, 13 and 11 files), a proposed merge order (a proposal only), and statements in older documents that are now wrong.

## Verified by actual runs
- Open pull requests listed with `gh pr list` (35 open); per-branch sizes with `git diff --shortstat`; conflicts with `git merge-tree --write-tree --name-only`; migrations with `git ls-tree`; 661 tests at the slice 46 head from that slice's own full run.
- `git worktree list` after the trial: only this checkout; the trial directory is gone; no stray branch.

## What was NOT done
- **The integration trial did not complete.** Merging the chain tip with slices 27, 28 and 30 conflicted in 10, 12 and 12 files (counted in the worktree; `merge-tree` counts 10, 13 and 11 pairwise from the tip), and keeping both sides left eight Go files and the contract JSON broken. I did not resolve them by hand. The package says so in sections 1 and 7.2. There is therefore no test result for a merged tree.
- `bash scripts/check.sh` was not expected to pass on this branch (cut from `main`, which knows migrations only to 0022, while the local database is at 0028); it ran and **exited 3** at the SQL step ("table idempotent_responses has row-level security but no actor-mode classification": the local database holds migrations the branch lacks). This is an environment mismatch for a documents-only branch, reported as it is; the database was not reset. The diff against `main` is four documents only (197 insertions, no file outside `docs/`).
- No pull request was merged, closed, retargeted or commented on; no branch other than this one was pushed.
- Self-review only; the decisions page is a list of questions, not decisions.

## Decisions that can force rework
All twelve on the package's decision page; the first three (production owner role, how to identify a person to add, approval of new organizations) change what slices 44 and later can do.
