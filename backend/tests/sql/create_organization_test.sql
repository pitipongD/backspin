-- Slice 44: app.create_organization is the only way the runtime role creates an organization (SECURITY DEFINER; the
-- table keeps no INSERT grant). Run by scripts/db-test.sh after migrations. Synthetic data only; everything rolls back.
-- The local owner is a superuser, so the function's inserts bypass row-level security here; with an owner bound by
-- RLS the function would fail (see the migration comment). The function takes the user id as a parameter, so this
-- file shows what the SQL layer does and does not prevent: it does not stop a caller passing another user's id.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES
  ('c4400000-0000-0000-0000-000000000001', 'co1@example.com', now(), 'pbkdf2-sha256$1$a$b'),
  ('c4400000-0000-0000-0000-000000000002', 'co2@example.com', now(), 'pbkdf2-sha256$1$a$b'),
  ('c4400000-0000-0000-0000-000000000003', 'co3@example.com', now(), 'pbkdf2-sha256$1$a$b');
UPDATE users SET status = 'disabled' WHERE id = 'c4400000-0000-0000-0000-000000000003';

SET LOCAL ROLE backspin_app;

-- 1. The runtime role cannot insert into organizations directly (no grant, no policy).
DO $$
BEGIN
  BEGIN
    INSERT INTO organizations (legal_name, display_name) VALUES ('Direct Co', 'Direct');
    RAISE EXCEPTION 'direct insert into organizations was allowed';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
END $$;

-- 2. The function makes one organization and exactly one active owner membership for the user.
CREATE TEMP TABLE made AS
  SELECT * FROM app.create_organization('c4400000-0000-0000-0000-000000000001', '  Club One Co ', ' Club One ', 2);
GRANT SELECT ON made TO backspin_app;
DO $$
DECLARE o uuid; m uuid; n integer;
BEGIN
  SELECT organization_id, membership_id INTO o, m FROM made;
  -- read the rows back as the owner, because the app role has no tenant context here
  RESET ROLE;
  SELECT count(*) INTO n FROM organizations WHERE id = o AND legal_name = 'Club One Co' AND display_name = 'Club One' AND version = 1;
  IF n <> 1 THEN RAISE EXCEPTION 'organization not made as expected'; END IF;
  SELECT count(*) INTO n FROM memberships
   WHERE id = m AND organization_id = o AND user_id = 'c4400000-0000-0000-0000-000000000001' AND role = 'owner'
     AND status = 'active' AND venue_id IS NULL AND cardinality(functions) = 0 AND expires_at IS NULL
     AND granted_by = 'c4400000-0000-0000-0000-000000000001';
  IF n <> 1 THEN RAISE EXCEPTION 'owner membership not made as expected'; END IF;
  SELECT count(*) INTO n FROM memberships WHERE organization_id = o;
  IF n <> 1 THEN RAISE EXCEPTION 'organization has % memberships, want 1', n; END IF;
END $$;

SET LOCAL ROLE backspin_app;

-- 3. Blank names, an unknown user and a disabled user are refused with invalid_parameter_value.
DO $$
DECLARE tries text[][] := ARRAY[
  ['c4400000-0000-0000-0000-000000000001', '   ', 'x'],
  ['c4400000-0000-0000-0000-000000000001', 'x', ''],
  ['c4400000-0000-0000-0000-0000000000ff', 'x', 'x'],
  ['c4400000-0000-0000-0000-000000000003', 'x', 'x']];
  i integer;
BEGIN
  FOR i IN 1 .. array_length(tries, 1) LOOP
    BEGIN
      PERFORM app.create_organization(tries[i][1]::uuid, tries[i][2], tries[i][3], 5);
      RAISE EXCEPTION 'case % was allowed', i;
    EXCEPTION WHEN invalid_parameter_value THEN NULL;
    END;
  END LOOP;
END $$;

-- 4. The limit: user 1 owns one, may make one more with a limit of 2, and then is refused; user 2 is unaffected.
DO $$
BEGIN
  PERFORM app.create_organization('c4400000-0000-0000-0000-000000000001', 'Club Two Co', 'Club Two', 2);
  BEGIN
    PERFORM app.create_organization('c4400000-0000-0000-0000-000000000001', 'Club Three Co', 'Club Three', 2);
    RAISE EXCEPTION 'the third organization was allowed';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM <> 'organization_limit_reached' THEN RAISE; END IF;
  END;
  PERFORM app.create_organization('c4400000-0000-0000-0000-000000000002', 'Other Co', 'Other', 2);
END $$;

-- 5. Negative control: the runtime role has EXECUTE on the function and nothing else; the worker and customer roles
-- have no EXECUTE.
RESET ROLE;
DO $$
BEGIN
  IF has_function_privilege('backspin_worker', 'app.create_organization(uuid,text,text,integer)', 'EXECUTE')
     OR has_function_privilege('backspin_customer', 'app.create_organization(uuid,text,text,integer)', 'EXECUTE') THEN
    RAISE EXCEPTION 'worker or customer role can execute the function';
  END IF;
  IF NOT has_function_privilege('backspin_app', 'app.create_organization(uuid,text,text,integer)', 'EXECUTE') THEN
    RAISE EXCEPTION 'runtime role cannot execute the function';
  END IF;
  IF has_table_privilege('backspin_app', 'organizations', 'INSERT') THEN
    RAISE EXCEPTION 'runtime role has INSERT on organizations';
  END IF;
END $$;

ROLLBACK;
