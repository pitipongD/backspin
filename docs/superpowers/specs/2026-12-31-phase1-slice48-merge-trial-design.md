# Phase 1 slice 48 (Troops): a completed integration trial of the stack with slices 27, 28 and 30 (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice48-merge-trial`, cut from `main`, documents only. The owner chose "A, try the merge to the end" after review package 5 (slice 47, pull request 52) reported that its trial did not complete.

## Why
Package 5 measured conflicts but has no test result for a merged tree: keeping both sides of every conflict left eight Go files and the contract JSON broken. Every earlier package (2 to 4) had a result (Go: all pass except two named failures, SQL files pass). Without one, the owner cannot judge how much work the merge order costs or whether slices 44 to 46 interact badly with 27, 28 and 30.

## What a person gets
`docs/OPERATIONS/PHASE_1_MERGE_TRIAL_2.md`: one trial, done in a throw-away worktree, in one stated order: the slice 46 head, then slices 27, 28 and 30. For each merge: the conflicted files and, for each, how it was resolved and why (a resolution log), then the result of `gofmt -l`, `go build`, `go vet`, the full Go suite and the SQL tests on the merged tree, with failures named. Plus the handoff note. The resolved tree is **not** kept as a branch or pushed; the log is enough to repeat it.

## Goals and non-goals
- Goals: a merged-tree result with every resolution recorded; whether the two known failures (nine unwrapped POST routes; slice 28's error exemption against slice 29's mapping) still appear and whether any new one does; the effort the real merge will take.
- Non-goals and anti-goals: no change to any existing branch or pull request; no code, migration or contract change committed; no push of resolved code; no new fix for the failures (they are the owner's decisions 6 in package 5); no claim the merge is "safe".

## Constraints
- Throw-away worktree under the scratchpad, removed and verified gone; no stray branch. The trial reads the local database (migrations 0001 to 0028); SQL files that need the merged migration numbering are reported as they run.
- Resolutions are the smallest that keep both sides' intent (additive entries kept, duplicates dropped); where intent is unclear the resolution is flagged in the log rather than guessed silently.
- The slice 48 branch is cut from `main`; `scripts/check.sh` is expected to exit 3 there (database ahead of `main`); reported as it is.

## Approaches
- **A. Resolve by hand per merge, log each decision (chosen).** Slower, gives a trustworthy result and a reusable log.
- **B. Mechanical keep-both resolution.** Tried in package 5; leaves files that do not compile. Rejected.
- **C. Rebase the three standalone slices onto the chain instead of merging.** Changes history of existing branches. Rejected as outside scope.

## Left to the builder
The exact resolutions (recorded), the order of conflicting files, the wording of the document.

## Three points to approve
1. **Documents only, throw-away worktree, nothing pushed except this branch**; the resolved tree is not kept.
2. **Scope:** one order (slice 46 head, then 27, 28, 30) with a resolution log and a full result on the merged tree; no fixes for the known failures.
3. **Honest limits:** if a conflict cannot be resolved with confidence it is flagged and the result states what was assumed; self-review only.
