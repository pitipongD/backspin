# Phase 1 slice 40 (Troops): review package 3 for slices 37 to 39 — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One document that lets a reviewer pick up slices 37 to 39 (pull requests 42 to 44), with measured facts, an integration trial, risk areas, open items and a proposed merge order, and no verdict.

**Architecture:** Documents only, on a branch cut from `main`: `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_3.md` and `PHASE_1_SLICE_40_HANDOFF.md`, plus the design and this plan. Facts come from git and from one throw-away local integration trial; raw output is kept in the session scratchpad (`facts40/`), never committed.

**Tech Stack:** git, bash, the project's own check scripts; no dependency.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice40-review-package-3-design.md` (approved: branch from `main`, new files only, no edit to package 2 or shared files, no waiver extension, PR targets `main`; a local throw-away trial of the slice 39 head plus slices 27, 28 and 30, never pushed, removed afterwards, conflicts resolved mechanically, no behaviour fixed; facts, risk areas, open items and a proposed order only, no verdict, no GitHub action on any pull request).

## Global Constraints
- Only the two new OPERATIONS files (plus design and plan) are added; no tracked file is modified (`git status` shows only new files before the commit).
- Every number in the package comes from a command run in this slice and is checked against `facts40/` before the document is finished; anything quoted from a handoff is marked "quoted, not re-run".
- No push of the trial, no action on any pull request, no `.env` contents printed or committed; the trial worktree, its branch, and any copied ignored files (`tools/gitleaks`, `.env` link) are removed afterwards and the removal is checked (`git worktree list`, `git branch`, `git ls-remote --heads origin`).
- The local database is not reset or migrated back; the trial may apply nothing it does not already have (migrations up to 0027).
- Say plainly: written by the author of all the code; no independent review; no verdict.

## Review Focus
- The 24-hour rule: which keyed write routes would do harm if a client retried after a day and the key ran again (payments and slips first): Task 2.
- Migration 0027: that the worker's grant really cannot read a body or update (rerun and quote the SQL test): Task 2.
- Anything in the trial that fails: named, with the cause where it is known, and not fixed: Task 1.
- Statements in package 2 and in handoffs 32 to 35 that are now wrong, each with the file and what is true now: Task 2.

---

### Task 1: measure the facts and run the trial

**Files:**
- Create (scratchpad only): `/private/tmp/claude-501/s/903802699700/scratchpad/facts40/` (logs, scripts); reuse `facts36/resolve.py` and `facts36/resolve30.py` where they still apply.

**Interfaces:** Produces the numbers Task 2 writes: per-branch stats; pair conflicts; trial result.

- [ ] **Step 1: Per-branch facts.** For slices 37, 38 and 39 (branches `phase1-slice37-notification-unread`, `phase1-slice38-retention`, `phase1-slice39-worker-registry`): `git diff --shortstat` against each parent, file lists outside docs, migrations added, PR numbers and bases (`gh pr view` read-only for 42, 43, 44: base, state, mergeable), and the open state of PRs 32 to 41. Save to `facts40/`.
- [ ] **Step 2: Conflicts.** `git merge-tree --write-tree` of the slice 39 head against `main`, against each of slices 27, 28 and 30 (three runs), and of the slice 35 head against the slice 39 head (expected: 0, one is an ancestor). Record conflicted file names. Compare with package 2's figures for the chain against 27, 28, 30 (8, 12, 10 files; quoted from package 2).
- [ ] **Step 3: Trial.** In a throw-away worktree outside the repo (`scratchpad/trial40`, branch `trial40-integration`) start from the slice 39 head, then merge slice 27, 28 and 30 in that order; resolve by union of additions with the slice 36 scripts and by hand where they do not apply (record what was done per file); never alter behaviour to make a test pass. Then in the trial tree: `gofmt -l`, `go build ./...`, `go vet ./...`, the full Go suite with `-race -p 1 -v` (count passed, failed, skipped, packages ok), `bash scripts/db.sh test` for the SQL files, and `bash scripts/check.sh` (needs the ignored `tools/gitleaks` copied and `.env` linked; do not print `.env`). Name every failing test and its cause. Expected, from package 2: `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` (nine unwrapped POST routes) and `TestContract_EveryDomainErrorHasAMapping` may still fail; new failures are possible and are reported, not fixed. The registry test (slice 39) and the replay test (slice 38) are specifically checked.
- [ ] **Step 4: Clean up and verify.** Remove the worktree and branch; run `git worktree list`, `git branch --list 'trial40*'`, `git ls-remote --heads origin` (no trial ref), and check the local database still lists migrations 0001 to 0027 and holds no leftover test rows (`idempotent_responses` count for the test user, none).

### Task 2: write the package and the handoff

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_3.md`, `docs/OPERATIONS/PHASE_1_SLICE_40_HANDOFF.md`

**Interfaces:** Consumes Task 1's numbers. Produces the two documents, shaped like package 2 (read this first; the stack; what to read first; risk areas with a way to try to break each; open items; questions for the reviewer; how to reproduce; merge facts, the trial and a proposed order; statements that have become wrong).

- [ ] **Step 1: Read** the three handoffs (37, 38, 39), the change records for Extensions 37 to 39, migration 0027, `replay/expire.go`, `notification_routes.go` (the two new routes), `cmd/worker/jobs.go`, and package 2's section 9 (from `git show phase1-slice36-review-package:...`).
- [ ] **Step 2: Write the package.** Section 1 says first: written by the author of all the code, no independent review, no verdict, not an assurance. Risk areas: 0027 (try: as the worker role read `body`, insert, update, delete a row of another table; as app and customer roles try to delete), the 24-hour rule (list the keyed write routes by name from the replay wrapper's route list and say for each whether a repeat after expiry is harmless or not, as a question for the owner, not a ruling), read-all and the count (another player's rows, replay of the first answer, an uncapped count on a long history), the registry test (what it pins; that `run` calling the builder is not pinned). Open items from the handoffs; questions for the reviewer; commands to reproduce (each number); merge facts and the trial result with the failures named; a proposed order for the owner (chain first, then 27, 28 and 30 one at a time, the unwrapped routes decided before they merge); section "statements that have become wrong" with file and correction.
- [ ] **Step 3: Write the handoff:** what was produced and run, rulings made (for example how a conflict was resolved), what was not done, decisions that can force rework, the honest `check.sh` result for the slice branch (see Task 3).
- [ ] **Step 4: Self-review against `facts40/`:** every number and every command in the package checked line by line; fix any mismatch; a grep of both files for secrets (`.env`, tokens, password-like strings) finds nothing but benign mentions.

### Task 3: gate

- [ ] **Step 1:** `git status --short` shows only new files; `bash scripts/check.sh` on this branch with the result stated whatever it is (exit 0, or the failure and its cause; if the SQL step fails on the shared database being ahead of `main`, say so and do not reset the database).
- [ ] **Step 2:** `wrap_up` asking to commit slice 40, with the self-review caveat, the failures named in the trial, and that no GitHub action was taken.
