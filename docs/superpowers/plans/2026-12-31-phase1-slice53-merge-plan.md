# Phase 1 Slice 53: Merge Plan Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `docs/OPERATIONS/PHASE_1_MERGE_PLAN.md`: the options for merging the stack into `main`, with commands, checks, undo, a read-only conflict forecast for the sequential option, and a labelled recommendation.

**Architecture:** Read-only recon (git graph, PR list, merge settings), a `git merge-tree --write-tree` forecast script in the scratchpad that simulates the sequential merges without touching any branch or working tree, then the document.

**Tech Stack:** git, gh, bash. No dependency, no repository code change.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice53-merge-plan-design.md`

## Global Constraints
- Documents only. **No merge, retarget, close, comment or push** except this documents branch; commands in the document are written, not run; the only commands run against the repository are read-only (`git log`, `git diff`, `gh pr list/view`, `git merge-tree --write-tree`).
- `git merge-tree --write-tree` writes tree objects into the object store but touches no ref and no working tree; say so in the document.
- Commit and push only when the user asks (one commit "Phase 1 slice 53 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on; PR base `main`).
- Never print or commit `.env`; never claim a result without running it; GitHub behaviour not read from existing pull requests is written as "expected".

## Review Focus
- The sequential option must say that, with head branches not deleted on merge, the next pull request is **not** retargeted automatically and must be retargeted by hand before it is merged, or its diff includes the already merged commits.
- Squash merge must be called out as unsuitable for stacked branches (the next branch still contains the squashed commits, so its diff and conflicts multiply); the plan uses merge commits.
- The forecast must state, per step, the number of conflicted files, taken from the simulation, and say that a clean simulated merge is not a green test run.
- Migration order: 0023 to 0028 arrive in the chain order; the plan must list them and say that any real database must be migrated in order and that the local database is already at 0028.
- Undo must never need a force push; the revert of a merge commit needs `-m 1` and a later re-merge needs the revert itself reverted.

---

### Task 1: Recon and conflict forecast

**Files:** scratchpad only: `forecast53.sh`, `forecast53.tsv`.

**Interfaces:** Produces `forecast53.tsv` rows `step, merging, into, conflicted_files, names`.

- [ ] **Step 1:** Record the facts: `gh pr list --state open` (number, base, head), `git merge-base`, commit and file counts per branch, migration files per branch (`git diff --name-only main origin/<b> -- backend/migrations`), the repo's merge settings (`gh repo view`), branch protection (404 means none).
- [ ] **Step 2:** Write `forecast53.sh` using only `git merge-tree --write-tree --name-only <ours> <theirs>`: start from `main`; for option Y, merge the 14 chain heads in order (each step's ours is the previous result tree commit: build commits with `git commit-tree` from the written tree and the two parents, which creates objects only, no ref), then 27, 28, 30; for option X, the single merge of the slice 51 head into `main`. Record the exit code (0 clean, 1 conflicts) and the conflicted file names per step.
- [ ] **Step 3:** Run it. Expected: option X clean (the head is a descendant of `main`); option Y clean for the chain steps; conflicts at the 27, 28 and 30 steps matching the counts recorded in `PHASE_1_MERGE_TRIAL_2.md` (10, 13, 12 when merged onto the slice 46 head; the forecast may differ because the chain is already in `main` at that point, so report what it shows). Verify with `git branch -a` and `git status` that nothing changed.

### Task 2: Write the plan document

**Files:** Create `docs/OPERATIONS/PHASE_1_MERGE_PLAN.md` and `docs/OPERATIONS/PHASE_1_SLICE_53_HANDOFF.md`. No CHANGELOG, change record, backlog or gate rows (documents-only slices 43, 47, 48, 52).

- [ ] **Step 1:** Write the document: facts; option X and option Y (Z only if it adds something) each with numbered steps and exact commands (`gh pr edit N --base main`, `gh pr merge N --merge`, `git fetch`, `git switch`, local checks after each merge, `git revert -m 1`), the forecast table, the pre-flight list (owner decisions that change code, change-record approver names, CI), what to do with the leftover open pull requests after X, and a recommendation labelled as mine with its reason and what it costs if wrong.
- [ ] **Step 2:** Write the handoff: what was run (read-only only), what was not (no command of the plan was executed), limits.
- [ ] **Step 3:** Gate: `git diff --name-only main` shows only documents; refs unchanged apart from this branch (`git for-each-ref` before and after); run `bash scripts/check.sh` and record the result as it is (exit 3 expected on a `main`-based branch); conflict-marker grep; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** spec coverage is Tasks 1 and 2 (facts, options, forecast, checks, undo, pre-flight, recommendation, read-only constraint). The one technical risk is building simulated merge commits with `git commit-tree`; if it cannot be done without creating a ref, fall back to forecasting each chain step against `main` alone and say so in the document.
