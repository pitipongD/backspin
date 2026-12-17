# Phase 1 slice 43 (Troops): review package 4 for slices 40 to 42 — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One document that lets a reviewer pick up slices 40 to 42 (pull requests 45 to 47) and the whole open stack, with measured facts, an integration trial, risk areas, one list of open items and a proposed merge order, and no verdict.

**Architecture:** Documents only, on a branch cut from `main`: `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_4.md` and `PHASE_1_SLICE_43_HANDOFF.md`, plus the design and this plan. Facts come from git and from one throw-away local integration trial; raw output stays in the session scratchpad (`facts43/`), never committed.

**Tech Stack:** git, bash, the project's own check scripts; no dependency.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice43-review-package-4-design.md` (approved: branch from `main`, new files only, no edit to package 2 or 3 or shared files, no waiver extension, PR targets `main`; a throw-away trial of the slice 42 head plus slices 27, 28 and 30, never pushed, removed afterwards, conflicts resolved mechanically, no behaviour fixed; facts, risk areas, open items and a proposed order only, no verdict, no GitHub action on any pull request; scope is slices 40 to 42, package 3 covers 37 to 39).

## Global Constraints
- Only the two new OPERATIONS files (plus design and plan) are added; no tracked file is modified.
- Every number comes from a command run in this slice and is checked against `facts43/` before the document is finished; anything quoted from a handoff is marked "quoted, not re-run".
- No push of the trial, no action on any pull request, no `.env` contents printed or committed. The trial worktree, its branch and copied ignored files (`tools/gitleaks`, `.env` link) are removed and the removal checked (`git worktree list`, `git branch`, `git ls-remote --heads origin`).
- The local database is not reset or migrated back; the trial applies nothing it does not already have (migrations up to 0027).
- Trial commits are made with hooks disabled (`-c core.hooksPath=/dev/null`) as in slice 40; the package discloses this and the secret scan is run on the trial tree instead.
- Say plainly: written by the author of all the code; no independent review; no verdict.

## Review Focus
- Slice 42's refusal: concurrent identical requests, a span over bookings, the slice 31 cancel path, a lift followed by a repeat, and whether a refusal can lose an expired-hold clearing (the transaction rolls back): Task 2.
- The one existing test changed on purpose and the one finding test replaced: Task 2.
- Statements in packages 2 and 3 and in handoffs 40 and 41 that are now wrong, each with file and what is true now: Task 2.
- Anything in the trial that fails: named, cause where known, not fixed: Task 1.

---

### Task 1: measure the facts and run the trial

**Files:** scratchpad only: `/private/tmp/claude-501/s/903802699700/scratchpad/facts43/`; reuse `facts40/resolve.py` and `resolve30.py` where they still apply.

**Interfaces:** Produces the numbers Task 2 writes.

- [ ] **Step 1: Per-branch facts** for slices 40, 41, 42 (branches `phase1-slice40-review-package-3`, `phase1-slice41-replay-expiry-money-routes`, `phase1-slice42-blackout-overlap`): `git diff --shortstat` against each parent, file lists outside docs, migrations added, PR numbers, bases and state (`gh pr view` read-only for 45, 46, 47), open state of PRs 32 to 46.
- [ ] **Step 2: Conflicts:** `git merge-tree --write-tree` of the slice 42 head against `main` and against each of slices 27, 28 and 30; record conflicted file names; compare with package 3's figures (8, 13, 12 files, quoted).
- [ ] **Step 3: Trial** in a throw-away worktree outside the repo (`scratchpad/trial43`, branch `trial43-integration`): start from the slice 42 head, merge slices 27, 28, 30 in that order, resolve by union of additions with the earlier scripts and by hand where they do not apply (record per file); never alter behaviour to make a test pass. In the trial tree: `gofmt -l`, `go build ./...`, `go vet ./...`, full Go suite with `-race -p 1 -v` (passed, failed, skipped, packages ok), `bash scripts/db.sh test` for the SQL files, `bash scripts/check.sh` (copy the ignored `tools/gitleaks`, link `.env` without printing it). Name every failing test with its cause where known. Expected from package 3: two failures (nine unwrapped POST routes of slices 27, 28, 30; the slice 28 error exemption against slice 29's mapping), plus whatever slice 42's new tests add against slices 27, 28 and 30 (a blackout route of those slices may now meet the 409).
- [ ] **Step 4: Clean up and verify:** remove worktree, branch and copied files; `git worktree list`, `git branch --list 'trial43*'`, `git ls-remote --heads origin` show no trial; the local database still lists migrations 0001 to 0027 and holds no leftover test rows.

### Task 2: write the package and the handoff

**Files:** Create `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_4.md`, `docs/OPERATIONS/PHASE_1_SLICE_43_HANDOFF.md`.

**Interfaces:** Consumes Task 1's numbers. Produces the documents, shaped like package 3 (read this first; the stack; what to read first; risk areas with a way to try to break each; open items; questions for the reviewer; how to reproduce; merge facts, the trial and a proposed order; statements that have become wrong).

- [ ] **Step 1: Read** the handoffs and change records of slices 41 and 42, `occupancy/blackout.go` (the new check), `blackout_routes.go`, the slice 42 test files, and packages 2 and 3 (from their branches, via `git show`).
- [ ] **Step 2: Write the package.** Section 1 says first: written by the author of all the code, no independent review, no verdict, not an assurance. Risk areas each with a way to try to break it: slice 42 (the five cases in Review Focus), slice 41 (refusal tests not individually controlled; one body per route; player cancel of a paid booking not examined; the 13 tables checked are a list, not every table), the changed test, the contract change. One open-items list collecting every item named in the design plus anything new from the handoffs, each with where it was raised. Questions for the reviewer. A proposed merge order for the owner (the chain first, then 27, 28, 30 one at a time, unwrapped routes decided before they merge); nothing done. A section of stale statements, listed and not rewritten.
- [ ] **Step 3: Write the handoff:** what was produced and run, rulings made (for example conflict resolutions), what was not done, decisions that can force rework, the honest `check.sh` result for the slice branch.
- [ ] **Step 4: Self-review against `facts43/`:** every number and command checked line by line; a grep of both files for secrets (`.env`, tokens, password-like strings) finds nothing but benign mentions.

### Task 3: gate

- [ ] **Step 1:** `git status --short` shows only new files; `bash scripts/check.sh` on this branch with the result stated whatever it is (a branch cut from `main` is expected to fail the SQL step with exit 3 because the shared database is ahead of `main`; do not reset it).
- [ ] **Step 2:** `wrap_up` asking to commit slice 43, with the self-review caveat, trial failures named and that no GitHub action was taken.
