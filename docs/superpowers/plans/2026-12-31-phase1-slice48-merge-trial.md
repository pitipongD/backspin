# Phase 1 Slice 48: Completed Merge Trial Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A merged-tree result (slice 46 head plus slices 27, 28, 30) with every conflict resolution logged, documents only.

**Architecture:** In a throw-away worktree, merge the three standalone slices one at a time onto the slice 46 head, resolve each conflicted file by hand keeping both sides' intent, log each resolution, then run format, build, vet, the Go suite and the SQL tests; write the document; remove the worktree.

**Tech Stack:** git, bash, Go toolchain, the project's `scripts/`.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice48-merge-trial-design.md`

## Global Constraints
- Documents only on this branch; the resolved tree is not kept, not committed, not pushed.
- No change to any existing branch or pull request; worktree removed and verified gone; no stray branch.
- Resolutions are the smallest that keep both sides' intent; unclear ones are flagged in the log, never guessed silently.
- Results only from commands run in this session; failures named; `check.sh` on this branch reported as it is (exit 3 expected).
- Never print or commit `.env`.

## Review Focus
- Every conflicted file in the log has a stated resolution (Task 1).
- Duplicate entries after resolution (audit actions, error table rows, contract paths, route registrations) are checked by tests, not by eye (Task 1 and 2).
- A resolution that makes a test pass by deleting a side is flagged (Task 1).
- The two known failures are either reproduced and named or shown gone (Task 2).

---

### Task 1: Merge and resolve, with a log

**Files:** scratch only (`/private/tmp/claude-501/s/903802699700/scratchpad/trial48/` worktree and `facts48/log.md`).

- [ ] **Step 1: Create the worktree** at the slice 46 head (`git worktree add --detach`); set a local committer identity inside the worktree only; disable hooks for trial commits.
- [ ] **Step 2: Merge slice 27, then 28, then 30**, one at a time with `git merge --no-edit`. After each: list conflicted files (`git diff --name-only --diff-filter=U`); resolve each by hand; append to the log one line per file: file, what each side added, what the resolution kept. Expected: no conflict markers left (`grep -rn '^<<<<<<<\|^>>>>>>>'` empty), then commit.
- [ ] **Step 3: Structural checks** after all three: `gofmt -l backend` empty; contract JSON parses; `go build ./...` and `go vet ./...` clean. Fix only what the merge itself broke (duplicate declarations, imports), logging each fix.

### Task 2: Run the suites

- [ ] **Step 1: Go suite** on the merged tree: `go test -p 1 -count=1 -v ./...` to a log; count passed, failed, skipped; name every failure with its message.
- [ ] **Step 2: SQL tests:** `bash scripts/db.sh test` from the worktree (database at migrations 0001 to 0028; if the merged tree carries migrations with numbers the database already applied differently, report exactly what happens).
- [ ] **Step 3: Compare with the known failures:** the nine unwrapped POST routes (`TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`) and slice 28's error exemption against slice 29's mapping; state whether each reproduces and whether anything new fails.

### Task 3: Document, clean up, gate

**Files:** Create `docs/OPERATIONS/PHASE_1_MERGE_TRIAL_2.md`, `docs/OPERATIONS/PHASE_1_SLICE_48_HANDOFF.md`.

- [ ] **Step 1: Write the document:** order, per-merge conflict counts and the resolution log (from the scratch log), the structural fixes, the suite results with named failures, a comparison with the packages 2 to 4 trials (690 passed, 2 failed), the effort estimate stated as what was observed, and limits (one order, hand resolutions by the code's author, no reviewer).
- [ ] **Step 2: Handoff note** (what was done, what was not, honest limits).
- [ ] **Step 3: Clean up:** remove the worktree, `git worktree prune`, verify `git worktree list` shows one entry, `git branch --list` shows no stray branch.
- [ ] **Step 4: Gate:** `git diff --name-only main` shows only documents; `bash scripts/check.sh` result recorded as it is.
