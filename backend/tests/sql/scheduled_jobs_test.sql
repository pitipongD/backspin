-- Slice 9: scheduled jobs, the due-hold organization function and the worker's booking_events insert
-- (ADR-007 item 6, ADR-013, ADR-014 item 8). Synthetic data only; rolled back.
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
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency) VALUES
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-21 03:00+00', '2026-12-21 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 30000, 'THB');
-- Org A: one expired hold. Org B: one live hold and one confirmed-style row (no expiry).
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at) VALUES
  ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking', 'a6000000-0000-0000-0000-000000000001',
   tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00'), now() - interval '1 hour'),
  ('b2000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'booking', 'b6000000-0000-0000-0000-000000000001',
   tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00'), now() + interval '1 hour'),
  ('b2000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'booking', 'b6000000-0000-0000-0000-000000000002',
   tstzrange('2026-12-21 03:00+00', '2026-12-21 04:00+00'), NULL);

-- 1. The API role has no access to scheduled_jobs and cannot call the function.
SET LOCAL ROLE backspin_app;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM scheduled_jobs; RAISE EXCEPTION 'app role read scheduled_jobs';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE scheduled_jobs SET next_run_at = now(); RAISE EXCEPTION 'app role updated scheduled_jobs';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO scheduled_jobs (name, interval_seconds, next_run_at) VALUES ('x', 1, now()); RAISE EXCEPTION 'app role inserted a job';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM scheduled_jobs; RAISE EXCEPTION 'app role deleted a job';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM app.orgs_with_due_holds(now()); RAISE EXCEPTION 'app role called the sweep function';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 2. The worker role reads and updates jobs, cannot insert or delete, and finds the seed row.
SET LOCAL ROLE backspin_worker;
DO $$
BEGIN
  IF (SELECT interval_seconds FROM scheduled_jobs WHERE name = 'booking.expire_due') IS DISTINCT FROM 30 THEN
    RAISE EXCEPTION 'seed job booking.expire_due missing or not 30 seconds';
  END IF;
  UPDATE scheduled_jobs SET lock_token = lock_token WHERE name = 'booking.expire_due';
  BEGIN INSERT INTO scheduled_jobs (name, interval_seconds, next_run_at) VALUES ('x', 1, now()); RAISE EXCEPTION 'worker inserted a job';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM scheduled_jobs; RAISE EXCEPTION 'worker deleted a job';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 3. The function returns organization ids only, and only for organizations with an expired hold.
DO $$
DECLARE ids uuid[];
BEGIN
  SELECT array_agg(f) INTO ids FROM app.orgs_with_due_holds(now()) f;
  IF ids IS DISTINCT FROM ARRAY['11111111-1111-1111-1111-111111111111'::uuid] THEN
    RAISE EXCEPTION 'due organizations wrong: %', ids;
  END IF;
  IF (SELECT count(*) FROM app.orgs_with_due_holds(now() - interval '1 day')) <> 0 THEN
    RAISE EXCEPTION 'a day earlier nothing is due';
  END IF;
  IF (SELECT count(*) FROM app.orgs_with_due_holds(now() + interval '2 hours')) <> 2 THEN
    RAISE EXCEPTION 'two hours later both organizations are due, the NULL-expiry row never';
  END IF;
  -- Without tenant context the worker still sees no tenant rows.
  IF (SELECT count(*) FROM court_occupancy) <> 0 OR (SELECT count(*) FROM bookings) <> 0 THEN
    RAISE EXCEPTION 'worker saw tenant rows without a tenant context';
  END IF;
END $$;
RESET ROLE;
DO $$
BEGIN
  IF (SELECT pg_typeof(app.orgs_with_due_holds(now())) ) <> 'uuid'::regtype THEN RAISE EXCEPTION 'function must return uuid'; END IF;
  IF NOT (SELECT prosecdef FROM pg_proc WHERE oid = 'app.orgs_with_due_holds(timestamptz)'::regprocedure) THEN
    RAISE EXCEPTION 'function must be SECURITY DEFINER';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_proc WHERE oid = 'app.orgs_with_due_holds(timestamptz)'::regprocedure
                 AND proconfig::text LIKE '%search_path=pg_catalog, public%') THEN
    RAISE EXCEPTION 'function must pin search_path';
  END IF;
END $$;

-- 4. The worker may insert booking_events only inside its own tenant context, and nothing else on the table.
SET LOCAL ROLE backspin_worker;
SELECT set_config('app.org_ids', '{11111111-1111-1111-1111-111111111111}', true);
DO $$
BEGIN
  INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, reason)
    VALUES ('a6000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'held', 'expired', 'hold expired');
  BEGIN
    INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, reason)
      VALUES ('b6000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'held', 'expired', 'x');
    RAISE EXCEPTION 'worker wrote an event for another organization';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE booking_events SET reason = 'x'; RAISE EXCEPTION 'worker updated booking_events';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM booking_events; RAISE EXCEPTION 'worker deleted booking_events';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
SELECT set_config('app.org_ids', '', true);
DO $$
BEGIN
  BEGIN
    INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, reason)
      VALUES ('a6000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'held', 'expired', 'x');
    RAISE EXCEPTION 'worker wrote an event with no tenant context';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

ROLLBACK;
