# Phase 1 slice 36 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice36-review-package`, cut from `main` at `9681564` (not from the slice 35 branch). Documents only: no code, migration, contract or shared-file change, and no waiver extension. Design: `docs/superpowers/specs/2026-12-31-phase1-slice36-review-package-2-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice36-review-package-2.md`. Nothing committed or pushed when this was written.

## What was produced
- `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_2.md`: the real shape of slices 27 to 35 (four standalone branches and a chain of six), conflicts measured for all 36 pairs, one integration trial, risk areas with ways to try to break them, open items from the nine handoffs, questions for the reviewer, how to reproduce each number, a proposed merge order, and statements in the first package that have become wrong. It gives no findings or verdict.
- This note.

## What was run (2026-12-31)
- `gh pr list --state all` (read only); `git rev-list`, `git diff --shortstat`, `git diff --name-only` for each of the nine branches; `git merge-tree --write-tree --name-only` for all 36 pairs, each branch against `main`, and (trial) each merge step; `git merge-base --is-ancestor` for the heads of pull requests 11 to 26 against `main`; `git show <branch>:<handoff>` for the nine handoffs.
- **Integration trial:** a throw-away worktree and local branch from `main`; the slice 35 head, then slices 27, 28 and 30 merged one after another with conflicts resolved by combining both sides (three-way JSON merge for the contract). Result: build and `go vet` clean; Go suite 649 passed, 2 failed, 0 skipped (651 ran); 21 SQL files exit 0; `scripts/check.sh` exit 1 because of the same two failures. The worktree and branch were then removed; `git worktree list` and `git branch` show nothing left, no remote ref was created, and the local database still holds migrations 0001 to 0026. For the trial's `check.sh` the ignored `.env` was linked into the worktree by a symlink (contents not read or printed) and the ignored `gitleaks` binary was copied in so the commit hook could run; both vanished with the worktree.
- The two failures (details in section 8.2 of the package): nine routes of slices 27, 28 and 30 are not wrapped for replay (a rule of slice 33), and slice 28's list of exempted `occupancy` errors contradicts slice 29's mapping of them. Neither was fixed in the trial beyond the mechanical resolution, because each is a behaviour decision.
- `bash scripts/check.sh` on this branch: **exit 3, not a pass.** The secret scan, the traceability check, the Go step (gofmt, vet, build and every package: ok) and the frontend steps passed; the SQL step stopped in `rls_customer_actor_test.sql` with "table idempotent_responses has row-level security but no actor-mode classification". The cause is the shared local database, which already holds migrations 0023 to 0026 (from the slice 29 to 35 branches) while this branch, cut from `main`, has the SQL tests of migration 0022; the SQL completeness test therefore sees a table it does not know. This branch changes no code or SQL, so it cannot have caused the failure, but I have **not** shown a green `check.sh` for it: that needs a database at the migration level of `main` (undoing four migrations locally, which would break the checks of the other branches until they are migrated again), which I did not do without asking.

## Rulings made while building
1. Where two edits rewrote the same status line in `AUTHORIZATION_MATRIX.md` in the trial, the chain's line was kept and the other's wording dropped; this only affects the throw-away tree.
2. In the trial, `contract_test.go` took slice 28's exemption list over slice 30's older copy (three-way logic: slice 30 only carried the old base text). That choice is what makes failure 2 visible; the opposite choice would hide the three `occupancy` entries but keep slice 30's text for lines slice 27 and 28 remove.
3. The package says "about 22" tests for slice 28 because its handoff gives 22 before the last fix and does not give a count after it.

## Not done, not verified
- **Not done:** no independent review (the author wrote the package and all the code); only one merge order was run in the trial, so "fewest conflicts" is not established (the pairwise counts are in the package); the trial used the shared local database, not a fresh one; no pull request, branch or ticket was touched.
- **Not verified:** that the tests of the combined tree would still pass after the owner wraps the nine routes or drops the exemption lines (not tried); anything about deployment, load or several processes.
- **For the owner:** the order in section 8.3 is a proposal. The two failures need a decision before slices 27, 28 and 30 can merge behind slice 33; pull requests 11 to 26 appear open although their code is in `main`.

## Decisions that can force rework
Whether routes of slices 27, 28 and 30 should replay stored answers or be exempt (and for which reason); which of slice 28's and slice 29's statements about blackout errors is the one to keep.
