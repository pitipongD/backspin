-- Slice 11: the late-payment re-claim guard (DR-55 part B, DR-09). `expired -> confirmed` is allowed only with a
-- succeeded payment and an open late_payment exception for the booking. Synthetic data only; rolled back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'V', 'Asia/Bangkok', 'published');
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C1', 'active');

-- Bookings 1..8, all expired, on separate days so nothing overlaps.
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
SELECT ('a6000000-0000-0000-0000-00000000000' || n)::uuid, 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111',
       'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001',
       timestamptz '2027-01-10 03:00+00' + n * interval '1 day', timestamptz '2027-01-10 04:00+00' + n * interval '1 day',
       'Asia/Bangkok', 'expired', '{}', '{}', 30000, 'THB'
FROM generate_series(1, 8) n;

CREATE FUNCTION pg_temp.pay(n int, st text, exc_status text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE pid uuid := ('a7000000-0000-0000-0000-00000000000' || n)::uuid;
BEGIN
  INSERT INTO payment_intents (id, organization_id, booking_id, method, amount_minor, currency, status)
  VALUES (pid, '11111111-1111-1111-1111-111111111111', ('a6000000-0000-0000-0000-00000000000' || n)::uuid, 'bank_transfer_slip', 30000, 'THB', st);
  IF exc_status IS NOT NULL THEN
    INSERT INTO payment_exceptions (organization_id, payment_id, kind, status)
    VALUES ('11111111-1111-1111-1111-111111111111', pid, 'late_payment', exc_status);
  END IF;
END $$;

CREATE FUNCTION pg_temp.try(n int, to_status text) RETURNS boolean LANGUAGE plpgsql AS $$
BEGIN
  UPDATE bookings SET status = to_status WHERE id = ('a6000000-0000-0000-0000-00000000000' || n)::uuid;
  RETURN true;
EXCEPTION WHEN raise_exception THEN
  RETURN false;
END $$;

-- 1 succeeded + open exception: allowed. 2 no intent. 3 pending intent + open exception. 4 succeeded, no exception.
-- 5 succeeded + resolved exception. 6 exception on an intent of another booking (booking 6 has a succeeded intent but no exception).
SELECT pg_temp.pay(1, 'succeeded', 'open');
SELECT pg_temp.pay(3, 'pending', 'open');
SELECT pg_temp.pay(4, 'succeeded', NULL);
SELECT pg_temp.pay(5, 'succeeded', 'resolved');
SELECT pg_temp.pay(6, 'succeeded', NULL);
SELECT pg_temp.pay(7, 'pending', NULL);
INSERT INTO payment_exceptions (organization_id, payment_id, kind, status)
VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000007', 'late_payment', 'open');

DO $$
BEGIN
  IF NOT pg_temp.try(1, 'confirmed') THEN RAISE EXCEPTION 'guard refused a justified re-claim'; END IF;
  IF (SELECT status FROM bookings WHERE id = 'a6000000-0000-0000-0000-000000000001') <> 'confirmed' THEN RAISE EXCEPTION 'booking 1 not confirmed'; END IF;
  IF pg_temp.try(2, 'confirmed') THEN RAISE EXCEPTION 'no intent: re-claim allowed'; END IF;
  IF pg_temp.try(3, 'confirmed') THEN RAISE EXCEPTION 'pending intent: re-claim allowed'; END IF;
  IF pg_temp.try(4, 'confirmed') THEN RAISE EXCEPTION 'no exception: re-claim allowed'; END IF;
  IF pg_temp.try(5, 'confirmed') THEN RAISE EXCEPTION 'resolved exception: re-claim allowed'; END IF;
  IF pg_temp.try(6, 'confirmed') THEN RAISE EXCEPTION 'succeeded intent without exception: re-claim allowed'; END IF;
  -- Booking 7: open exception but its own intent is pending (only another booking's intent succeeded): refused.
  IF pg_temp.try(7, 'confirmed') THEN RAISE EXCEPTION 'open exception on a pending intent: re-claim allowed'; END IF;
  -- Even with full evidence nothing else leaves `expired`.
  PERFORM pg_temp.pay(8, 'succeeded', 'open');
  IF pg_temp.try(8, 'cancelled') THEN RAISE EXCEPTION 'expired -> cancelled allowed'; END IF;
  IF pg_temp.try(8, 'awaiting_payment') THEN RAISE EXCEPTION 'expired -> awaiting_payment allowed'; END IF;
  IF pg_temp.try(8, 'held') THEN RAISE EXCEPTION 'expired -> held allowed'; END IF;
  -- The plain transition table still treats expired as terminal.
  IF booking_transition_allowed('expired', 'confirmed') THEN RAISE EXCEPTION 'transition table opened expired -> confirmed'; END IF;
END $$;

ROLLBACK;
