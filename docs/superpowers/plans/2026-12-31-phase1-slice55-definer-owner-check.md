# Phase 1 Slice 55: Definer Owner Check Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A rollback-only SQL test that shows how `app.create_organization` and `app.orgs_with_due_holds` behave when their owner is bound by row-level security, and a document that records it.

**Architecture:** One SQL file run by the existing `scripts/db.sh test` loop (each file in `backend/tests/sql/` is piped to `psql` as the database owner). Inside `BEGIN; ... ROLLBACK;` create a temporary `NOBYPASSRLS` role, recreate each function body under a different schema name owned by that role, call it as `backspin_app` or `backspin_worker`, and assert the outcome.

**Tech Stack:** PostgreSQL 18 SQL and PL/pgSQL, bash. No dependency, no Go change.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice55-definer-owner-check-design.md`

## Global Constraints
- No change to any migration, function, role, grant or policy that exists; the test makes and drops its own temporary role and objects inside a transaction that ends in `ROLLBACK`; synthetic data only; never print `.env`.
- Only one DB-using run at a time (shared database); no database reset.
- Commit and push only when the user asks (one commit "Phase 1 slice 55 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on; PR base `main`).
- A control: weaken the test (give the temporary role `BYPASSRLS`) and show it flips, then restore and `diff`.
- No password-like literals in the test; the temporary role is `NOLOGIN`.

## Review Focus
- If the role cannot be created inside the transaction (permissions), the test must fail loudly, not skip.
- After a normal run and after a failed run (`ON_ERROR_STOP`), no role of the temporary name may remain (`SELECT count(*) FROM pg_roles WHERE rolname LIKE 'zz_slice55%'` is 0).
- The copies of the function bodies must equal the real ones: compare the body text of each real function (`pg_get_functiondef`) with the text the test uses and fail on drift.
- The result must be recorded as observed (which error, or silent empty result), not as predicted.

---

### Task 1: The test

**Files:** Create `backend/tests/sql/definer_owner_rls_test.sql`.

**Interfaces:** Consumes `app.create_organization(uuid, text, text, integer)` (0028) and `app.orgs_with_due_holds()` (0016); produces nothing later tasks depend on except the observed outcomes for the document.

- [ ] **Step 1:** Read both migrations and `scheduled_jobs_test.sql` to learn the exact signatures, grants and how `orgs_with_due_holds` is called; write down the observed behaviour as a comment-free list for the document.
- [ ] **Step 2:** Write the test: a `DO` block that fails if the temporary role cannot be made; the role `zz_slice55_owner NOLOGIN NOBYPASSRLS` owning copies `zz_slice55.create_organization` and `zz_slice55.orgs_with_due_holds` created from the real bodies (taken from `pg_get_functiondef`, owner and schema replaced, so no drift is possible); calls as `backspin_app` / `backspin_worker`; asserts (a) `create_organization` copy raises an RLS violation (`insufficient_privilege` or `new row violates row-level security policy`) and creates no organization, (b) the `orgs_with_due_holds` copy returns no rows even when due holds exist (silent), and (c) the real functions still succeed for the same data as the superuser owner. Ends with `ROLLBACK`.
- [ ] **Step 3:** Run: `bash scripts/db.sh psql < backend/tests/sql/definer_owner_rls_test.sql`. Expected: exits 0 and prints no failure; then `bash scripts/db.sh psql -c "SELECT count(*) FROM pg_roles WHERE rolname LIKE 'zz_slice55%'"` prints 0.
- [ ] **Step 4:** Control: change the temporary role to `BYPASSRLS`, rerun. Expected: the test fails at assertions (a) and (b). Restore from the saved copy and `diff` the file against the copy.

### Task 2: The document and gate

**Files:** Create `docs/OPERATIONS/PHASE_1_DEFINER_OWNER_RISK.md` and `docs/OPERATIONS/PHASE_1_SLICE_55_HANDOFF.md`. Add one line under Unreleased in `CHANGELOG.md` only if the test counts as a change to the test suite (it does: one line).

- [ ] **Step 1:** Write the risk document from the observed outcomes (which functions, what the test shows, production symptom, the two ways out, what to ask a provider) and the handoff with limits.
- [ ] **Step 2:** Gate: `bash scripts/db.sh test` (all SQL files, expect exit 0), `bash scripts/check.sh` (expect exit 0 on this `main`-based branch), `git diff --name-only main` lists only the test, documents and `CHANGELOG.md`, no role left, conflict-marker grep; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** spec goals 1 and 2 map to Tasks 1 and 2. The one risk is that creating copies via `pg_get_functiondef` text replacement is fragile; if so, write the bodies by hand and compare them to the real definitions in a drift check, and say so in the handoff.
