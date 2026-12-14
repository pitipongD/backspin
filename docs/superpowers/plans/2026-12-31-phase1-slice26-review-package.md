# Phase 1 slice 26: review package Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One reviewer-facing document that maps the stacked pull requests #10 to #26, with every fact taken from a command run while writing it.

**Architecture:** Documentation only. Task 1 gathers facts into a scratch file with the command next to each result; Task 2 writes `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md` from those facts; Task 3 adds the slice records and runs the gate. No code, no migration, no change to any pull request.

**Tech Stack:** git, `gh` (read-only), Go test output, shell; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice26-review-package-design.md` (approved 2026-12-31: one package document, plainly the author's own account, a merge plan the owner carries out).

## Global Constraints

- Documentation only: no product code, test, migration, script or dependency change; no push, retarget, merge, comment or review on any pull request (read-only `gh pr view` and `git` are allowed); nothing leaves the machine.
- Every number, file name, count and status in the package comes from a command run in this task; the command is written next to it. A figure copied from a handoff is rerun or marked "from handoff, not rerun".
- The package never says the code is correct, safe or reviewed. It says what is claimed, where to look and how to try to break it.
- Never print or commit `.env`; no secret or password-like value in any document; gitleaks runs on commit.
- Run Go tests with `-p 1`; env from `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh`; Docker CLI on PATH for `scripts/check.sh`.
- Docs: change record Extension 27 (approver name and end date blank), pointer in the waiver file, backlog row, gate row, CHANGELOG, handoff `PHASE_1_SLICE_26_HANDOFF.md`.

## Review Focus

1. Every PR in the table exists with the base the table gives (read from `gh pr view`, not from memory), and the stack order matches `git log`.
2. Every file path in the package exists at the branch tip; every command in it runs as written.
3. Every "unverified" or "not built" item of every handoff from slice 9 to 25 is either in the package's open-items list with its source file, or the list says why it was left out.
4. No sentence claims safety or correctness; the "author is not the reviewer" statement is at the top.
5. The merge plan changes nothing by itself and says which steps only the owner can take.

---

### Task 1: Gather the facts

**Files:**
- Create (scratch, not committed): `/private/tmp/claude-501/s/903802699700/scratchpad/review-facts.md`

**Interfaces:**
- Produces: a facts file with one section per fact and the exact command under each heading, covering: the PR list (number, title, head, base, state) from `gh pr list --state open --json number,title,headRefName,baseRefName`; `git rev-list --count main..HEAD` and `git diff --stat main..HEAD | tail -1`; added lines per area (`backend/migrations`, `backend/internal/<package>`, `contracts`, `docs`) from `git diff --numstat main..HEAD`; the migration files with sizes; the Go package list with line counts (non-test and test) per package; the top-level test count from `go test -race -p 1 -count=1 -v ./...` (0 failed, 0 skipped required); the SQL test file count; the list of handoff files and, per file, its "not verified", "not built", "decisions that can force rework" lines (grep by heading); the list of ADRs and their status lines.

- [ ] **Step 1: Run each command, write the output under its heading**, using redirection to the facts file; read the tail of long outputs only.
- [ ] **Step 2: Check the stack.** For each PR the base equals the head of the previous PR; if not, record the exception in the facts file and in the package. Expected: a linear chain from #10 to #26.
- [ ] **Step 3: Check the handoff harvest.** `grep -il "not verified\|not built" docs/OPERATIONS/PHASE_1_SLICE_*_HANDOFF.md` lists every handoff that has such a section; the count goes in the facts file next to the number of handoff files (a handoff without the section is listed by name).

### Task 2: Write the package

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md`

**Interfaces:**
- Consumes: the facts file.
- Produces: the document, in this order: (1) "Read this first": author is not the reviewer; what the package is and is not; (2) the stack table (PR, slice, branch, base, one-line claim, risk level high/medium/low with a reason); (3) reading order with the first four things to read; (4) risk areas, each with files, the property that must hold, and two or three break-it attempts that can be tried with the existing tests (`-run` names given and checked to exist); areas: tenant isolation and database roles, identity and sessions, memberships and the function guard, player customer role and actor mode, money (payment, refund, ledger, venue cancel and second approver), idempotency, error table and contract, time zone and clock handling; (5) open items collected from the handoffs with their source file; (6) questions for the reviewer, each answerable accept, change or reject; (7) how to reproduce the facts (the commands); (8) a proposed merge plan for the owner.

- [ ] **Step 1: Write sections 1 to 3 and 7** from the facts file; check that each path exists (`test -e`) and each `-run` name matches a test (`grep -rn "func Test<name>"`).
- [ ] **Step 2: Write section 4**; for each break-it attempt name the existing test that already tries it, or say that none does (an attempt with no existing test is a finding for the open list).
- [ ] **Step 3: Write sections 5 and 6** by harvesting the handoffs; keep each item to one line with its source; do not soften a gap.
- [ ] **Step 4: Write section 8**, the merge plan: retarget #10 first, then each next PR after the previous merges; after each, run `bash scripts/check.sh` and the Go suite and compare the count with the gate-status row of that slice; what to do when a reviewer asks for a change in a lower PR (amend that branch, then rebase each branch above it; the owner decides when); a line that waiting for the review comes before any merge. Mark every GitHub action as "owner".
- [ ] **Step 5: Run the document's own commands once more** (every command in section 7 and the `-run` names of section 4 against the tree) and fix the document where a command fails; record the final pass in the facts file.

### Task 3: Records and gate

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-26-waiver-extension.md`, `docs/OPERATIONS/PHASE_1_SLICE_26_HANDOFF.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer line, Extension 27), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`

- [ ] **Step 1: Write the records** with the real numbers; rulings to record: audience and scope of the stack; reading order; break-it attempts with no existing test are listed as findings; the merge plan is a proposal; no code or pull request changed; the package is the author's account.
- [ ] **Step 2: Full gate.** `bash scripts/check.sh` expects exit 0; `go test -race -p 1 -count=1 -v ./...` expects 0 failed, 0 skipped and the same top-level count as the facts file (baseline 494); SQL files 18. `git diff --stat main..HEAD` for this branch shows documents only (check `git diff --name-only HEAD~0` against the staged set before the commit).
- [ ] **Step 3: Self-review** (no subagent unless asked): read the package as the reviewer would and answer, in the handoff, which of the five Review Focus lines hold; then wrap up and wait for "commit สไลซ์ 26".

## Self-review

- Spec coverage: goal 1 is Task 2, goal 2 is Task 1 and Task 2 step 5, goal 3 is Task 2 step 4; anti-goals are Review Focus 4 and Global Constraints; the three owner answers map to Task 2 (one document, the author statement, the owner-only merge plan).
- Consistency: file names, section numbers and the facts file are used identically in all tasks.
- Proportion: describes what each section must contain and how it is checked; no prose of the package itself.
