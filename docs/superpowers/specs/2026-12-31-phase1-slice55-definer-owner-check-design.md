# Phase 1 slice 55: what the definer functions do when their owner is bound by row-level security (design)

**Status:** Approved by the owner in chat (three points below), 2026-12-31. Branch `phase1-slice55-definer-owner-check`, cut from `main` at `9fa5e63`. A SQL test and one document; no migration, function, code or contract change.

## Intent
Owner decision 1 of review package 5 (the production owner role of the definer functions, ADR-015) is deferred. The risk it hides is stated only in comments (migrations 0016 and 0028 and the header of `create_organization_test.sql`); every test runs as a superuser, so all of them are green and say nothing about it. This slice makes the failure visible and reproducible so the deferred decision is taken with evidence.

## Goals
1. `backend/tests/sql/definer_owner_rls_test.sql`: inside one transaction that rolls back, create a temporary role without `BYPASSRLS`, give it only what the check needs, run copies of the two function bodies (`app.create_organization` and `app.orgs_with_due_holds`) owned by that role, and assert how they fail (error code, and for `orgs_with_due_holds` whether it fails or silently returns no rows). The real functions are not altered.
2. `docs/OPERATIONS/PHASE_1_DEFINER_OWNER_RISK.md`: which functions are affected, what the test shows, what the production symptom would be, the two ways out of decision 1 (an owner with `BYPASSRLS`, or a function written to work under a narrow policy), and what to ask a database provider before choosing one.

## Non-goals
No change to any migration, function, role, grant or policy; the decision itself (still deferred); no claim about any specific provider; no fix.

## Approaches
- **A (chosen): a rollback-only test with a temporary role and copies of the function bodies.** Evidence without touching the real objects.
- **B: document only.** Cheap, but it stays a comment without evidence.
- **C: change the functions so they work under an RLS-bound owner.** That is the second way out of decision 1, a design task the owner deferred.

## Honest limits
The role is a stand-in made in the test database, not a provider's role; providers differ. The copies of the function bodies must be kept equal to the real ones (the test compares them with `pg_get_functiondef` so drift is caught, or says it could not). The test records an expected failure; if the provider allows `BYPASSRLS` nothing fails in production. Self-review only.

## Approval points (approved)
1. Scope: one new SQL test file and one document; no migration, function, code or decision changed; decision 1 stays deferred.
2. A temporary role without `BYPASSRLS` is created inside a transaction that rolls back; afterwards no role of that name remains (checked).
3. Delivery: branch from `main`, pull request base `main`; one commit only when the owner asks; run against the shared database without a reset.
