-- Slice 29: a blackout can be lifted once, by recording who lifted it and why; nothing else of a blackout may change
-- and nobody deletes one (migration 0023). The runtime role gets a column grant on the three lift columns only.
-- Synthetic data only; rolled back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'V', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'V', 'Asia/Bangkok', 'published');
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C1', 'active'),
  ('b2000000-0000-0000-0000-000000000001', 'b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'C1', 'active');
INSERT INTO court_blackouts (id, court_id, organization_id, during, reason) VALUES
  ('a4000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', tstzrange('2027-01-10 03:00+00', '2027-01-10 05:00+00', '[)'), 'resurfacing'),
  ('a4000000-0000-0000-0000-000000000002', 'a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', tstzrange('2027-01-11 03:00+00', '2027-01-11 05:00+00', '[)'), 'rain'),
  ('b4000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', tstzrange('2027-01-10 03:00+00', '2027-01-10 05:00+00', '[)'), 'other club');

-- Active blackouts have the three lift columns null.
DO $$ BEGIN
  IF (SELECT count(*) FROM court_blackouts WHERE lifted_at IS NOT NULL OR lifted_by IS NOT NULL OR lift_reason IS NOT NULL) <> 0 THEN
    RAISE EXCEPTION 'a new blackout is not active';
  END IF;
END $$;

-- The grant itself, independent of the trigger: three columns for the runtime role, no delete, nothing for others.
DO $$
DECLARE c text;
BEGIN
  FOREACH c IN ARRAY ARRAY['lifted_at', 'lifted_by', 'lift_reason'] LOOP
    IF NOT has_column_privilege('backspin_app', 'court_blackouts', c, 'UPDATE') THEN RAISE EXCEPTION 'backspin_app cannot update %', c; END IF;
  END LOOP;
  FOREACH c IN ARRAY ARRAY['id', 'court_id', 'organization_id', 'during', 'reason', 'created_at'] LOOP
    IF has_column_privilege('backspin_app', 'court_blackouts', c, 'UPDATE') THEN RAISE EXCEPTION 'backspin_app can update %', c; END IF;
  END LOOP;
  IF has_table_privilege('backspin_app', 'court_blackouts', 'DELETE') THEN RAISE EXCEPTION 'backspin_app can delete blackouts'; END IF;
  IF has_any_column_privilege('backspin_worker', 'court_blackouts', 'UPDATE') OR has_any_column_privilege('backspin_customer', 'court_blackouts', 'UPDATE') THEN
    RAISE EXCEPTION 'another role can update blackouts';
  END IF;
END $$;

SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';

-- 1. The lift: all three columns, once.
UPDATE court_blackouts SET lifted_at = now(), lifted_by = 'c0000000-0000-0000-0000-000000000009', lift_reason = 'dates were wrong'
  WHERE id = 'a4000000-0000-0000-0000-000000000001';
DO $$ BEGIN
  IF (SELECT lifted_at IS NULL OR lift_reason <> 'dates were wrong' FROM court_blackouts WHERE id = 'a4000000-0000-0000-0000-000000000001') THEN
    RAISE EXCEPTION 'the lift was not recorded';
  END IF;
END $$;

-- 2. Everything else is refused (an error, not a silent no-op). Each statement runs in its own block.
DO $$
DECLARE failed boolean; n integer;
BEGIN
  failed := false; BEGIN
    UPDATE court_blackouts SET lifted_at = now(), lifted_by = 'c0000000-0000-0000-0000-000000000009', lift_reason = 'again' WHERE id = 'a4000000-0000-0000-0000-000000000001';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'a second lift was accepted'; END IF;

  failed := false; BEGIN
    UPDATE court_blackouts SET lifted_at = NULL, lifted_by = NULL, lift_reason = NULL WHERE id = 'a4000000-0000-0000-0000-000000000001';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'a lift was undone'; END IF;

  failed := false; BEGIN
    UPDATE court_blackouts SET reason = 'edited' WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'reason was edited'; END IF;

  failed := false; BEGIN
    UPDATE court_blackouts SET during = tstzrange('2027-02-01 03:00+00', '2027-02-01 05:00+00', '[)') WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'the interval was edited'; END IF;

  failed := false; BEGIN
    UPDATE court_blackouts SET court_id = 'a2000000-0000-0000-0000-000000000001', organization_id = '22222222-2222-2222-2222-222222222222' WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'court or organization was edited'; END IF;

  failed := false; BEGIN
    UPDATE court_blackouts SET lifted_at = now() WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'a lift with only the time was accepted'; END IF;

  failed := false; BEGIN
    UPDATE court_blackouts SET lifted_at = now(), lifted_by = 'c0000000-0000-0000-0000-000000000009', lift_reason = '   ' WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'a lift with a blank reason was accepted'; END IF;

  failed := false; BEGIN
    DELETE FROM court_blackouts WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN OTHERS THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'a blackout was deleted'; END IF;

  -- 3. Another organization's blackout is invisible: the update changes nothing.
  UPDATE court_blackouts SET lifted_at = now(), lifted_by = 'c0000000-0000-0000-0000-000000000009', lift_reason = 'cross tenant'
    WHERE id = 'b4000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'a blackout of another organization was lifted'; END IF;
END $$;

-- The refused statements changed nothing.
DO $$ BEGIN
  IF (SELECT reason FROM court_blackouts WHERE id = 'a4000000-0000-0000-0000-000000000002') <> 'rain'
     OR (SELECT lifted_at FROM court_blackouts WHERE id = 'a4000000-0000-0000-0000-000000000002') IS NOT NULL THEN
    RAISE EXCEPTION 'a refused update left a change behind';
  END IF;
END $$;
RESET ROLE;

-- 4. The worker and the customer role may not lift.
SET LOCAL ROLE backspin_worker;
DO $$
DECLARE failed boolean;
BEGIN
  failed := false; BEGIN
    UPDATE court_blackouts SET lifted_at = now(), lifted_by = 'c0000000-0000-0000-0000-000000000009', lift_reason = 'worker' WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN insufficient_privilege THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'the worker role lifted a blackout'; END IF;
END $$;
RESET ROLE;
SET LOCAL ROLE backspin_customer;
DO $$
DECLARE failed boolean;
BEGIN
  failed := false; BEGIN
    UPDATE court_blackouts SET lifted_at = now(), lifted_by = 'c0000000-0000-0000-0000-000000000009', lift_reason = 'customer' WHERE id = 'a4000000-0000-0000-0000-000000000002';
  EXCEPTION WHEN insufficient_privilege THEN failed := true; END;
  IF NOT failed THEN RAISE EXCEPTION 'the customer role lifted a blackout'; END IF;
END $$;
RESET ROLE;

ROLLBACK;
\echo 'rls_court_blackouts_test: all assertions passed'
