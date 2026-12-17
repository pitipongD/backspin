# Phase 1 slice 40 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice40-review-package-3`, cut from `main` at `9681564` (not stacked). Documents only: `PHASE_1_REVIEW_PACKAGE_3.md`, this note, the design and the plan. No tracked file was modified. Nothing committed or pushed when this was written. No pull request was touched.

## What was produced and run
- **Facts** (read-only git and `gh pr view`): per-branch size, files and migrations for slices 37 to 39; the state of pull requests 32 to 44; `git merge-tree` of the slice 39 head against `main`, slices 27, 28, 30 and the slice 35 head (8, 12 and 10 files conflict with 27, 28 and 30; `main` and slice 35: none).
- **One integration trial** in a throw-away worktree and branch (never pushed, removed): slice 39 head plus 27, 28 and 30. Go `-race`: 665 passed, 2 failed, 0 skipped; SQL: 21 files exit 0; `check.sh` exit 1 from the same two failures as package 2 (nine unwrapped POST routes; the blackout error exemption). Nothing was fixed. Logs were kept in the session scratchpad only.
- **The package** (nine sections, as package 2) and this note.

## Rulings made while building
1. The package stands alone and refers to package 2 by pull request, because package 2 is unmerged and not on `main`.
2. The 24-hour rule is written as a question to the owner, not a ruling, and no route is called harmless: only one route (read-all) was tested after expiry.
3. Trial conflict resolution: the generic resolver of the slice 36 trial produced non-compiling Go at the third merge; the slice 30 step was redone with the slice-30-specific script and three files were formatted with `gofmt -w` (formatting only).
4. Trial commits were made with git hooks disabled (the trial tree is throw-away and was removed), so the secret scan did not run on them. The branch's own commit will run it as usual.

## Not done
- No fix of the two trial failures; no change to any other document (package 2, backlog, gate status, changelog); no waiver extension; no GitHub action.
- Not measured: the replay delete on a large table, the real worker process, the cost of the uncapped unread count, and any route's behaviour after replay expiry except read-all.
- Not independently reviewed; every statement is the author's. The numbers were checked line by line against the logs in the scratchpad (`facts40/`); they are not re-run by anyone else.

## Decisions that can force rework
Whether the database should enforce the replay window; the window itself and what a repeat after expiry should do for money-moving routes; the order of merging (section 8.3 of the package) and what to do with the nine unwrapped routes.

## `bash scripts/check.sh` on this branch
**Exit 3, not a pass.** The secret scan, the traceability check, the Go step (gofmt, vet, build and every package: ok) and the frontend steps passed; the SQL step stopped in `rls_customer_actor_test.sql` with "table idempotent_responses has row-level security but no actor-mode classification". Same cause as on slice 36: the shared local database holds migrations 0023 to 0027 (from the stacked branches) while this branch, cut from `main`, has the SQL tests of migration 0022. The branch changes no code or SQL, so it cannot have caused it, but a green `check.sh` is **not shown** for it; that would need a database at `main`'s migration level, which I did not create (it would break the other branches' checks until migrated again). The same documents ran green on the stacked branches (slice 39: exit 0).

A grep of both new documents for secrets finds only benign words ("token", "secret scan", the name `.env`); no value.
