# Phase 1 Slice 49: Integration Branch with Replay Wrapping Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One branch where slices 27, 28 and 30 sit on the slice 46 head and the nine unwrapped POST routes are wrapped for replay, so the full Go suite is green.

**Architecture:** Cut from `b497c93` (branch `phase1-slice49-integration-idempotent`). Three real merges resolved by hand (guide: `docs/OPERATIONS/PHASE_1_MERGE_TRIAL_2.md`), then each route's `add` helper wraps POST handlers in `idempotent(a, method, path, h)` as `registerBlackoutRoutes` does.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18 (existing; no new dependency, no migration).

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice49-integration-idempotent-design.md`

## Global Constraints
- No migration, dependency, toolchain or architecture change; the 24-hour replay window is unchanged.
- Commit and push only when the user asks; one commit at the end. The gitleaks pre-commit hook must run (never bypass or disable it).
- Commits: git needs a merge commit between one merge and the next, so Task 1 makes three **local** merge commits on the slice branch (nothing pushed, hooks on, trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`); this is the one place the plan commits before the user says "commit สไลซ์ 49", and it is shown for approval below. Everything after (wrapping, tests, docs) stays uncommitted until the user asks; push and PR only on request.
- Never print or commit `.env`; only one DB-using test run at a time; Go tests with `-p 1`; no password-like literals in tests.
- Never claim a test passed without running it and reading the output.

## Review Focus
- A wrapped route must keep authentication and role guards outside the wrapper: an unauthorized request with a key must not store a response. Test: one wrong-role request per family answers 403 and a later valid request with the same key still executes.
- A failed write (validation 422, conflict 409) must not be stored as a replay: the same key retried after fixing the body executes.
- Same key, different body or path must answer `IDEMPOTENCY_KEY_REUSED` (422), not replay.
- Missing or short `Idempotency-Key` is still the existing 422 field error.
- Two concurrent requests with one key produce one effect (audit event count 1).

---

### Task 1: Build the integration branch

**Files:** all files the merges touch (see merge trial 2 log); no new files.

**Interfaces:**
- Consumes: branches `phase1-slice27-court-setup`, `phase1-slice28-price-and-policy-routes`, `phase1-slice30-venue-routes`; the resolution rules and hand fixes in `PHASE_1_MERGE_TRIAL_2.md` section 3.
- Produces: a tree with all four route families registered, building and vetting clean, whose only failing test is the walk test with exactly nine named routes.

- [ ] **Step 1:** `git merge --no-edit phase1-slice27-court-setup`, resolve the conflicts the way the trial log records (keep both sides for rows, constants, registrations; structural merge of `contracts/openapi/openapi-v1.json` by key; supply closing braces where a hunk cuts a function; contract_test package list carries both `membership` and `court`), `git add -A`, `git commit --no-edit` (local, hook on).
- [ ] **Step 2:** Same for slice 28, then slice 30 (one local merge commit each). In the contract exemption map do not keep the three `court.ErrInvalidTransition`, `court.ErrInvalidWindows`, `court.ErrNotFound` lines (slice 27 maps them).
- [ ] **Step 3:** `cd backend && gofmt -l . && go build ./... && go vet ./...`. Expected: no output, exit 0. Grep the tree for conflict markers. Expected: none.
- [ ] **Step 4:** `go test -p 1 -count=1 -v ./... > LOG`. Expected: the only failure is `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`, listing exactly the nine routes of the spec (this is the RED state).

### Task 2: Wrap the nine routes (TDD)

**Files:**
- Modify: `backend/internal/platform/httpapi/court_setup_routes.go`, `price_rule_routes.go`, `policy_routes.go`, `venue_routes.go` (each file's local `add` helper; the venue file registers its three transitions in a loop, wrap that path too).
- Create: `backend/internal/platform/httpapi/idempotent_setup_integration_test.go`.

**Interfaces:**
- Consumes: `idempotent(a *AuthOptions, method, path string, h fiber.Handler) fiber.Handler` (`idempotent.go`); the `newWriterWorld` test world and the `keyed` / `send` helpers in `idempotent_integration_test.go`; `audit` action constants for the event count.
- Produces: no new exported names.

- [ ] **Step 1: Write the failing test** `TestIdempotent_SetupRoutes_ReplayAndKeyReuse`: table of the nine routes, each with a valid request for the existing fixture; for every row, send twice with the same key and body, assert the second response has the same status and bytes and header `Idempotent-Replay: true`, assert the matching audit event count is 1, and assert the same key on a different route answers 422 `IDEMPOTENCY_KEY_REUSED`. Add the Review Focus cases: wrong role with a key then valid request executes; a 422 body then a fixed body with the same key executes; concurrent pair gives one event.
- [ ] **Step 2:** Run the new test and the walk test. Expected: both FAIL (nine unwrapped routes; the second request in each row executes again or conflicts).
- [ ] **Step 3: Implement** in each `add` helper: when `method == http.MethodPost`, `h = idempotent(a, method, path, h)` before registering with `Authenticator(a), guard, h` (guards stay outside). In `venue_routes.go` make sure `/organizations/:id/venues` (nil guard) and the loop-registered transitions are covered.
- [ ] **Step 4:** Run the new test and the walk test. Expected: PASS. Control: remove the wrap from one route, expect both tests to name it, restore, `diff` against a backup to prove the restore.
- [ ] **Step 5:** Full suite `go test -p 1 -count=1 -v ./...`. Expected: zero failures; record passed count.

### Task 3: Contract, SQL, docs and gate

**Files:**
- Modify: `contracts/openapi/openapi-v1.json` (the nine operations declare the `Idempotency-Key` header and the replay response as the other wrapped writes do; contract test stays green), `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_5.md` is on another branch and is not edited.
- Create: a change record under `docs/OPERATIONS/CHANGE_RECORDS/` (slice 49 extension, blank approver and end date as in earlier records), `docs/OPERATIONS/PHASE_1_SLICE_49_HANDOFF.md`.

- [ ] **Step 1:** Update the contract and run the contract package tests. Expected: PASS.
- [ ] **Step 2:** `bash scripts/db.sh test` (22 files expected) and `bash scripts/check.sh` from the branch. Expected: exit 0 (the database is at 0001 to 0028, which this branch contains); if not, report the exact failure.
- [ ] **Step 3:** Write the docs, the change record and the handoff, stating: self-review only; one merge order; resolutions by the code's author; PATCH and PUT routes of these slices are not covered by the walk test and not wrapped.
- [ ] **Step 4:** Gate: `git status`, conflict-marker grep, gitleaks via the hook at commit time; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** spec coverage is Tasks 1 to 3 (merges, wrapping, tests, contract, docs); signatures match `idempotent.go`; no migration. The three local merge commits are the only early commits and need the user's yes.
