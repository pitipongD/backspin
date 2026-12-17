# Phase 1 Slice 47: Review Package 5 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A documents-only review package covering slices 44 to 46, with one page of owner decisions and measured merge facts.

**Architecture:** Gather facts with read-only git and `gh` commands; run one integration trial in a throw-away worktree; write the package in the shape of package 4 (`git show 2e7c55a:docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_4.md`); add the handoff, change record, changelog, backlog and gate rows.

**Tech Stack:** git, gh, bash, Go toolchain (for the trial), the project's `scripts/`.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice47-review-package-5-design.md`

## Global Constraints
- Documents only; no change to `backend/`, `contracts/` or migrations.
- No merge, close, retarget or comment on any pull request; no push of any branch other than this one; the throw-away worktree is removed and verified gone.
- Never print or commit `.env`. Statements of fact only where a command in this session produced them.
- `check.sh` result on this branch reported as it is (exit 3 expected).

## Review Focus
- The decision page must name every open owner decision once, with its source document (Task 2).
- Counts (open pull requests, conflicts, tests) must match command output, not memory (Task 1 and 2).
- The trial must not leave a worktree, branch or file behind (Task 1).
- Statements in package 4 and earlier handoffs that are now wrong (slice numbers, "tip of the stack", test counts) are listed (Task 2).

---

### Task 1: Facts and the integration trial

**Files:** scratch only (`/private/tmp/claude-501/s/903802699700/scratchpad/facts47/`).

- [ ] **Step 1: Collect facts:** open pull requests with base and head (`gh pr list --state open --json number,baseRefName,headRefName,title`); per branch against its parent: commits, files changed, insertions; migrations by branch (`git ls-tree` on migration directories); the Go test count per stack tip from the handoffs.
- [ ] **Step 2: Conflict counts:** `git merge-tree --write-tree` of the slice 46 head against the heads of slices 27, 28 and 30, counted with the method used for package 4 (files listed after the first line).
- [ ] **Step 3: Trial** in a throw-away worktree (`git worktree add` in the scratchpad): slice 46 head, merge 27, 28, 30 in that order resolving nothing silently (record the conflict files; resolve with the simplest side only to be able to run, as in package 4), `gofmt -l`, `go test -p 1 -count=1 ./...` pass/fail counts, `bash scripts/db.sh test`. Expected: counts recorded whatever they are. Then remove the worktree and verify with `git worktree list` and `git branch`.

### Task 2: The package and records

**Files:** Create `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_5.md`, `docs/OPERATIONS/PHASE_1_SLICE_47_HANDOFF.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-47-waiver-extension.md`; Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`.

- [ ] **Step 1: Write the package** with the sections named in the spec, the owner decision page first (each decision: what, why it is the owner's, source document, what it unblocks). Include slice 44's ways to break it (spoofed user id, RLS-bound owner role, limit race, direct INSERT) and slices 45 and 46 notes (email exposure, `staff.manage` seeing managers, cap without pagination).
- [ ] **Step 2: Records** (change record as a documents-only extension, handoff, changelog, backlog, gate).
- [ ] **Step 3: Gate:** links resolve (`grep` each referenced path exists), `git diff --stat main` shows only documents, `git status` clean of stray files, `bash scripts/check.sh` result recorded as it is.
