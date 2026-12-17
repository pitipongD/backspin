# Phase 1 slice 53 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice53-merge-plan`, cut from `main` (`9681564`); documents only. Its pull request targets `main`. No change record: no code, migration, grant or contract change. Design and plan under `docs/superpowers/`.

## What was built
`docs/OPERATIONS/PHASE_1_MERGE_PLAN.md`: facts about the stack and the repository's merge settings, a table of simulated merges, three options (X one merge of pull request 56; Z per-slice; Y 27/28/30 separately, not recommended) with commands, checks, undo and rules, the list of what is open before merging, and a recommendation labelled as mine (option X).

## Verified by actual runs (read-only only)
- Slice 51 head contains all 19 other code heads (`git merge-base --is-ancestor`, 19 of 19).
- `git merge-tree --write-tree` simulations: option X clean; option Z 17 of 17 merges clean with a final tree identical to the slice 51 head tree; 27, 28, 30 clean onto `main` and conflicting in 10, 13, 11 files onto the merged chain; of the eight documents-only pull requests only #31 conflicts after X (`CHANGELOG.md`, `PHASE_1_BACKLOG.md`).
- All refs were compared before and after the simulations and are identical; no worktree was added; GitHub reports 54, 55, 56 as mergeable and clean.

## What was NOT done
No command of the plan was executed: nothing merged, retargeted, closed, commented or pushed (other than this documents branch when asked). Simulated clean merges are not test runs. The expectation that each intermediate `main` of option Z equals the slice's head tree, and GitHub's handling of a deleted base branch, are stated as expectations. The forecast after a first conflict is not reported because it builds on an unresolved tree.

## Correction after execution
The plan first said GitHub does not close pull requests whose commits reach `main` by another route. When option X was executed, those with base `main` (32 to 35) were marked merged by GitHub; the stacked ones stayed open and were closed by hand. The plan and an Outcome section now say so.

## Gate
`scripts/check.sh` on this documents-only branch (cut from `main`) ran and **exited 3** at the SQL step ("table idempotent_responses has row-level security but no actor-mode classification"), the same environment mismatch as slices 47, 48 and 52; the database was not reset. The diff against `main` has no file outside `docs/`.

## Decisions that can force rework
The choice of option is the owner's. The open owner decisions of review package 5 and the blank approver names in the change records are listed in the document and are not decided here.
