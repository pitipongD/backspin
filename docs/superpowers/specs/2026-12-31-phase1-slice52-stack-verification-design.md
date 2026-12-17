# Phase 1 slice 52: verification of every code branch of the stack by running it (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice52-stack-verification`, cut from `main` (`9681564`). Documents only, like slices 36, 40, 43, 47 and 48.

## Intent
The repository has no continuous integration (no `.github/workflows`). Every "tests passed" number in the stack comes from runs I made on my own machine while building each slice. Before the owner decides the merge order, there should be one record, made in one sitting, of what each code branch actually does when its Go and SQL checks are run.

## Scope
The 20 code-bearing pull request heads: slices 27, 28, 29, 30, 31, 32, 33, 34, 35, 37, 38, 39, 41, 42, 44, 45, 46, 49, 50, 51 (PRs 32 to 40, 42 to 44, 46, 47, 49 to 51, 54 to 56). The five review-package and trial pull requests (41, 45, 48, 52, 53) and the two older documents pull requests (30, 31) carry documents only and are checked only by `git diff --name-only` against their base.

## What is run, per branch, one at a time
In a throw-away worktree of the branch head (detached, removed afterwards): `gofmt -l`, `go vet ./...`, `go build ./...`, `go test -race -p 1 -count=1 -v ./...` (the Go part of `scripts/check.sh`), and `bash scripts/db.sh test` (the SQL tests) against the shared local database, which is at migrations 0001 to 0028. Counts of passed, failed and skipped tests are taken from the verbose output; failures are named. The worktree gets a copy of `.env` (never printed) and is removed afterwards.

## Not run
The frontend steps of `check.sh` (typecheck, build, dependency audit) need `node_modules` and network and are not part of these branches' changes; `scripts/check.sh` as a whole is not run per branch. No database reset: branches cut from `main` (migrations to 0022) are expected to end the SQL step with exit 3 ("table idempotent_responses has row-level security but no actor-mode classification") because the local database is ahead of them; that is an environment mismatch and will be reported as such, not as a code failure.

## Goals
A document `docs/OPERATIONS/PHASE_1_STACK_VERIFICATION.md` with one table (branch, PR, base, migrations, Go passed / failed / skipped, SQL result, failing tests named) and a short reading of it (which branches are green on their own, which are red and why, what differs from the numbers claimed earlier), plus the handoff.

## Non-goals
No code, migration, contract or test change on any branch; no fix for a failure found (it is reported); no push to any branch other than this documents branch; no change to any pull request; the resolved results are not a substitute for independent review or CI.

## Approaches
- **A (chosen): one worktree per branch, run sequentially, one DB-using run at a time.** Slow (about 20 to 40 minutes in the background) but accurate and safe for the shared database.
- **B: run only the tip of each chain.** Faster but hides which slice in a chain broke, and the chains are the thing being judged.
- **C: set up GitHub Actions.** The right long-term answer, but it is a new external service and a pipeline decision (DR-52) that needs the owner's approval first.

## Honest limits
Self-run by the author of the code, not independent; one machine, one database state, one day; flaky tests would show as one-off failures (a failing branch is rerun once and both results are recorded). A green branch here says nothing about merge conflicts between branches (that is slices 48 and 49).

## Approval points
1. Documents only: the 20 code branches are run and their results recorded; failures are reported, never fixed, and no branch or pull request is changed.
2. Method: sequential throw-away worktrees, `go test -race` plus the SQL tests per branch, frontend steps and whole-`check.sh` left out and said so; SQL exit 3 on `main`-based branches reported as an environment mismatch; no database reset.
3. Delivery: documents branch cut from `main`, pull request base `main`; one commit only when you ask.
