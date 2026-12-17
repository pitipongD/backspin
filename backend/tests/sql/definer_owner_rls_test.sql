-- Slice 55: what the two SECURITY DEFINER functions do when their owner is bound by row-level security
-- (owner decision 1 of review package 5, ADR-015, migrations 0016 and 0028). Run by scripts/db.sh test.
-- Every other test runs with a superuser owner, which bypasses row-level security, so none of them shows this.
-- Here a temporary NOLOGIN, NOBYPASSRLS role owns copies of the two functions (made from the real definitions at run
-- time, so they cannot drift) and the copies are called as the runtime roles. The real functions are not touched.
-- This is a stand-in made in the test database, not a hosting provider's role. Synthetic data only; everything,
-- including the role, rolls back (the last statement checks that no role of the temporary name remains).

\set ON_ERROR_STOP on
BEGIN;

-- If the role cannot be created, ON_ERROR_STOP fails the file: this test never skips.
CREATE ROLE zz_slice55_owner NOLOGIN NOSUPERUSER NOBYPASSRLS;
CREATE SCHEMA zz_slice55 AUTHORIZATION zz_slice55_owner;
GRANT USAGE ON SCHEMA zz_slice55 TO backspin_app, backspin_worker;
-- Table privileges only: row-level security still applies to this role, as it would to an owner bound by it.
GRANT SELECT ON users, court_occupancy TO zz_slice55_owner;
GRANT SELECT, INSERT ON organizations, memberships TO zz_slice55_owner;

DO $$
DECLARE d text;
BEGIN
  d := pg_get_functiondef('app.create_organization(uuid,text,text,integer)'::regprocedure);
  EXECUTE replace(d, 'app.create_organization', 'zz_slice55.create_organization');
  ALTER FUNCTION zz_slice55.create_organization(uuid,text,text,integer) OWNER TO zz_slice55_owner;
  REVOKE ALL ON FUNCTION zz_slice55.create_organization(uuid,text,text,integer) FROM PUBLIC;
  GRANT EXECUTE ON FUNCTION zz_slice55.create_organization(uuid,text,text,integer) TO backspin_app;

  d := pg_get_functiondef('app.orgs_with_due_holds(timestamptz)'::regprocedure);
  EXECUTE replace(d, 'app.orgs_with_due_holds', 'zz_slice55.orgs_with_due_holds');
  ALTER FUNCTION zz_slice55.orgs_with_due_holds(timestamptz) OWNER TO zz_slice55_owner;
  REVOKE ALL ON FUNCTION zz_slice55.orgs_with_due_holds(timestamptz) FROM PUBLIC;
  GRANT EXECUTE ON FUNCTION zz_slice55.orgs_with_due_holds(timestamptz) TO backspin_worker;
END $$;

-- 0. The copies are the real definitions with another schema and owner: same body, same security mode.
DO $$
BEGIN
  IF (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
       WHERE n.nspname = 'zz_slice55' AND p.prosecdef AND p.proowner = 'zz_slice55_owner'::regrole) <> 2 THEN
    RAISE EXCEPTION 'the two copies must be SECURITY DEFINER and owned by the temporary role';
  END IF;
  IF (SELECT rolbypassrls OR rolsuper FROM pg_roles WHERE rolname = 'zz_slice55_owner') THEN
    RAISE EXCEPTION 'the temporary owner must be bound by row-level security';
  END IF;
  IF (SELECT p1.prosrc FROM pg_proc p1 WHERE p1.oid = 'app.create_organization(uuid,text,text,integer)'::regprocedure)
     IS DISTINCT FROM
     (SELECT p2.prosrc FROM pg_proc p2 WHERE p2.oid = 'zz_slice55.create_organization(uuid,text,text,integer)'::regprocedure) THEN
    RAISE EXCEPTION 'copy of create_organization differs from the real body';
  END IF;
  IF (SELECT p1.prosrc FROM pg_proc p1 WHERE p1.oid = 'app.orgs_with_due_holds(timestamptz)'::regprocedure)
     IS DISTINCT FROM
     (SELECT p2.prosrc FROM pg_proc p2 WHERE p2.oid = 'zz_slice55.orgs_with_due_holds(timestamptz)'::regprocedure) THEN
    RAISE EXCEPTION 'copy of orgs_with_due_holds differs from the real body';
  END IF;
END $$;

INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES
  ('c5500000-0000-0000-0000-000000000001', 'zz55@example.com', now(), 'pbkdf2-sha256$1$a$b');
INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-1111111155aa', 'Z55 Existing Co', 'Z55 Existing');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-0000000055aa', '11111111-1111-1111-1111-1111111155aa', 'V', 'Asia/Bangkok', 'published');
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-0000000055aa', 'a1000000-0000-0000-0000-0000000055aa', '11111111-1111-1111-1111-1111111155aa', 'C1', 'active');
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at) VALUES
  ('a2000000-0000-0000-0000-0000000055aa', '11111111-1111-1111-1111-1111111155aa', 'booking',
   'a6000000-0000-0000-0000-0000000055aa', tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00'), now() - interval '1 hour');

-- 1. create_organization: with the real owner it works; with an owner bound by row-level security it is refused.
--    Observed: SQLSTATE 42501, new row violates row-level security policy for table "organizations", and nothing is created.
SET LOCAL ROLE backspin_app;
DO $$
DECLARE code text;
BEGIN
  BEGIN
    PERFORM * FROM zz_slice55.create_organization('c5500000-0000-0000-0000-000000000001', 'Z55 Copy Co', 'Z55 Copy', 2);
    RAISE EXCEPTION 'the copy owned by an RLS-bound role created an organization';
  EXCEPTION WHEN insufficient_privilege THEN code := SQLSTATE;
  END;
  IF code IS DISTINCT FROM '42501' THEN RAISE EXCEPTION 'expected SQLSTATE 42501, got %', code; END IF;
  PERFORM * FROM app.create_organization('c5500000-0000-0000-0000-000000000001', 'Z55 Real Co', 'Z55 Real', 2);
END $$;
RESET ROLE;
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM organizations WHERE legal_name = 'Z55 Copy Co') THEN
    RAISE EXCEPTION 'the refused call left an organization behind';
  END IF;
  IF (SELECT count(*) FROM organizations WHERE legal_name = 'Z55 Real Co') <> 1 THEN
    RAISE EXCEPTION 'the real function should have created exactly one organization';
  END IF;
END $$;

-- 2. orgs_with_due_holds: with the real owner the worker finds the organization with an expired hold; with an owner
--    bound by row-level security the same call returns no rows and no error. This is the silent one: the sweep that
--    expires holds would simply find nothing to do.
SET LOCAL ROLE backspin_worker;
DO $$
BEGIN
  IF (SELECT count(*) FROM app.orgs_with_due_holds(now())) <> 1 THEN
    RAISE EXCEPTION 'the real function should find the one organization with an expired hold';
  END IF;
  IF (SELECT count(*) FROM zz_slice55.orgs_with_due_holds(now())) <> 0 THEN
    RAISE EXCEPTION 'the copy owned by an RLS-bound role should find nothing (silently)';
  END IF;
END $$;
RESET ROLE;

ROLLBACK;

-- The temporary role is gone with the rollback. A leftover would fail this file.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname LIKE 'zz_slice55%') THEN
    RAISE EXCEPTION 'a temporary role was left behind';
  END IF;
  IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'zz_slice55') THEN
    RAISE EXCEPTION 'the temporary schema was left behind';
  END IF;
END $$;
