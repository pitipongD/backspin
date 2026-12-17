# Phase 1 Slice 50: Replay for PATCH and PUT Writes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `PATCH /courts/{id}`, `PUT /courts/{id}/operating-hours` and `PATCH /venues/{id}` store and replay their first 2xx answer, and the walk test guards every write method.

**Architecture:** Branch `phase1-slice50-patch-put-replay`, stacked on `phase1-slice49-integration-idempotent`. The `add` helpers in `court_setup_routes.go` and `venue_routes.go` already wrap POST handlers with `idempotent(a, method, path, h)`; widen the condition to every write method. The walk test iterates every non-GET route.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18 (existing; no dependency, no migration).

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice50-patch-put-replay-design.md`

## Global Constraints
- No migration, role, grant, dependency, toolchain or architecture change; 24-hour window unchanged; no GET is wrapped.
- No commit, push or PR until the user asks (one commit "Phase 1 slice 50 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on); PR base is the slice 49 branch.
- Never print or commit `.env`; one DB-using test run at a time; `go test -p 1`; no password-like literals.
- Never claim a result without running and reading it; never `git checkout` a modified file (restore from a backup copy and `diff`).

## Review Focus
- A refused request (403 wrong function, 404 other organization) must store nothing: wrapper stays inside the guards.
- A failed edit (422 validation, 409 version conflict on a first attempt) is not stored; the corrected retry with the same key runs.
- Same key, different body (another `version`, another field) is 422 `IDEMPOTENCY_KEY_REUSED`, not a replay.
- The venue PATCH replay must not bump `version` twice: one audit event, version moved once.
- The hours PUT replay must leave exactly one window set for that date (no second `court_operating_hours` close/insert).

---

### Task 1: Widen the walk test (red)

**Files:** Modify `backend/internal/platform/httpapi/idempotent_integration_test.go`.

**Interfaces:** Consumes `isWrapped(method, path string) bool`. Produces: the walk test checks every route whose method is not GET/HEAD/OPTIONS.

- [ ] **Step 1:** In `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` replace the `r.Method != http.MethodPost` skip with a skip of GET, HEAD and OPTIONS; keep the `exempt` map and the `/api/v1/auth/` prefix skip; keep the count floor.
- [ ] **Step 2:** `go test -p 1 -count=1 -run TestIdempotent_EveryMutatingRouteIsWrappedOrExempt ./internal/platform/httpapi`. Expected: FAIL naming exactly `PATCH /api/v1/courts/:id`, `PUT /api/v1/courts/:id/operating-hours`, `PATCH /api/v1/venues/:id` (the error text must include the method).

### Task 2: Replay tests then wrap (TDD)

**Files:** Modify `court_setup_routes.go`, `venue_routes.go`; extend `idempotent_setup_integration_test.go`.

**Interfaces:** Consumes `writerWorld.sendK`, `replayed`, `keyReused`, `freshKey`, `newSetupWorld`, `newVenueWorld`, `venueWorld.audit`, `setupWorld.giveHours`. Produces: no new exported names.

- [ ] **Step 1: Write failing tests** `TestIdempotent_CourtEditAndHoursReplay` and `TestIdempotent_VenueEditReplay`: for each route, `replayed(...)` with the same key and body (court edit: effect = audit count `court.update` for the court; hours: effect = audit count `court.hours_replace`, plus the count of open-ended windows for the court equals the weekday set once; venue edit: effect = audit count `venue.edit`, and the version read after both calls is the first call's version); `keyReused` of each route with another route's key; a refused request (function-less staff) stores nothing (`storedCount` unchanged); a 422 body then a corrected body with the same key runs (replay header empty).
- [ ] **Step 2:** Run them. Expected: FAIL (second call differs, effect moved by 2 or a 409).
- [ ] **Step 3: Implement** in the two `add` helpers: wrap when the method is POST, PATCH or PUT (`h = idempotent(a, method, path, h)`), guards stay outside.
- [ ] **Step 4:** Run the new tests and the walk test. Expected: PASS.
- [ ] **Step 5:** Run the whole package and then `go test -p 1 -count=1 ./...`. Expected: failures only in tests that send different requests under one key or repeat a PATCH/PUT expecting a second effect; fix each with `freshKey(...)` or an inverted assertion and list it for the handoff. Expected end state: zero failures.
- [ ] **Step 6: Controls:** remove the wrap from the venue helper, then from the court helper (backup copy, run `TestIdempotent_`, expect the walk test and the family test to fail, restore, `diff`).

### Task 3: Contract, matrix, docs and gate

**Files:** `contracts/openapi/openapi-v1.json`, `docs/SECURITY/AUTHORIZATION_MATRIX.md`, `CHANGELOG.md`, `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`; create `CHANGE_RECORDS/2026-12-31-phase-1-slice-50-waiver-extension.md` (Extension 50) and `PHASE_1_SLICE_50_HANDOFF.md`.

- [ ] **Step 1:** Add the replay sentence and the `Idempotent-Replay` header (same text as the nine operations) to the three operations; run `go test -count=1 ./internal/contract`. Expected: PASS.
- [ ] **Step 2:** In the matrix replace the sentence "blackouts and fees still have no route" with what is true (blackout routes exist from slice 29; price rules have routes from slice 28; what still has no route is venue approve, reject and suspend).
- [ ] **Step 3:** `bash scripts/check.sh`. Expected: exit 0 (database at 0001 to 0028 matches this stack).
- [ ] **Step 4:** Write the docs (list the changed existing tests, limits: self-review only, stacked on an integration candidate); conflict-marker grep; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** spec coverage is Tasks 1 to 3 (wrap, widened walk test, contract, matrix sentence, listed test changes, controls). Signatures match slice 49's helpers. No migration.
