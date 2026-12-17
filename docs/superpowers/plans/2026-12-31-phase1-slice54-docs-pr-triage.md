# Phase 1 Slice 54: Docs PR Triage Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `docs/OPERATIONS/PHASE_1_DOCS_PR_TRIAGE.md` (per-PR table, proposed merge order and commands, stale-statement list) and the content of #31 carried onto this branch with its conflicts resolved and its stale statements updated.

**Architecture:** Read-only recon of the nine open pull requests; `git cherry-pick` of #31's two commits onto this branch (local only) with the two conflicts resolved by hand; edit the two stale statements; write the triage document and handoff. No GitHub write.

**Tech Stack:** git, gh (read-only), bash, python for text edits. No dependency.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice54-docs-pr-triage-design.md`

## Global Constraints
- Documents only; **no merge, close, retarget, comment or push** on any pull request or branch except this documents branch (and that push only when the user asks); commands in the triage document are written, not run.
- Hooks stay on; one commit only when the user asks ("Phase 1 slice 54 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`); PR base `main`; never print or commit `.env`; never `git checkout` a modified file.
- Conflicts are resolved by hand and every resolved hunk is read; no conflict marker may remain (grep).

## Review Focus
- After the cherry-pick, no sentence may still say that #11 to #26 are open or that closing them is undecided; the new text says they were closed on 2026-12-17 at the owner's instruction (comment "already contained in main through PR #29", branches kept).
- The merge-state sentence must say the stack code reached `main` in two steps: pull request 29 (slices 9 to 26, `9681564`) and pull request 56 (slices 27 to 51, `8d11cd3`, tree equal to the slice 51 head), and that neither was independently reviewed.
- Counts and numbers quoted from #31 (22 commits, 207 files, 19,803 added, 453 removed; 494 tests on the slice 25 tree) must not be changed by me without being re-run; keep them labelled as at `9681564`.
- The triage table must say #30 deletes `mobile/README.md` and is a scope decision of the owner, and that #31 is superseded by this branch but not closed.
- The proposed order must use merge commits, never squash, and must say that after the first merge the others are re-simulated if `main` moves.

---

### Task 1: Recon and carry #31

**Files:** Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md`.

- [ ] **Step 1:** Record the facts (state, base, files, simulated result of each of the nine pull requests onto `main` in order). Expected: #30, #41, #45, #48, #52, #53, #57, #58 clean; #31 conflicts in `CHANGELOG.md` and `PHASE_1_BACKLOG.md`.
- [ ] **Step 2:** `git cherry-pick b881eff d763530` onto this branch; resolve the two conflicts by hand (keep every line `main` already has, add #31's lines); `git cherry-pick --continue`. Expected: no marker left (`grep -rn '^<<<<<<<\|^>>>>>>>'`).
- [ ] **Step 3:** Edit the stale statements named in Review Focus in the review package, the gate status "Merge state" row, the backlog line and the changelog line; keep the quoted numbers labelled as of `9681564`.
- [ ] **Step 4:** Read the diff of the four files against `main` in full and confirm each changed sentence is true on 2026-12-31.

### Task 2: Triage document and gate

**Files:** Create `docs/OPERATIONS/PHASE_1_DOCS_PR_TRIAGE.md` and `docs/OPERATIONS/PHASE_1_SLICE_54_HANDOFF.md`.

- [ ] **Step 1:** Write the table, the proposed order (#57, #58, #53, #52, #48, #45, #41, then #30 on the owner's decision), the `gh` commands (`gh pr merge N --merge`), what happens to #31, and the stale-statements list with which were corrected here and which were not.
- [ ] **Step 2:** Write the handoff (what was run: read-only recon and a local cherry-pick; what was not: no GitHub write; limits).
- [ ] **Step 3:** Gate: `git diff --name-only origin/main` shows only documents and `CHANGELOG.md`; refs of other branches unchanged (`git for-each-ref` before and after, apart from this branch); run `bash scripts/check.sh` and record the result as it is; conflict-marker grep; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** the design's goals 1 to 3 map to Tasks 1 and 2. The one risk is a cherry-pick that cannot be resolved cleanly because `main` already has newer lines; in that case apply #31's diff by hand and say so in the handoff.
