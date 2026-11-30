-- RLS tests for organizations (ADR-013 "Required verification"). Run by scripts/db-test.sh after migrations.
-- Any failed assertion raises an exception and the script exits non-zero. Synthetic data only.

\set ON_ERROR_STOP on
BEGIN;

-- Seed as the owner role (the local owner is a superuser so it bypasses RLS; rows are removed at ROLLBACK).
INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');

-- 1. The runtime roles must not be able to bypass RLS (checked from the catalog, not assumed).
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles
             WHERE rolname IN ('tennisone_app', 'tennisone_worker') AND (rolbypassrls OR rolsuper)) THEN
    RAISE EXCEPTION 'runtime role can bypass RLS or is superuser';
  END IF;
END $$;

SET LOCAL ROLE tennisone_app;

-- 2. With no tenant context set, no rows are visible.
DO $$
BEGIN
  IF (SELECT count(*) FROM organizations) <> 0 THEN
    RAISE EXCEPTION 'rows visible without tenant context';
  END IF;
END $$;

-- 3. With Club A in context, only Club A is visible.
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
BEGIN
  IF (SELECT count(*) FROM organizations) <> 1
     OR NOT EXISTS (SELECT 1 FROM organizations WHERE id = '11111111-1111-1111-1111-111111111111') THEN
    RAISE EXCEPTION 'tenant context did not isolate rows';
  END IF;
END $$;

-- 4. Updating another tenant's row affects zero rows.
DO $$
DECLARE n integer;
BEGIN
  UPDATE organizations SET display_name = 'hijacked' WHERE id = '22222222-2222-2222-2222-222222222222';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant update succeeded'; END IF;
END $$;

-- 5. Updating the row's own tenant works, but moving a row out of the tenant is rejected by WITH CHECK.
DO $$
DECLARE n integer;
BEGIN
  UPDATE organizations SET display_name = 'Club A renamed' WHERE id = '11111111-1111-1111-1111-111111111111';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own-tenant update failed'; END IF;
  BEGIN
    UPDATE organizations SET id = '33333333-3333-3333-3333-333333333333'
      WHERE id = '11111111-1111-1111-1111-111111111111';
    RAISE EXCEPTION 'update moving a row out of the tenant was allowed';
  EXCEPTION WHEN insufficient_privilege OR check_violation THEN
    NULL; -- expected: policy violation
  END;
END $$;

-- 6. Runtime role cannot insert (no INSERT policy or grant yet).
DO $$
BEGIN
  BEGIN
    INSERT INTO organizations (legal_name, display_name) VALUES ('x', 'x');
    RAISE EXCEPTION 'runtime role inserted an organization';
  EXCEPTION WHEN insufficient_privilege THEN
    NULL;
  END;
END $$;

-- 7. Runtime role cannot disable RLS or alter policies.
DO $$
BEGIN
  BEGIN
    EXECUTE 'ALTER TABLE organizations DISABLE ROW LEVEL SECURITY';
    RAISE EXCEPTION 'runtime role disabled RLS';
  EXCEPTION WHEN insufficient_privilege THEN
    NULL;
  END;
  BEGIN
    EXECUTE 'DROP POLICY organizations_select ON organizations';
    RAISE EXCEPTION 'runtime role dropped a policy';
  EXCEPTION WHEN insufficient_privilege THEN
    NULL;
  END;
END $$;

-- 8. The worker role sees only the organizations set for the job and cannot update.
RESET ROLE;
SET LOCAL ROLE tennisone_worker;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
BEGIN
  IF (SELECT count(*) FROM organizations) <> 1 THEN RAISE EXCEPTION 'worker context did not isolate rows'; END IF;
  BEGIN
    UPDATE organizations SET display_name = 'x';
    RAISE EXCEPTION 'worker role updated an organization';
  EXCEPTION WHEN insufficient_privilege THEN
    NULL;
  END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_organizations_test: all assertions passed'
