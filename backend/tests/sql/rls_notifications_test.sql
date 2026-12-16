-- Notifications: the worker only inserts, a player reads and marks read only their own rows, nobody deletes,
-- the application role has no access (slice 32, T1-AC-066, ADR-013). Synthetic data only; rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES
  ('d0000000-0000-0000-0000-0000000000c1', 'p1@example.com', now(), 'pbkdf2-sha256$1$a$b'),
  ('d0000000-0000-0000-0000-0000000000c2', 'p2@example.com', now(), 'pbkdf2-sha256$1$a$b');
INSERT INTO notifications (id, user_id, kind, booking_id, payload, dedupe_key) VALUES
  ('e0000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-0000000000c1', 'booking_confirmed', 'a6000000-0000-0000-0000-000000000001', '{"a":1}', 'k1'),
  ('e0000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-0000000000c2', 'booking_confirmed', 'b6000000-0000-0000-0000-000000000001', '{}', 'k1');

-- 1. Constraints (as owner).
DO $$
BEGIN
  BEGIN INSERT INTO notifications (user_id, kind, booking_id, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'booking_confirmed', 'a6000000-0000-0000-0000-000000000001', 'k1');
    RAISE EXCEPTION 'a second row with the same dedupe key was accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  -- slice 35: the fourth kind is accepted
  INSERT INTO notifications (user_id, kind, booking_id, payload, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'payment_slip_rejected', 'a6000000-0000-0000-0000-000000000001', '{"payment_id":"x"}', 'k-rej');
  BEGIN INSERT INTO notifications (user_id, kind, booking_id, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'something_else', 'a6000000-0000-0000-0000-000000000001', 'k2');
    RAISE EXCEPTION 'an unknown kind was accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO notifications (user_id, kind, booking_id, payload, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'booking_confirmed', 'a6000000-0000-0000-0000-000000000001', '[1]', 'k3');
    RAISE EXCEPTION 'a payload that is not an object was accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
END $$;

-- 2. The worker role inserts and can do nothing else.
SET LOCAL ROLE backspin_worker;
DO $$
BEGIN
  INSERT INTO notifications (user_id, kind, booking_id, payload, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'booking_rescheduled', 'a6000000-0000-0000-0000-000000000001', '{}', 'w1');
  INSERT INTO notifications (user_id, kind, booking_id, payload, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'payment_slip_rejected', 'a6000000-0000-0000-0000-000000000001', '{}', 'w2');
  BEGIN PERFORM count(*) FROM notifications; RAISE EXCEPTION 'the worker read notifications';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE notifications SET read_at = now(); RAISE EXCEPTION 'the worker updated notifications';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM notifications; RAISE EXCEPTION 'the worker deleted notifications';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 3. The application role has no access.
SET LOCAL ROLE backspin_app;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM notifications; RAISE EXCEPTION 'the application role read notifications';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO notifications (user_id, kind, booking_id, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'booking_confirmed', 'a6000000-0000-0000-0000-000000000001', 'x1');
    RAISE EXCEPTION 'the application role inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 4. A player reads and marks read only their own rows.
SET LOCAL ROLE backspin_customer;
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM notifications) <> 0 THEN RAISE EXCEPTION 'rows visible without a user'; END IF;
END $$;
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-0000000000c1';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM notifications) <> 4 THEN RAISE EXCEPTION 'player 1 should see four rows (own: the seed, the owner-inserted and two from the worker)'; END IF;
  IF (SELECT count(*) FROM notifications WHERE kind = 'payment_slip_rejected') <> 2 THEN RAISE EXCEPTION 'player 1 should read both rejected-slip rows'; END IF;
  IF EXISTS (SELECT 1 FROM notifications WHERE user_id <> 'd0000000-0000-0000-0000-0000000000c1') THEN RAISE EXCEPTION 'player 1 sees another player'; END IF;
  UPDATE notifications SET read_at = now() WHERE id = 'e0000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own mark-read failed'; END IF;
  UPDATE notifications SET read_at = now() WHERE id = 'e0000000-0000-0000-0000-000000000002';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'another player''s row was marked read'; END IF;
  BEGIN UPDATE notifications SET kind = 'booking_confirmed' WHERE id = 'e0000000-0000-0000-0000-000000000001'; RAISE EXCEPTION 'player changed kind';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE notifications SET payload = '{}' WHERE id = 'e0000000-0000-0000-0000-000000000001'; RAISE EXCEPTION 'player changed payload';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE notifications SET user_id = 'd0000000-0000-0000-0000-0000000000c2' WHERE id = 'e0000000-0000-0000-0000-000000000001'; RAISE EXCEPTION 'player moved a row to another player';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM notifications; RAISE EXCEPTION 'player deleted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO notifications (user_id, kind, booking_id, dedupe_key) VALUES ('d0000000-0000-0000-0000-0000000000c1', 'booking_confirmed', 'a6000000-0000-0000-0000-000000000001', 'x2');
    RAISE EXCEPTION 'player inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_notifications_test: all assertions passed'
