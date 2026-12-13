-- RLS and constraint tests for venues, venue_policies, courts and court_operating_hours (ADR-013, BR-002).
-- Synthetic data only; everything is rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'Same Name', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'Same Name', 'Asia/Bangkok', 'published');
INSERT INTO venue_policies (venue_id, organization_id, slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 60, 10, 900, 0),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 60, 10, 900, 0);
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'Court 1', 'active'),
  ('b2000000-0000-0000-0000-000000000001', 'b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'Court 1', 'active');
INSERT INTO court_operating_hours (court_id, organization_id, weekday, local_open, local_close, effective_from) VALUES
  ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 1, '06:00', '22:00', '2026-01-01'),
  ('b2000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 1, '06:00', '22:00', '2026-01-01');

-- 1. Constraints (checked as the owner): composite FK, status sets, hour windows, policy values.
DO $$
BEGIN
  BEGIN
    INSERT INTO courts (venue_id, organization_id, name, status)
      VALUES ('a1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'Forged', 'draft');
    RAISE EXCEPTION 'court with a venue of another organization was accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    INSERT INTO courts (venue_id, organization_id, name, status)
      VALUES ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'Bad', 'bogus');
    RAISE EXCEPTION 'unknown court status accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO venues (organization_id, name, timezone, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'Bad', 'Asia/Bangkok', 'bogus');
    RAISE EXCEPTION 'unknown venue status accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO court_operating_hours (court_id, organization_id, weekday, local_open, local_close, effective_from)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 2, '22:00', '06:00', '2026-01-01');
    RAISE EXCEPTION 'inverted hours accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO court_operating_hours (court_id, organization_id, weekday, local_open, local_close, effective_from)
      VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 9, '06:00', '22:00', '2026-01-01');
    RAISE EXCEPTION 'weekday 9 accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO venue_policies (venue_id, organization_id, slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes)
      VALUES ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 0, 10, 900, 0);
    RAISE EXCEPTION 'zero slot minutes accepted';
  EXCEPTION WHEN check_violation OR unique_violation THEN NULL; END;
END $$;

SET LOCAL ROLE backspin_app;

-- 2. No tenant context: nothing visible.
DO $$
BEGIN
  IF (SELECT count(*) FROM venues) + (SELECT count(*) FROM courts) + (SELECT count(*) FROM court_operating_hours)
     + (SELECT count(*) FROM venue_policies) <> 0 THEN
    RAISE EXCEPTION 'rows visible without tenant context';
  END IF;
END $$;

-- 3. Club A context: only Club A rows, in every table, even with identical names.
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
BEGIN
  IF (SELECT count(*) FROM venues) <> 1 OR (SELECT count(*) FROM courts) <> 1
     OR (SELECT count(*) FROM court_operating_hours) <> 1 OR (SELECT count(*) FROM venue_policies) <> 1 THEN
    RAISE EXCEPTION 'tenant context did not isolate rows';
  END IF;
END $$;

-- 4. Cross-tenant insert and update fail closed.
DO $$
DECLARE n integer;
BEGIN
  BEGIN
    INSERT INTO venues (organization_id, name, timezone, status)
      VALUES ('22222222-2222-2222-2222-222222222222', 'Hijack', 'Asia/Bangkok', 'draft');
    RAISE EXCEPTION 'cross-tenant venue insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  UPDATE courts SET name = 'hijacked' WHERE id = 'b2000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant court update succeeded'; END IF;
END $$;

-- 5. Own-tenant insert works; runtime role has no DELETE.
DO $$
BEGIN
  INSERT INTO courts (venue_id, organization_id, name, status)
    VALUES ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'Court 2', 'draft');
  BEGIN
    DELETE FROM courts;
    RAISE EXCEPTION 'runtime role deleted courts';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 6. Worker is read-only.
RESET ROLE;
SET LOCAL ROLE backspin_worker;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
BEGIN
  IF (SELECT count(*) FROM courts) <> 1 THEN RAISE EXCEPTION 'worker context did not isolate courts'; END IF;
  BEGIN
    UPDATE courts SET name = 'x';
    RAISE EXCEPTION 'worker updated a court';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_venues_courts_test: all assertions passed'
