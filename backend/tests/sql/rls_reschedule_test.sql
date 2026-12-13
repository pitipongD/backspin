-- Reschedule: a confirmed booking's court and interval change only together with a matching history row and a
-- count increase of one; the history is insert-only and tenant isolated (BR-004, BR-007, TJ-R3, ADR-013).
-- Synthetic data only; rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'V1', 'Asia/Bangkok', 'published'),
  ('a1000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'V2', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'V', 'Asia/Bangkok', 'published');
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C1', 'active'),
  ('a2000000-0000-0000-0000-000000000002', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C2', 'active'),
  ('a2000000-0000-0000-0000-000000000009', 'a1000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'Other venue', 'active'),
  ('b2000000-0000-0000-0000-000000000001', 'b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'C1', 'active');
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency) VALUES
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 10:00+00', '2026-12-20 11:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB'),
  ('a6000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-21 10:00+00', '2026-12-21 11:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-20 10:00+00', '2026-12-20 11:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB');

-- 1. The guard (applies to every role).
DO $$
DECLARE b constant uuid := 'a6000000-0000-0000-0000-000000000001'; v integer;
BEGIN
  -- A direct change of the interval is refused.
  BEGIN
    UPDATE bookings SET starts_at = '2026-12-22 10:00+00', ends_at = '2026-12-22 11:00+00' WHERE id = b;
    RAISE EXCEPTION 'interval changed without a reschedule';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- A history row alone does not allow the move without the count increase.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 1, 'a2000000-0000-0000-0000-000000000001', '2026-12-20 10:00+00', '2026-12-20 11:00+00', 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    UPDATE bookings SET starts_at = '2026-12-22 10:00+00', ends_at = '2026-12-22 11:00+00' WHERE id = b;
    RAISE EXCEPTION 'move without count increase accepted';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- A count increase with a history row for different values is refused.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 1, 'a2000000-0000-0000-0000-000000000001', '2026-12-20 10:00+00', '2026-12-20 11:00+00', 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    UPDATE bookings SET starts_at = '2026-12-22 10:00+00', ends_at = '2026-12-22 12:00+00', reschedule_count = 1 WHERE id = b;
    RAISE EXCEPTION 'move with a history row for other values accepted';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- A count increase without any history row is refused.
  BEGIN
    UPDATE bookings SET reschedule_count = 1 WHERE id = b;
    RAISE EXCEPTION 'count increase without history accepted';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- A history row that no move ever followed is refused at commit time.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 1, 'a2000000-0000-0000-0000-000000000001', '2026-12-20 10:00+00', '2026-12-20 11:00+00', 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    SET CONSTRAINTS booking_reschedules_matches_booking IMMEDIATE;
    RAISE EXCEPTION 'history row without a move accepted';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%no matching move%' THEN RAISE; END IF; END;
  SET CONSTRAINTS booking_reschedules_matches_booking DEFERRED;

  -- A valid move: history row first, then the booking.
  INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
    VALUES ('11111111-1111-1111-1111-111111111111', b, 1, 'a2000000-0000-0000-0000-000000000001', '2026-12-20 10:00+00', '2026-12-20 11:00+00', 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
  SELECT version INTO v FROM bookings WHERE id = b;
  UPDATE bookings SET starts_at = '2026-12-22 10:00+00', ends_at = '2026-12-22 11:00+00', reschedule_count = 1 WHERE id = b;
  IF (SELECT version FROM bookings WHERE id = b) <> v + 1 THEN RAISE EXCEPTION 'version not bumped by a reschedule'; END IF;

  -- The count cannot go down or jump.
  BEGIN
    UPDATE bookings SET reschedule_count = 0 WHERE id = b;
    RAISE EXCEPTION 'count decreased';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 3, 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    UPDATE bookings SET court_id = 'a2000000-0000-0000-0000-000000000002', reschedule_count = 3 WHERE id = b;
    RAISE EXCEPTION 'count jumped by two';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- The same history number cannot be recorded twice.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 1, 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    RAISE EXCEPTION 'duplicate reschedule number accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;

  -- Second move to another court of the same venue works.
  INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
    VALUES ('11111111-1111-1111-1111-111111111111', b, 2, 'a2000000-0000-0000-0000-000000000001', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
  UPDATE bookings SET court_id = 'a2000000-0000-0000-0000-000000000002', reschedule_count = 2 WHERE id = b;

  -- A court of another venue is refused by the composite foreign key.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 3, 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000009', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    UPDATE bookings SET court_id = 'a2000000-0000-0000-0000-000000000009', reschedule_count = 3 WHERE id = b;
    RAISE EXCEPTION 'court of another venue accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;

  -- A booking that is not confirmed cannot move; neither can a move carry a status change.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000002', 1, 'a2000000-0000-0000-0000-000000000001', '2026-12-21 10:00+00', '2026-12-21 11:00+00', 'a2000000-0000-0000-0000-000000000001', '2026-12-23 10:00+00', '2026-12-23 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    UPDATE bookings SET starts_at = '2026-12-23 10:00+00', ends_at = '2026-12-23 11:00+00', reschedule_count = 1 WHERE id = 'a6000000-0000-0000-0000-000000000002';
    RAISE EXCEPTION 'held booking moved';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 3, 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-24 10:00+00', '2026-12-24 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    UPDATE bookings SET starts_at = '2026-12-24 10:00+00', ends_at = '2026-12-24 11:00+00', reschedule_count = 3, status = 'cancelled' WHERE id = b;
    RAISE EXCEPTION 'move together with a status change accepted';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- The price and the snapshots stay immutable.
  BEGIN
    UPDATE bookings SET price_total_minor = 1 WHERE id = b;
    RAISE EXCEPTION 'price changed';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF; END;

  -- History constraints: the move must change something and needs a reason.
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 3, 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'test');
    RAISE EXCEPTION 'move to the same place accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', b, 3, 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-25 10:00+00', '2026-12-25 11:00+00', 'd0000000-0000-0000-0000-000000000001', '  ');
    RAISE EXCEPTION 'blank reschedule reason accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
END $$;

-- 2. Isolation and privileges of the runtime role.
SET LOCAL ROLE backspin_app;
DO $$ BEGIN
  IF (SELECT count(*) FROM booking_reschedules) <> 0 THEN RAISE EXCEPTION 'history visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM booking_reschedules) <> 0 THEN RAISE EXCEPTION 'tenant B sees tenant A history'; END IF;
  UPDATE bookings SET reschedule_count = 1 WHERE id = 'a6000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant reschedule update succeeded'; END IF;
  BEGIN
    INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 3, 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-26 10:00+00', '2026-12-26 11:00+00', 'd0000000-0000-0000-0000-000000000002', 'x');
    RAISE EXCEPTION 'cross-tenant history insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
BEGIN
  IF (SELECT count(*) FROM booking_reschedules) <> 2 THEN RAISE EXCEPTION 'tenant A does not see its history'; END IF;
  -- The runtime role can record a reschedule through the guarded columns.
  INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason)
    VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 3, 'a2000000-0000-0000-0000-000000000002', '2026-12-22 10:00+00', '2026-12-22 11:00+00', 'a2000000-0000-0000-0000-000000000002', '2026-12-26 10:00+00', '2026-12-26 11:00+00', 'd0000000-0000-0000-0000-000000000001', 'ok');
  UPDATE bookings SET starts_at = '2026-12-26 10:00+00', ends_at = '2026-12-26 11:00+00', reschedule_count = 3 WHERE id = 'a6000000-0000-0000-0000-000000000001';
  BEGIN UPDATE bookings SET price_total_minor = 1; RAISE EXCEPTION 'runtime role updated the price';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE booking_reschedules SET reason = 'x'; RAISE EXCEPTION 'runtime role updated history';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM booking_reschedules; RAISE EXCEPTION 'runtime role deleted history';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_reschedule_test: all assertions passed'
