# Phase 1 slice 36 (Troops): review package 2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One reviewer-and-owner document for slices 27 to 35 (pull requests 32 to 40) with measured merge facts and one measured integration result, plus a handoff note.

**Architecture:** Documents only. Facts come from commands (`gh`, `git`, `go test`, `scripts/check.sh`); a throw-away local worktree merges the nine heads to test the combination. Nothing is pushed and no pull request is touched.

**Tech Stack:** git (including `git merge-tree`, `git worktree`), `gh` (read only), Go test suite, `scripts/check.sh`.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice36-review-package-2-design.md` (approved: branch from `main`, new files only, throw-away integration worktree, facts and proposals only, no GitHub action).

## Global Constraints
- New files only: `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_2.md` and `docs/OPERATIONS/PHASE_1_SLICE_36_HANDOFF.md` (plus this plan and the design). No edit to `CHANGELOG.md`, backlog, gate status, authorization matrix, waiver or its extensions; no waiver extension.
- No GitHub write action of any kind (no push of the nine branches, no retarget, merge, comment, close). Local git: the slice branch, and one throw-away worktree and branch that are removed at the end.
- No findings or verdict in the package; the first section says the author of the code wrote it and it gives no assurance. Every number carries the command that produced it; anything not run is listed as not run. Never claim a test passed unless run and read.
- `bash scripts/check.sh` exit 0 on the slice branch before wrap-up; nothing committed until the user says so.

## Review Focus
- A trial merge that fails to build or fails tests is reported as the result, with the failing test names; it is not fixed beyond mechanical conflict resolution (Task 2).
- A pair of branches that conflicts in no file, or a count that is zero, is stated as measured zero with the command (Task 1).
- Statements in the first package that no longer hold (counts, "none merged", pull requests 11 to 26) are checked by command, not by memory (Task 1).
- The old pull requests 11 to 26: whether they are open, merged or stale is read from `gh` and `git branch --merged main`, and reported without any action (Task 1).
- Secrets: the package quotes commands and counts only, never `.env` or a token (Task 3).

---

### Task 1: Gather the facts

**Files:**
- Create (scratchpad, not committed): `/private/tmp/claude-501/s/903802699700/scratchpad/facts36/` with one text file per command output.

**Interfaces:**
- Produces: for each of the nine branches (`phase1-slice27-court-setup`, `phase1-slice28-price-and-policy-routes`, `phase1-slice29-blackout-routes`, `phase1-slice30-venue-routes`, `phase1-slice31-blackout-booking-conflicts`, `phase1-slice32-player-notifications`, `phase1-slice33-idempotent-replay`, `phase1-slice34-staff-queues`, `phase1-slice35-slip-rejected-notice`): pull request number and base, commits and files against `main` and against its own base, migrations added, test files added; the all-pairs conflict matrix (36 pairs, files per pair); the "not built / not verified" text of each handoff (27, 28 and 30 by `git show`).

- [ ] **Step 1: Branch and pull request table.** `gh pr list --state all --limit 60 --json number,state,title,baseRefName,headRefName,mergedAt` read only; `git rev-list --count main..<branch>` and `git diff --shortstat main...<branch>` per branch; `git diff --name-only <base>...<branch> -- backend/migrations`. Expected: nine rows, bases as in the design (27, 28, 29, 30 on `main`; 31 on 29; 32 on 31; 33 on 32; 34 on 33; 35 on 34).
- [ ] **Step 2: All-pairs conflicts.** For every pair (36), `git merge-tree --write-tree --name-only <a> <b>`; record exit status and the conflicted paths (a zero is a result). Also record each branch against `main` (expected clean) and the three standalone slices against the slice 35 head (conflicts already seen in `staff_routes.go`, `audit/actions.go`, `openapi-v1.json`, `CHANGELOG.md`).
- [ ] **Step 3: Proposed merge order.** Compute, by the same command applied to the cumulative result in a candidate order, which order gives the fewest conflicted files; keep the two best candidates and their counts. Expected: the chain must stay in order (29, 31, 32, 33, 34, 35); only the place of 27, 28 and 30 varies.
- [ ] **Step 4: Handoff text.** Extract the "Not built, not verified" and controls paragraphs of the nine handoffs (`git show <branch>:docs/OPERATIONS/PHASE_1_SLICE_<n>_HANDOFF.md`); list every control marked not pinned.
- [ ] **Step 5: Staleness checks.** `git branch -r --merged main` for the old slice 9 to 25 branches; counts in the first package against the current tree (`ls docs/OPERATIONS/PHASE_1_SLICE_*_HANDOFF.md | wc -l`, SQL test file count, last waiver extension number) to list statements that have become wrong. Expected: a list, possibly empty; report either.

### Task 2: Integration trial

**Files:**
- Create: a git worktree at `/private/tmp/claude-501/s/903802699700/scratchpad/trial36` on local branch `trial36-integration` (removed at the end). Output logs in `facts36/`.

**Interfaces:**
- Consumes: Task 1's best merge order.
- Produces: the conflicted files per merge step and how each was resolved (what each side added); full Go suite counts; `scripts/check.sh` exit status; the list of failing tests if any.

- [ ] **Step 1: Create** the worktree from `main` (`git worktree add -b trial36-integration <path> main`), then `git merge --no-ff <branch>` for each head in the Task 1 order, resolving only by combining both sides' additions (union of routes, actions, contract entries, document lines); write each resolution into `facts36/resolutions.md` as file, what side A added, what side B added. A conflict that needs a judgement about behaviour (not a union) stops the trial: record it and report it as the result.
- [ ] **Step 2: Build and test.** From the worktree, with the project environment: `gofmt -l backend` (empty expected), `go vet ./...`, `go test -race -p 1 -count=1 -v ./... > facts36/trial-go.log`, count `^--- PASS`, `^--- FAIL`, `^--- SKIP`; `bash scripts/db.sh test`; `bash scripts/check.sh`. Expected: report whatever comes out; compare the pass count with the sum of each branch's recorded count (556 on 33, 567 on 34, 580 on 35, plus slices 27, 28, 30 and 29 and 31 as recorded in their handoffs).
- [ ] **Step 3: Clean up.** `git worktree remove --force <path>` and `git branch -D trial36-integration`; confirm with `git worktree list` and `git branch --list 'trial36*'` that nothing remains and that no remote ref was created; confirm the local database still has migrations 0001 to 0026 and nothing else changed.

### Task 3: Write the package and the handoff, then gate

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_2.md`, `docs/OPERATIONS/PHASE_1_SLICE_36_HANDOFF.md`

**Interfaces:**
- Consumes: Tasks 1 and 2 outputs (every number and list in the package is copied from them).

- [ ] **Step 1: Write the package** with the sections of the design: 1 read this first (author wrote the code; no assurance; terms); 2 the real stack (table: slice, pull request, base, commits, files, migrations, tests added); 3 what to read first; 4 risk areas, each with "how to try to break it" naming existing tests and the controls the handoffs list (migrations 0023 to 0026 with policies and grants; idempotent replay; outbox consumers and the notification allow-list; staff queues and the venue filter; player reads through the customer role and actor mode; venue, court, price and policy setup routes and their guards); 5 open items from handoffs 27 to 35 with the unpinned controls; 6 questions for the reviewer (accept, change or reject); 7 how to reproduce every number (the commands); 8 the conflict matrix, the integration trial result and the proposed merge order, labelled as a proposal for the owner with no step done; 9 statements that have become wrong. Expected: no sentence that says anything is correct, safe or finished.
- [ ] **Step 2: Write the handoff** `PHASE_1_SLICE_36_HANDOFF.md` in the format of earlier handoffs: what was produced, what was run (commands and results), the integration trial outcome, what was not done (no independent review; nothing run in a real deployment; no GitHub action), decisions that can force rework.
- [ ] **Step 3: Gate.** `bash scripts/check.sh` exit 0 on the slice branch; `git status` shows only the new files (plus the design and plan); `grep -rn` the two new documents for `.env`, tokens and email addresses (none expected); self-review of every number against `facts36/`; `wrap_up` asking to commit slice 36.
