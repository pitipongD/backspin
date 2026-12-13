-- court_occupancy: exclusion constraint, half-open adjacency, RLS and privileges (ADR-014, ADR-013, T1-AC-015/018).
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
  ('a2000000-0000-0000-0000-000000000002', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C2', 'active'),
  ('b2000000-0000-0000-0000-000000000001', 'b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'C1', 'active');

-- 1. Constraint behaviour (as owner).
DO $$
BEGIN
  INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
    VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking',
            'c0000000-0000-0000-0000-000000000001', tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00', '[)'));
  -- adjacent (starts exactly when the first ends) is allowed
  INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
    VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking',
            'c0000000-0000-0000-0000-000000000002', tstzrange('2026-12-20 04:00+00', '2026-12-20 05:00+00', '[)'));
  -- same time on another court is allowed
  INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
    VALUES ('a2000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'booking',
            'c0000000-0000-0000-0000-000000000003', tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00', '[)'));
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'blackout',
              'c0000000-0000-0000-0000-000000000004', tstzrange('2026-12-20 03:30+00', '2026-12-20 04:30+00', '[)'));
    RAISE EXCEPTION 'overlapping occupancy accepted';
  EXCEPTION WHEN exclusion_violation THEN NULL; END;
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking',
              'c0000000-0000-0000-0000-000000000001', tstzrange('2026-12-21 03:00+00', '2026-12-21 04:00+00', '[)'));
    RAISE EXCEPTION 'second occupancy row for one booking accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'bogus',
              'c0000000-0000-0000-0000-000000000005', tstzrange('2026-12-22 03:00+00', '2026-12-22 04:00+00', '[)'));
    RAISE EXCEPTION 'unknown source type accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking',
              'c0000000-0000-0000-0000-000000000006', tstzrange('2026-12-22 04:00+00', '2026-12-22 03:00+00', '[)'));
    RAISE EXCEPTION 'inverted range accepted';
  EXCEPTION WHEN data_exception OR check_violation THEN NULL; END;
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('a2000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'booking',
              'c0000000-0000-0000-0000-000000000007', tstzrange('2026-12-23 03:00+00', '2026-12-23 04:00+00', '[)'));
    RAISE EXCEPTION 'occupancy under another organization accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $$;

SET LOCAL ROLE backspin_app;

-- 2. No context: nothing visible; Club A context: only Club A rows.
DO $$ BEGIN
  IF (SELECT count(*) FROM court_occupancy) <> 0 THEN RAISE EXCEPTION 'rows visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$ BEGIN
  IF (SELECT count(*) FROM court_occupancy) <> 3 THEN RAISE EXCEPTION 'tenant context did not isolate occupancy'; END IF;
END $$;

-- 3. Runtime role: cross-tenant insert refused, own insert and delete allowed, UPDATE denied (rows are never edited).
DO $$
DECLARE n integer;
BEGIN
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('b2000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'booking',
              'c0000000-0000-0000-0000-000000000008', tstzrange('2026-12-24 03:00+00', '2026-12-24 04:00+00', '[)'));
    RAISE EXCEPTION 'cross-tenant occupancy insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at)
    VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking',
            'c0000000-0000-0000-0000-000000000009', tstzrange('2026-12-25 03:00+00', '2026-12-25 04:00+00', '[)'), now());
  -- Slice 2: the runtime role may clear hold_expires_at (confirmation) and nothing else.
  UPDATE court_occupancy SET hold_expires_at = NULL WHERE source_id = 'c0000000-0000-0000-0000-000000000009';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'runtime role could not clear hold_expires_at'; END IF;
  UPDATE court_occupancy SET hold_expires_at = NULL WHERE court_id = 'b2000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant occupancy update succeeded'; END IF;
  BEGIN
    UPDATE court_occupancy SET during = tstzrange('2026-12-26 03:00+00', '2026-12-26 04:00+00', '[)');
    RAISE EXCEPTION 'runtime role moved an occupancy interval';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN
    UPDATE court_occupancy SET source_id = gen_random_uuid();
    RAISE EXCEPTION 'runtime role re-pointed an occupancy row';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  DELETE FROM court_occupancy WHERE source_id = 'c0000000-0000-0000-0000-000000000009';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own occupancy delete failed'; END IF;
  DELETE FROM court_occupancy WHERE court_id = 'b2000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant occupancy delete succeeded'; END IF;
END $$;

-- 4. Worker: reads and deletes (expiry cleanup) inside its context, cannot insert or update.
RESET ROLE;
SET LOCAL ROLE backspin_worker;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM court_occupancy) <> 3 THEN RAISE EXCEPTION 'worker context did not isolate occupancy'; END IF;
  BEGIN
    INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking',
              'c0000000-0000-0000-0000-00000000000a', tstzrange('2026-12-26 03:00+00', '2026-12-26 04:00+00', '[)'));
    RAISE EXCEPTION 'worker inserted occupancy';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN
    UPDATE court_occupancy SET hold_expires_at = NULL;
    RAISE EXCEPTION 'worker updated occupancy';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  DELETE FROM court_occupancy WHERE source_id = 'c0000000-0000-0000-0000-000000000003';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'worker could not delete occupancy'; END IF;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'occupancy_privileges_test: all assertions passed'
