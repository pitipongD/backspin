# Phase 1 Slice 52: Stack Verification Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One record, from real runs made in one sitting, of what each of the 20 code branches of the stack does when its Go and SQL checks are run.

**Architecture:** A shell script in the scratchpad (not in the repository) loops over the branches in chain order; for each it makes a detached throw-away worktree, copies `.env`, runs the checks, appends one line of results to a log, removes the worktree. A second step turns the log into `docs/OPERATIONS/PHASE_1_STACK_VERIFICATION.md`.

**Tech Stack:** bash, git worktree, Go 1.27.4, `scripts/db.sh` (existing). No dependency, no repository code change.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice52-stack-verification-design.md`

## Global Constraints
- Documents only: no code, migration, contract or test change on any branch; failures are reported, never fixed; no push to any branch but this documents branch; no change to any pull request.
- One DB-using run at a time (shared database at migrations 0001 to 0028); no database reset; never print or commit `.env`; remove every worktree afterwards and verify `git worktree list` shows one entry.
- Commit and push only when the user asks (one commit "Phase 1 slice 52 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on; PR base `main`).
- Hooks stay enabled; the throw-away worktrees are never committed in. A failing branch is rerun once and both results recorded.

## Review Focus
- A branch whose tests are skipped or whose run is cut short (timeout, crash) must not be recorded as green: the line records the final `exit` and the counts, and a missing `exit` is "incomplete".
- SQL exit 3 on `main`-based branches is an environment mismatch (database ahead of the branch), to be labelled as such with the quoted message, not as a code failure.
- The numbers must be compared with those claimed in each slice's gate line and any difference stated.
- The five review-package and trial pull requests and the two older document pull requests are checked by `git diff --name-only <base>...<head>` showing only `docs/` and `CHANGELOG.md` paths.

---

### Task 1: Run the verification

**Files:** scratchpad only: `verify52.sh`, `results52.tsv`, per-branch logs.

**Interfaces:** Produces `results52.tsv` with one row per branch: `branch, pr, base, last_migration, gofmt, vet, build, go_exit, passed, failed, skipped, failing_tests, sql_exit, sql_note, rerun`.

- [ ] **Step 1:** Write `verify52.sh`: for each `branch pr base` in the chain order, `git worktree add --detach $W origin/$branch`; copy `.env`; in `$W/backend` run `gofmt -l .`, `go vet ./...`, `go build ./...`, `go test -race -p 1 -count=1 -v ./... > log`; then in `$W` `bash scripts/db.sh test > sqllog`; parse counts (`^--- PASS`, `^--- FAIL`, `^--- SKIP`), the `exit` lines, and the first 5 failing test names; on a failing Go exit rerun the Go step once and record both; `git worktree remove --force $W`.
- [ ] **Step 2:** Dry run on one branch (slice 51 head) and compare with its gate line (744 passed, 0 failed, 0 skipped without `-race`; counts must match). Expected: same counts, SQL exit 0.
- [ ] **Step 3:** Run all 20 in the background with a bounded wait loop (`for i in $(seq 1 55); do ...; sleep 10; done`), polling the results file; never two runs at once. Expected: 20 rows, no `incomplete`.
- [ ] **Step 4:** Verify cleanup: `git worktree list` has one entry; no stray branch; `git status` shows only this slice's documents.

### Task 2: Document

**Files:** Create `docs/OPERATIONS/PHASE_1_STACK_VERIFICATION.md` and `docs/OPERATIONS/PHASE_1_SLICE_52_HANDOFF.md`. No CHANGELOG, change record, backlog or gate rows (as slices 43, 47, 48).

- [ ] **Step 1:** Build the table from `results52.tsv`; add the seven documents-only pull requests with the result of the name-only check; state per branch whether it differs from the number claimed in its own gate line.
- [ ] **Step 2:** Write the reading (green on its own, red and why, environment mismatches, differences from earlier claims), the limits (self-run, one machine, one database state, no frontend, no whole `check.sh`, no merge conflicts) and the handoff.
- [ ] **Step 3:** Gate: `git diff --name-only main` shows only documents; run `bash scripts/check.sh` on this branch and record the result as it is (exit 3 expected on a `main`-based branch); conflict-marker grep; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** spec coverage is Tasks 1 and 2 (run, record, compare, label mismatches, cleanup, documents only). No code is written in the repository. The one environment risk is the shared database: a branch that adds or drops objects is not applicable here because no migration is run (`db.sh migrate` is not called).
