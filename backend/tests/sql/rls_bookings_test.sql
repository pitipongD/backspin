-- Bookings: statuses, transition guard, immutability of the booked interval, RLS and privileges (BR-004, ADR-013).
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
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency) VALUES
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 30000, 'THB');

-- 1. Constraints and the transition guard (as owner; the trigger applies to every role).
DO $$
BEGIN
  BEGIN
    INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
      VALUES ('d0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-21 04:00+00', '2026-12-21 03:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 1, 'THB');
    RAISE EXCEPTION 'inverted booking interval accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
      VALUES ('d0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-21 03:00+00', '2026-12-21 04:00+00', 'Asia/Bangkok', 'bogus', '{}', '{}', 1, 'THB');
    RAISE EXCEPTION 'unknown booking status accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
      VALUES ('d0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'b1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-21 03:00+00', '2026-12-21 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 1, 'THB');
    RAISE EXCEPTION 'venue and court of different venues accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    UPDATE bookings SET status = 'completed' WHERE id = 'a6000000-0000-0000-0000-000000000001'; -- held -> completed
    RAISE EXCEPTION 'held to completed accepted';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%transition%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE bookings SET starts_at = '2026-12-22 03:00+00', ends_at = '2026-12-22 04:00+00' WHERE id = 'a6000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'booked interval changed';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  UPDATE bookings SET status = 'awaiting_payment' WHERE id = 'a6000000-0000-0000-0000-000000000001'; -- allowed
  UPDATE bookings SET status = 'expired' WHERE id = 'a6000000-0000-0000-0000-000000000001';           -- allowed
  BEGIN
    UPDATE bookings SET status = 'held' WHERE id = 'a6000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'expired booking was revived';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%transition%' THEN RAISE; END IF;
  END;
  IF NOT booking_transition_allowed('held', 'awaiting_payment') OR booking_transition_allowed('expired', 'held')
     OR booking_transition_allowed('held', 'confirmed') THEN
    RAISE EXCEPTION 'booking_transition_allowed disagrees with the table';
  END IF;
END $$;

-- 2. Events and idempotency keys exist.
INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, reason)
  VALUES ('b6000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'draft', 'held', 'test');
INSERT INTO idempotency_keys (organization_id, scope, actor_id, key_hash, request_hash, expires_at)
  VALUES ('22222222-2222-2222-2222-222222222222', 'booking.create', 'd0000000-0000-0000-0000-000000000002', 'k', 'r', now() + interval '1 day');
DO $$
BEGIN
  BEGIN
    INSERT INTO idempotency_keys (organization_id, scope, actor_id, key_hash, request_hash, expires_at)
      VALUES ('22222222-2222-2222-2222-222222222222', 'booking.create', 'd0000000-0000-0000-0000-000000000002', 'k', 'other', now() + interval '1 day');
    RAISE EXCEPTION 'duplicate idempotency key accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
END $$;

SET LOCAL ROLE backspin_app;

-- 3. Isolation and privileges.
DO $$ BEGIN
  IF (SELECT count(*) FROM bookings) + (SELECT count(*) FROM booking_events) + (SELECT count(*) FROM idempotency_keys) <> 0 THEN
    RAISE EXCEPTION 'rows visible without tenant context';
  END IF;
END $$;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM bookings) <> 1 OR (SELECT count(*) FROM booking_events) <> 1 OR (SELECT count(*) FROM idempotency_keys) <> 1 THEN
    RAISE EXCEPTION 'tenant context did not isolate rows';
  END IF;
  UPDATE bookings SET status = 'awaiting_payment' WHERE id = 'a6000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant booking update succeeded'; END IF;
  BEGIN
    INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
      VALUES ('d0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-23 03:00+00', '2026-12-23 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 1, 'THB');
    RAISE EXCEPTION 'cross-tenant booking insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM bookings; RAISE EXCEPTION 'runtime role deleted bookings';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE booking_events SET reason = 'x'; RAISE EXCEPTION 'runtime role updated an event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM booking_events; RAISE EXCEPTION 'runtime role deleted an event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE idempotency_keys SET request_hash = 'x'; RAISE EXCEPTION 'runtime role updated an idempotency key';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_bookings_test: all assertions passed'
