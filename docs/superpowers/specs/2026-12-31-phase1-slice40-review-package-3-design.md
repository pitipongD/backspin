# Phase 1 slice 40 (Troops): review package 3 for slices 37 to 39 (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice40-review-package-3`, cut from `main`. Documents only. Follows slice 36 (review package 2, pull request 41, not merged), which covered slices 27 to 35 (pull requests 32 to 40).

## Intent and why
Since package 2 three code slices were built and opened as stacked pull requests: **37** (unread count and read-all for player notifications, PR 42), **38** (expiry of stored replay answers, migration 0027, PR 43) and **39** (a test tying the worker's registered jobs to the seeded rows, PR 44). Slice 38 gives the worker role its first delete on a table of user data, and changes what a retried key means after 24 hours. Nobody but the author has read any of it, and package 2 does not mention it. A reviewer who picks up the chain should find one document that says what changed, how to try to break it, what was never measured and what is still undecided, without having to rebuild that from three handoffs.

## Findings so far (from git, not from running anything)
- 37, 38 and 39 are one stack on the slice 35 head: 12, 15 and 14 files changed, +431, +468 and +302 lines. Code outside docs: `notification_routes.go` and its tests (37); migration 0027, `internal/platform/replay`, `rls_idempotent_responses_test.sql` (38); `cmd/worker/jobs.go`, `jobs.Registry.Names` and tests (39); `openapi-v1.json` and `CHANGELOG.md` (37, 38, 39).
- The package 2 document lives only on the slice 36 branch (PR 41) and is unmerged; `main` has an earlier package only. Package 3 must therefore stand alone and refer to package 2 by its pull request, not assume it is there.
- Package 2 contains statements this chain has made wrong (for example that no cleanup of stored replay answers exists, that the worker has no access to `idempotent_responses`, that an unread count is not built). A section listing them is part of the job, as it was in package 2.

## Goals
- One new file `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_3.md` and a handoff `PHASE_1_SLICE_40_HANDOFF.md`, nothing else changed.
- The package states **measured facts**: per-branch size, files and migrations; pairwise conflict counts between the tip of the chain and the standalone slices 27, 28 and 30 (and `main`), by `git merge-tree`; the result of **one integration trial** (below); each number with the command that produced it.
- Risk areas with a way to try to break each, at least: migration 0027 (the worker's delete and column grant; can it read a body, update, or touch another table); the 24-hour rule (a keyed write retried after a day runs again: which routes would that hurt, for example a payment or slip write); read-all and the unread count (another player's rows, replay of the first answer, cost of an uncapped count); the registry test and what it does not pin.
- Open items collected from the three handoffs and the change records (24 hours provisional, notification retention waiting for DR-21, `run` calling the builder not pinned, no independent review, the stack not merged), questions for the reviewer, a proposed merge order for the owner that includes slices 37 to 39, and a list of statements in package 2 and earlier handoffs that are no longer true.

## Non-goals and anti-goals
- No verdict and no findings dressed as a review: the author wrote all of it, and the package says that first. It does not say "ready" or "safe".
- No edit to package 2, the backlog, the gate status, the changelog, the authorization matrix or any waiver, no waiver extension, no code, migration or contract change. Anti-goal: a document that quietly corrects an earlier one; the stale statements are listed, not rewritten.
- No GitHub action on any pull request (no retarget, comment, merge or close); the merge order is a proposal.
- Nothing from the trial is pushed.

## Constraints
- Branch from `main`, new files only; its pull request targets `main`. Stdlib and local tools only; no dependency. Numbers come from commands run in this slice and are checked against the logs before the document is finished. `bash scripts/check.sh` is run on the slice branch and its result stated whatever it is (on slice 36 it failed for a reason of the shared local database; here the database is at migration 0027, so a doc-only branch cut from `main` may fail the same way, and the document says so if it does).

## Approaches
- **A. A new standalone package 3 covering 37 to 39 plus a trial (recommended).** Matches package 2's shape, does not touch unmerged work, and the trial answers whether the new slices add conflicts or failures to the earlier integration picture. Trade-off: a throw-away worktree and some time.
- **B. Append a section to package 2 on the slice 36 branch.** One document. Trade-off: it edits an open pull request's content, and mixes two measurement dates.
- **C. A short note with no trial, only the facts and risk areas.** Cheapest. Trade-off: leaves the question "does the full set still merge and pass" unanswered, which is the first thing a reviewer will ask.

I recommend A.

## Design (approach A)
- Facts: `git diff --shortstat` per branch against its base; `git merge-tree` of the slice 39 head against slices 27, 28, 30 and the chain's earlier tip; migrations present per branch; the test count per branch from their handoffs, marked as quoted, not re-run, except where the trial runs them.
- **Trial:** a throw-away worktree and branch outside the repository tree, never pushed: start from the slice 39 head (it already contains the whole chain), merge slices 27, 28 and 30 in the same way as in slice 36, resolving conflicts mechanically and only by union of additions; do **not** fix behaviour. Run gofmt, build, vet, the full Go suite with `-race`, the SQL tests, and `scripts/check.sh`; report every failure by name (package 2 found two; slices 37 to 39 may add or remove some). Remove the worktree and the branch afterwards; confirm no remote ref and that the local database is unchanged.
- The file is organised as package 2 was (read this first; the stack; what to read first; risk areas; open items; questions; how to reproduce; merge facts, trial and proposed order; stale statements), shorter, with the numbers filled from the logs.

## Left to the builder
Exact section wording, which commands are shown in the reproduce section, the proposed order's details beyond "the chain first, then 27, 28 and 30 one at a time, the unwrapped routes decided before they merge".

## Questions for approval
1. May this slice branch from `main`, add only the package and handoff (no edit to package 2 or any shared file, no waiver extension), and target `main`?
2. May I run a throw-away local integration trial (slice 39 head plus 27, 28 and 30, never pushed, removed afterwards, conflicts resolved mechanically, no behaviour fixed) and report whatever it shows?
3. Do you agree the package states facts, risk areas, open items and a proposed order only, with no verdict and no GitHub action on any pull request?
