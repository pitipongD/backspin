# Phase 1 slice 36 (Troops): review package for slices 27 to 35 (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice36-review-package`, cut from `main` (not from the slice 35 branch). Documents only: no code, no migration, no contract change. Follows `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md` (slices 9 to 25, merged to `main` by pull request 29). Requirements touched: none; this is the independent-review preparation CLAUDE.md asks for ("provide a handoff note suitable for Codex review").

## Intent and why
Nine slices (27 to 35, pull requests 32 to 40) have been built since the last review package, and no person or model other than their author has read any of them. They are not one stack: slices 27, 28 and 30 each hang from `main`; slices 29, 31, 32, 33, 34 and 35 form a chain (29, 31, 32, 33, 34, 35). The pull request list, the handoffs and the gate files each describe part of this. A reviewer starting today would have to rebuild the picture, and an owner deciding the merge order has no measured facts about which branches collide. The goal is one document that gives the reviewer a map and the owner the measured merge facts, before the number of open branches grows again.

## Findings from the repository
- `main` already contains the first package (`PHASE_1_REVIEW_PACKAGE.md`, slices 9 to 25), so its section 8 ("proposed merge plan") and its counts (494 tests, 18 SQL files) describe a state that has since moved. The old pull requests 11 to 26 still appear as open with chained bases; whether that is stale or real is something the build must check, not assume.
- Open pull requests for this range: 32 (slice 27, base `main`), 33 (28, `main`), 34 (29, `main`), 35 (30, `main`), 36 (31, base slice 29), 37 (32, base 31), 38 (33, base 32), 39 (34, base 33), 40 (35, base 34). Pull requests 30 and 31 are documentation branches and are out of scope.
- Migrations in the range: 0023 (blackout lift, slice 29), 0024 (notifications, 32), 0025 (idempotent responses, 33), 0026 (notification kind, 35). Slices 27, 28 and 30 add none, so there is no numbering collision to resolve.
- A trial with `git merge-tree` (no branch changed) shows that slices 27, 28 and 30 each **conflict with the slice 35 head** in shared files: `backend/internal/platform/httpapi/staff_routes.go`, `backend/internal/audit/actions.go`, `backend/internal/payment/audit_integration_test.go`, `contracts/openapi/openapi-v1.json`, `CHANGELOG.md`, and (varying by slice) `resolve.go`, `domain_errors.go`, `contract_test.go`, `domain_errors_integration_test.go` and several documents. Whichever side merges second has to rebase. The pairwise conflicts among 27, 28 and 30 were not measured yet (my first attempt at the command was wrong).
- The handoffs for slices 27, 28 and 30 live only on their own branches (readable with `git show <branch>:<path>`); those for 29 and 31 to 35 are on the chain.
- Facts the handoffs already record and a reviewer should be able to find in one place: the venue filter is the only thing separating venues of one organization on the staff queue routes (row level security is per organization); the player routes depend on the customer role's column grants and on actor-mode restrictive policies; replayed responses (slice 33) are stored per user and key with a request hash and an advisory lock; several negative controls did not fail any test (slices 32, 34, 35 list them).

## Goals
- A new file `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_2.md` (slices 27 to 35), in the shape of the first package: what it is and is not, the real shape of the stack, what to read first, risk areas with ways to try to break each using tests that exist, open items collected from the nine handoffs, questions for the reviewer, how to reproduce every number, and a proposed merge order.
- **Measured merge facts**: for each branch, its commits and files against `main`, its migrations, the conflicts with every other branch in the range (all pairs, by `git merge-tree`, listed by file), and a merge order that keeps the number of conflicted files lowest, with the rebase each step needs.
- **One measured integration result**: the whole range merged into one throw-away local tree, the full Go suite and `scripts/check.sh` run on it, with the outcome reported as it is (including failure).
- A short list of statements in the first package and the gate files that have become wrong (counts, "none merged", the last waiver extension), reported to the owner but not edited in place.
- A handoff note for this slice (`docs/OPERATIONS/PHASE_1_SLICE_36_HANDOFF.md`).

## Non-goals and anti-goals
- No findings, no verdict. The package says that the author wrote all the code and that it gives no assurance (the same sentence as the first package); a finding is the reviewer's output.
- No GitHub action: I will not retarget, rebase, merge, push to, comment on or close any pull request or branch of the range. The merge order is a proposal for the owner.
- No edit to shared files (`CHANGELOG.md`, backlog, gate status, authorization matrix, the waiver and its extensions): the branches in flight already conflict there, and a new edit would add one more conflict. No waiver extension is written because no code changes.
- Anti-goal: a package that reads as reassurance. Every number has the command that produced it; anything not run is listed as not run.

## Approaches
- **A. One new package file, branch from `main`, new files only (recommended).** Merges at once and cannot conflict with the nine branches; the handoffs on branches 27, 28 and 30 are read with `git show`. Trade-off: it lives on `main` while describing unmerged branches (the first package did the same), and I cannot also tick the backlog and gate rows for this slice.
- **B. Stack the package on the slice 35 branch.** The handoffs 29 and 31 to 35 are in the tree. Trade-off: it is a tenth item in a chain nobody has merged, it cannot merge before nine others, and slices 27, 28 and 30 are still read by `git show`.
- **C. Edit the first package in place.** One document. Trade-off: rewrites a document already merged and referred to by the gate files; its facts were true for its date, and a reviewer comparing the two loses the history.

I recommend A.

## Design (approach A)
- Build order: gather facts by command (branch list, per-branch counts and files, migrations, all-pairs `git merge-tree`, handoff "not built" sections), then the integration trial, then write.
- **Integration trial:** a separate git worktree under the scratchpad directory on a local branch that is never pushed, created from `main`, merging the nine heads one at a time in the proposed order; conflicts are resolved mechanically and each resolution is written into the package (file, what each side added) so the reviewer can repeat it. The Go suite and `scripts/check.sh` run there against the local test database (the migration set of the union is 0023 to 0026, the same as the database already holds). The worktree and branch are removed afterwards.
- Sections: 1 read this first; 2 the real stack (a table: slice, pull request, base, files, migrations, tests added); 3 what to read first; 4 risk areas (migrations 0023 to 0026 and their policies and grants; idempotent replay; outbox consumers and the notification allow-list; staff queues and the venue filter; player reads through the customer role; venue, court, price and policy setup routes and their guards) each with "how to try to break it" naming existing tests and the controls the handoffs list; 5 open items from handoffs 27 to 35, with the unpinned controls named; 6 questions for the reviewer; 7 how to reproduce every number; 8 the conflict matrix and proposed merge order; 9 statements that have become wrong.
- The handoff note records that nothing was run against any real deployment, which commands were run, what the integration trial returned, and what I could not do (no independent review).

## Constraints
- Documents only; stdlib and tooling already in the repository; no dependency, migration or contract change. Local git operations limited to a new branch for this slice and the throw-away worktree and branch for the trial; nothing pushed except the slice branch when the owner says so.
- Never claim a test passed unless it was run and its output read; `scripts/check.sh` must still pass on this branch (it checks documents).

## Left to the builder
Exact wording and table layout, which risk areas get the most space, the resolution of each merge conflict in the trial (and the order if a different one gives fewer conflicts), and whether the old pull requests 11 to 26 turn out to be stale.

## Questions for approval
1. May this branch stay cut from `main`, with new files only (the package and the handoff), no edit to any shared file and no waiver extension, and its pull request target `main`?
2. May I create a throw-away local worktree and branch (never pushed, removed afterwards) that merges the nine heads of slices 27 to 35, resolve its conflicts mechanically, and run the full Go suite and `scripts/check.sh` there against the local test database, reporting the result whatever it is?
3. Is the boundary right: the package states measured facts, risk areas, open items and a proposed merge order for the owner, gives no findings or verdict, and I take no GitHub action on any pull request in the range?
