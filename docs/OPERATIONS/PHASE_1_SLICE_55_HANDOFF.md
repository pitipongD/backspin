# Phase 1 slice 55 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice55-definer-owner-check`, cut from `main` at `9fa5e63`. Its pull request targets `main`. No change record: no migration, function, role in the system, grant, policy or contract changed; one SQL test file added. Design and plan under `docs/superpowers/`.

## What was built
- `backend/tests/sql/definer_owner_rls_test.sql` (run by `scripts/db.sh test`): a temporary `NOBYPASSRLS` role, copies of `app.create_organization` and `app.orgs_with_due_holds` made from the real definitions and owned by it, called as the runtime roles; all of it rolled back, with a final check that no role or schema remains.
- `docs/OPERATIONS/PHASE_1_DEFINER_OWNER_RISK.md`: the observed outcomes, the production symptom, the two ways out of decision 1, what to ask a provider.
- One line in `CHANGELOG.md`.

## Verified by actual runs
- The test passes on the shared database (exit 0) and no role named `zz_slice55%` remains afterwards (0).
- Control a: creating the role with `BYPASSRLS` makes the file fail at "the temporary owner must be bound by row-level security". Control b: with `BYPASSRLS` and that check removed, the file fails at "the copy owned by an RLS-bound role created an organization". Both restored from a saved copy and `diff` showed no difference; the clean rerun exited 0.
- Observed outcomes (an exploratory run before the test was written, then asserted): `create_organization` copy: SQLSTATE `42501`; `orgs_with_due_holds` copy: no rows, no error.

## What was NOT done
The decision itself; any change to a function or migration; any check against a real hosting provider; a separate control for the silent-empty assertion; whether another path releases an expired hold if the sweep finds nothing (not examined).

## The one approval to know about
The test runs `CREATE ROLE` inside a transaction that rolls back; the owner approved that in chat before it was done. The role never persists and has no login.

## Gate
Recorded in the final message of the slice: `scripts/db.sh test` and `scripts/check.sh` results.
