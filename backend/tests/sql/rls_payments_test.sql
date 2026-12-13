-- Payments: status guard, one active intent, duplicate slips, RLS and privileges (T1-AC-258, T1-AC-261, BR-006).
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
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB');
INSERT INTO payment_intents (id, organization_id, booking_id, method, amount_minor, currency, status) VALUES
  ('a7000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'created'),
  ('b7000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'b6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'created');

-- 1. Constraints and guards (as owner).
DO $$
DECLARE slip text := repeat('a', 64);
BEGIN
  BEGIN
    INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'created');
    RAISE EXCEPTION 'second active intent accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'USD', 'failed');
    RAISE EXCEPTION 'non-THB intent accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'b6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'failed');
    RAISE EXCEPTION 'intent for another organization booking accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    UPDATE payment_intents SET status = 'succeeded' WHERE id = 'a7000000-0000-0000-0000-000000000001'; -- created -> succeeded
    RAISE EXCEPTION 'created to succeeded accepted';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%transition%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE payment_intents SET amount_minor = 1 WHERE id = 'a7000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'intent amount changed';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  UPDATE payment_intents SET status = 'pending', slip_ref = 'slip-1', slip_sha256 = slip, submitted_at = now()
    WHERE id = 'a7000000-0000-0000-0000-000000000001';
  -- the same slip on another payment of the same organization is refused while the first is not rejected
  INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
    VALUES ('a6000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-21 03:00+00', '2026-12-21 04:00+00', 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB');
  INSERT INTO payment_intents (id, organization_id, booking_id, method, amount_minor, currency, status)
    VALUES ('a7000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000002', 'bank_transfer_slip', 30000, 'THB', 'created');
  BEGIN
    UPDATE payment_intents SET status = 'pending', slip_ref = 'slip-2', slip_sha256 = slip, submitted_at = now()
      WHERE id = 'a7000000-0000-0000-0000-000000000002';
    RAISE EXCEPTION 'duplicate slip accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  -- a rejected slip frees its hash
  UPDATE payment_intents SET status = 'failed', rejection_reason = 'blurry' WHERE id = 'a7000000-0000-0000-0000-000000000001';
  UPDATE payment_intents SET status = 'pending', slip_ref = 'slip-2', slip_sha256 = slip, submitted_at = now()
    WHERE id = 'a7000000-0000-0000-0000-000000000002';
  BEGIN
    UPDATE payment_intents SET status = 'created' WHERE id = 'a7000000-0000-0000-0000-000000000001'; -- failed is terminal
    RAISE EXCEPTION 'failed intent revived';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%transition%' THEN RAISE; END IF;
  END;
  -- a failed intent no longer counts as active: a new one is allowed
  INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
    VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'created');
  -- exceptions: one open per payment and kind
  INSERT INTO payment_exceptions (organization_id, payment_id, kind, status)
    VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000002', 'late_payment', 'open');
  BEGIN
    INSERT INTO payment_exceptions (organization_id, payment_id, kind, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000002', 'late_payment', 'open');
    RAISE EXCEPTION 'duplicate open exception accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    INSERT INTO payment_exceptions (organization_id, payment_id, kind, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000002', 'mystery', 'open');
    RAISE EXCEPTION 'unknown exception kind accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
END $$;

SET LOCAL ROLE backspin_app;

-- 2. Isolation and privileges.
DO $$ BEGIN
  IF (SELECT count(*) FROM payment_intents) + (SELECT count(*) FROM payment_exceptions) <> 0 THEN
    RAISE EXCEPTION 'rows visible without tenant context';
  END IF;
END $$;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM payment_intents) <> 1 OR (SELECT count(*) FROM payment_exceptions) <> 0 THEN
    RAISE EXCEPTION 'tenant context did not isolate payments';
  END IF;
  UPDATE payment_intents SET status = 'cancelled' WHERE id = 'a7000000-0000-0000-0000-000000000002';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant payment update succeeded'; END IF;
  UPDATE payment_intents SET status = 'pending', slip_ref = 's', slip_sha256 = repeat('b', 64), submitted_at = now()
    WHERE id = 'b7000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own payment update failed'; END IF;
  BEGIN UPDATE payment_intents SET amount_minor = 1; RAISE EXCEPTION 'runtime role updated amount';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM payment_intents; RAISE EXCEPTION 'runtime role deleted a payment';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE payment_exceptions SET kind = 'amount_mismatch'; RAISE EXCEPTION 'runtime role changed an exception kind';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM payment_exceptions; RAISE EXCEPTION 'runtime role deleted an exception';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN
    INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 1, 'THB', 'created');
    RAISE EXCEPTION 'cross-tenant payment insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_payments_test: all assertions passed'
