# Phase 1 slice 53: a step-by-step plan for merging the stack into main (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice53-merge-plan`, cut from `main` (`9681564`). Documents only. **Nothing is merged, retargeted, closed or pushed by this slice other than its own documents branch.**

## Intent
The owner has to decide how the 28 open pull requests reach `main`. The decision needs facts in one place: the options, the exact steps and commands of each, what to check after each step, and how to undo it. This slice writes that plan; the owner decides and (or tells me to) execute it later.

## Facts checked
- Every branch of the stack was cut from the same `main` head (`9681564`); `main` has not moved. `main` is not protected, has no required checks (no CI), allows merge commits, squash and rebase, and does **not** delete head branches on merge, so a pull request whose base is another branch is not retargeted automatically.
- The chain (slices 29, 31, 32, 33, 34, 35, 37, 38, 39, 41, 42, 44, 45, 46) is 14 stacked pull requests; slices 27, 28 and 30 are three separate pull requests on `main`; pull requests 54 to 56 (slices 49, 50, 51) are an integration candidate that already contains the chain, the three separate slices (merged, conflicts resolved) and three follow-up slices.
- The head of slice 51 is `main` plus 23 commits (3 merge commits), 180 files, 6 migration files (0023 to 0028).
- Merge trial 2 (slice 48) and slice 49 recorded the conflicts of merging 27, 28 and 30 onto the chain; slice 52 recorded that every branch is green on its own.

## Goals
A document `docs/OPERATIONS/PHASE_1_MERGE_PLAN.md` with:
1. **The options**, each with its steps, commands (`gh` and `git`), checks after each step, undo, effort and what it loses:
   - **X, one merge:** retarget pull request 56 to `main` and merge it with a merge commit; the other open stack pull requests are then already contained in `main` (close them as was done for 11 to 26).
   - **Y, sequential:** merge the 14 chain pull requests bottom-up (retargeting each next one to `main` first), then bring in 27, 28 and 30 by updating each branch from `main`, resolving the known conflicts, and merging; then the three follow-up slices would need to be redone as new branches because 54 to 56 contain merges.
   - **Z, hybrid:** merge the chain up to a chosen slice, then X from there. Written only if it adds something X and Y do not.
2. **A read-only conflict forecast** for Y, made with `git merge-tree` (no working tree or branch touched): which sequential merges conflict and in how many files.
3. **Checks and undo:** after each merge run the Go suite, the SQL tests and `scripts/check.sh` on the new `main` locally; undo is `git revert -m 1` of the merge commit on a new branch, never a force push.
4. **A pre-flight list** of what should be settled before merging (owner decisions of review package 5 that change code, change-record approver names and end dates, CI), and what can wait.
5. A recommendation with its reason, labelled as mine, not a decision.

## Non-goals
No merge, retarget, close or comment on any pull request; no branch pushed except this documents branch; no change to code, migrations or contracts; no CI is set up; the owner decisions are not made.

## Approaches
- **A (chosen): document the options with commands and a read-only conflict forecast.** The owner can pick and either run it or tell me to.
- **B: just recommend one option in a paragraph.** Cheaper, but the commands and undo steps are the part that makes it safe to execute.
- **C: execute the merges now.** Outward-facing and hard to reverse; not asked for and not approved.

## Honest limits
The commands are written but not run (the forecast with `git merge-tree` is the only thing run, and it changes nothing). GitHub behaviour such as how it marks pull requests whose commits reach `main` by another route is stated as expected, not as verified, unless I can read it from existing closed pull requests. Self-review only.

## Approval points
1. Documents only: options X, Y (and Z only if it adds something) with commands, checks and undo; nothing is merged, retargeted, closed or pushed except this documents branch.
2. Read-only forecast: `git merge-tree` dry runs for option Y are allowed; no branch or working tree is changed by them.
3. Delivery: documents branch from `main`, pull request base `main`; one commit only when you ask; my recommendation is labelled as a recommendation and the choice stays yours.
