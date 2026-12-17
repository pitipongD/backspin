# Phase 1 merge plan: how the stack can reach `main`

**Status:** Draft, with an Outcome section added after option X was executed, 2026-12-31, branch `phase1-slice53-merge-plan`, cut from `main` (`9681564`). Documents only. **Nothing in this document has been executed.** The commands are written, not run; the only things run were read-only simulations (`git merge-tree --write-tree`, which writes objects but no ref and no working tree; refs were compared before and after and are identical). The choice between the options is the owner's.

## Facts (checked)
- `main` is at `9681564` and has not moved; every branch of the stack was cut from it. `main` is **not protected**, has **no required checks** (the repository has no CI), allows merge commits, squash and rebase, and **does not delete head branches on merge**.
- 28 pull requests are open on the day of writing (the newest is #57, slice 52). Pull requests 54, 55 and 56 (slices 49, 50, 51) are stacked (54 on the slice 46 branch, 55 on 54, 56 on 55) and GitHub reports each as mergeable and clean.
- **The head of slice 51 contains the head of every other code branch**: 19 of 19 checked with `git merge-base --is-ancestor`. That is slices 27 to 46 (pull requests 32 to 40, 42 to 44, 46, 47, 49 to 51) and slices 49 and 50 (pull requests 54 and 55). So merging pull request 56 brings in all of them.
- It is `main` plus 23 commits (3 of them merge commits), 180 files, six migrations (0023 to 0028, in this order: `0023_court_blackout_lift`, `0024_notifications`, `0025_idempotent_responses`, `0026_notification_slip_rejected`, `0027_idempotent_responses_expiry`, `0028_create_organization`).
- Slice 52 (pull request #57) ran every code branch: Go tests green on all 20 (counts equal to the counts claimed), SQL tests green on the ten at migration 0027 or 0028.
- What GitHub does with pull requests whose commits reach `main` by another route (observed when option X was executed, see "Outcome"): a pull request whose base is `main` (32 to 35) was marked merged by GitHub itself once its commits were in `main`; a pull request stacked on another branch (36 and later) stayed open and had to be closed by hand. Pull requests 11 to 26 had also stayed open and were closed by hand.

## Simulated results (read-only, `git merge-tree`)

| Sequence | Result |
|---|---|
| **X.** `main` <- slice 51 head | clean |
| **Z.** the 14 chain heads bottom-up (29, 31, 32, 33, 34, 35, 37, 38, 39, 41, 42, 44, 45, 46), then 49, 50, 51 | all 17 merges clean; **the final tree is identical to the tree of the slice 51 head** (same tree id `0738b0d2…`) |
| 27, 28, 30 each onto plain `main` | clean (each is an independent pull request on `main`) |
| 27, 28, 30 each onto the merged chain (slice 46 head) | **conflicts in 10, 13 and 11 files** (the same kind of conflict trial 2 and slice 49 resolved: `audit/actions.go`, `contract_test.go`, `payment/audit_integration_test.go`, `domain_errors.go`, `staff_routes.go`, the OpenAPI file, the change record, `PHASE_1_GATE_STATUS.md`, `AUTHORIZATION_MATRIX.md`, `CHANGELOG.md`, and for 28 also `resolve.go`, `domain_errors_integration_test.go` and `PHASE_1_BACKLOG.md`) |
| 27 first, then 28 onto it | 28 conflicts in 7 files (`domain_errors.go`, `staff_routes.go`, the OpenAPI file, the change record, `CHANGELOG.md` and others) |
| documents-only pull requests onto `main` after X | #30, #41, #45, #48, #52, #53, #57 clean; **#31 conflicts in `CHANGELOG.md` and `PHASE_1_BACKLOG.md`** |

Read this correctly: a clean simulated merge is **not** a green test run. Rows after the first conflict in a sequence are not listed because they build on an unresolved tree; only the first conflict of each sequence, or a conflict against the clean chain tip, is reliable.

## Options

### X. One merge: pull request 56 into `main` (my recommendation, see below)
Same final tree as merging every pull request one by one (proved by the simulation), history keeps all 23 commits because a merge commit, not a squash, is used.

1. `gh pr edit 56 --base main` (its diff then shows 23 commits and 180 files).
2. `gh pr merge 56 --merge` (never `--squash` or `--rebase`, never `--delete-branch`).
3. On the owner's machine: `git fetch origin && git switch main && git merge --ff-only origin/main`.
4. Checks on the new `main`, in `backend/` and at the repository root: `go test -race -p 1 -count=1 ./...` (expect 744 passed, 0 failed), `bash scripts/db.sh migrate` (migrations 0023 to 0028 apply in order on a database at 0022; the local database is already at 0028), `bash scripts/db.sh test` (expect exit 0), `bash scripts/check.sh` (expect exit 0).
5. Check which of the 19 contained pull requests (32 to 40, 42 to 44, 46, 47, 49 to 51, 54, 55) GitHub has already marked merged (those whose base is `main`: 32 to 35); close the rest with a comment such as "already contained in main through PR 56", as was done for 11 to 26. Keep branches.
6. Handle the documents-only pull requests separately: merge #30, #41, #45, #48, #52, #53, #57 as they are; update #31 by hand (two files).

**Effort:** one merge, one check cycle (my estimate: the checks take minutes; the owner's review of a 180-file diff is the long part). **What it loses:** the per-slice pull request audit trail (each slice reviewed in its own pull request before merging). **Undo:** see below.

### Z. Per-slice: chain bottom-up, then 49, 50, 51
Same final tree; keeps one reviewed merge per slice.

For each of the 17 pull requests in order (PRs 34, 36, 37, 38, 39, 40, 42, 43, 44, 46, 47, 49, 50, 51, then 54, 55, 56):
1. `gh pr edit <N> --base main` (the previous pull request's commits are already in `main`, so the diff shows only its own commits).
2. `gh pr merge <N> --merge`.
3. `git fetch origin && git switch main && git merge --ff-only origin/main`, then the checks of option X step 4. After each merge the Go count should equal the count in `PHASE_1_STACK_VERIFICATION.md` for that slice (509, 527, 546, 556, 567, 580, 587, 593, 596, 612, 621, 634, 646, 661, 736, 738, 744). **Expectation, not verified:** the tree after each merge should equal that slice's head tree.
4. SQL tests: the local database is at 0028 and the first ten steps would end with the environment mismatch recorded in slice 52 (exit 3). To check them for real, use a database built at that level; not done here.
5. After the last step, check 32, 33 and 35 (slices 27, 28, 30): their base is `main` and their commits are in `main` through 54, so GitHub is expected to mark them merged itself (observed in option X for 32 to 35); close any that stay open. Then run the documents steps of option X (step 6).

**Effort:** 17 merges and 17 check cycles (my estimate: the Go suite alone took about 2 minutes per branch in slice 52). **What it gains:** every intermediate `main` is checked and has its own review record. **What it costs:** time, and 17 chances to mis-order a step; a retarget forgotten before a merge makes that pull request's diff and conflicts include the previous slice's commits.

### Y. Slices 27, 28, 30 on their own (not recommended)
Merging 32, 33 and 35 onto `main` first is clean, but the chain then conflicts with them on every step or they conflict with the chain (10, 13 and 11 files above). The conflict resolution was already done once, in the merge commits of slice 49. Choosing Y means doing that work again by hand and gives the same end result as Z, so it is listed only to explain why Z starts with the chain.

## Rules for any option
- **Merge commits only.** A squash of a stacked pull request leaves the next branch containing the original commits, so its diff and conflicts multiply.
- **Retarget before merge** (`gh pr edit <N> --base main`). Head branches are not deleted on merge, so GitHub does not retarget the next pull request by itself. Do not delete head branches until every stacked pull request has been retargeted (GitHub's handling of an open pull request whose base is deleted was not tested; treat it as closing it).
- **No force push.** `main` is not protected, so GitHub would allow one; do not use it.
- **Migrations arrive in order** 0023 to 0028; a real database must be migrated in order. Never edit a migration that has been applied.
- **Undo:** a merged pull request is undone with a new branch and `git revert -m 1 <merge commit>`, reviewed as an ordinary pull request. Reverting a merge means a later re-merge of the same branch brings back nothing until that revert itself is reverted. For X that undoes everything at once; undoing one slice means reverting its individual commits.

## Before merging: what is open
Merging does not need these settled to be technically possible; the owner decides which ones should be settled first.
- **No CI.** Every "passed" in this repository is a local run by the author. Setting up an automated check (DR-52) is a new external service and needs the owner's approval. If wanted before the first merge, it changes the order of work, not this plan.
- **Change records:** approver names and end dates are blank in the records of the stack (open item since the earlier packages).
- **Owner decisions of review package 5** that would change code if answered differently: the production owner role for the definer functions (ADR-015), how a person to add is identified, platform approval of organizations (DR-23), the caps 5 / 100 / 200, the email in the member list, the 24-hour replay window, notification retention (DR-21), blackout late-retry and ghost closures, and independent review of slice 44. 11 of the 12 are open. Answering later means new slices on top of `main`, not a different merge.
- **#30 and #31** carry documents that `main` does not have: #30 also edits `README.md` and deletes `mobile/README.md`; #31 conflicts with X in two files.
- **No independent review** of the stack exists yet.

## Recommendation (mine, not a decision)
**Option X**, with the checks of step 4 run on the merged `main` and the 19 contained pull requests closed afterwards. Reason: the final tree is identical to Z (proved by simulation), history keeps every commit individually either way, and slice 52 already showed each branch green on its own, so Z's 17 intermediate check cycles would mostly repeat that. Z is better only if someone will actually review each slice's pull request one by one. **Cost if wrong:** a single large merge is harder to review and a bad finding in one slice means reverting individual commits rather than one small merge; the one-merge undo (`git revert -m 1`) is simple but removes everything.

## Outcome: option X was executed
Done at the owner's explicit instruction (not part of this slice's documents-only scope; recorded here so the plan and what happened are in one place).
- Before: `main` still `9681564`, PR 56 mergeable and clean, simulation clean.
- PR 56 retargeted to `main` and merged with a merge commit: `8d11cd3`. The tree of `main` equals the tree of the slice 51 head (`0738b0d2…`), as the simulation predicted.
- Checks on the new `main` in a throw-away worktree (removed): `scripts/check.sh` exit 0 ("all local checks passed": secret scan, traceability, migrate, Go, frontend typecheck, build and audit, SQL RLS tests) and Go `-race -p 1`: 744 passed, 0 failed, 0 skipped. The first `check.sh` attempt stopped because the worktree lacked the git-ignored `gitleaks` binary and `node_modules`; they were supplied and the whole script was rerun.
- Contained pull requests: 32, 33, 34, 35 were marked merged by GitHub itself (base `main`); 36 to 40, 42 to 44, 46, 47, 49 to 51, 54 and 55 were closed by hand with a comment; branches kept.
- Still open after it: 30, 31, 41, 45, 48, 52, 53, 57, 58. #31 is expected to conflict with the new `main` in `CHANGELOG.md` and `PHASE_1_BACKLOG.md` (simulation, not yet tried).
- Undo, if wanted: a new branch with `git revert -m 1 8d11cd3`, reviewed as an ordinary pull request; it removes the whole stack at once.
