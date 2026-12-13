-- Refunds: state machine, second-person decision, no over-refund, immutability, RLS and privileges
-- (T1-AC-025, T1-AC-134, T1-AC-260, ADR-013). Synthetic data only; rolled back.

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
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB');
INSERT INTO payment_intents (id, organization_id, booking_id, method, amount_minor, currency, status, slip_ref, slip_sha256, submitted_at) VALUES
  ('a7000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'pending', 's', repeat('a', 64), now()),
  ('b7000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'b6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'pending', 's', repeat('b', 64), now());
UPDATE payment_intents SET status = 'succeeded', verified_by = 'd0000000-0000-0000-0000-0000000000aa', verified_at = now();
INSERT INTO payment_exceptions (id, organization_id, payment_id, kind, status) VALUES
  ('a9000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'late_payment', 'open');

-- 1. Constraints and guards (as owner).
DO $$
DECLARE
  req uuid := 'd0000000-0000-0000-0000-0000000000b1';
  apr uuid := 'd0000000-0000-0000-0000-0000000000b2';
  rid uuid := 'aa000000-0000-0000-0000-000000000001';
BEGIN
  INSERT INTO refunds (id, organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, policy_version, reason, requested_by)
    VALUES (rid, '11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
            'cancellation', 'customer', 'requested', 20000, 'THB', 66, 'x', 1, 'customer cancelled', req);
  BEGIN
    INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
              'cancellation', 'customer', 'requested', 1, 'THB', 1, 'x', 'again', req);
    RAISE EXCEPTION 'second open refund of the same kind accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
              'late_payment', 'system', 'requested', 10001, 'THB', 100, 'x', 'too much together', req);
    RAISE EXCEPTION 'refunds above the amount received accepted';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%exceed%' THEN RAISE; END IF;
  END;
  BEGIN
    INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
              'late_payment', 'system', 'requested', 0, 'THB', 0, 'x', 'zero', req);
    RAISE EXCEPTION 'zero refund accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
      VALUES ('11111111-1111-1111-1111-111111111111', 'b7000000-0000-0000-0000-000000000001', 'b6000000-0000-0000-0000-000000000001',
              'cancellation', 'customer', 'requested', 1, 'THB', 1, 'x', 'cross tenant', req);
    RAISE EXCEPTION 'refund for another organization payment accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    UPDATE refunds SET status = 'approved', decided_by = req, decided_at = now() WHERE id = rid; -- self approval
    RAISE EXCEPTION 'self approval accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    UPDATE refunds SET status = 'completed', transfer_ref = 'T1', completed_by = apr, completed_at = now() WHERE id = rid; -- skips approval
    RAISE EXCEPTION 'completion without approval accepted';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%transition%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE refunds SET amount_minor = 29999 WHERE id = rid;
    RAISE EXCEPTION 'refund amount edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE refunds SET status = 'approved' WHERE id = rid; -- approved without a decider
    RAISE EXCEPTION 'approval without decider accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  UPDATE refunds SET status = 'approved', decided_by = apr, decided_at = now() WHERE id = rid;
  BEGIN
    UPDATE refunds SET status = 'completed' WHERE id = rid; -- no transfer reference
    RAISE EXCEPTION 'completion without transfer reference accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  UPDATE refunds SET status = 'completed', transfer_ref = 'T1', completed_by = apr, completed_at = now() WHERE id = rid;
  BEGIN
    UPDATE refunds SET status = 'requested' WHERE id = rid;
    RAISE EXCEPTION 'completed refund reopened';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%transition%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE refunds SET transfer_ref = 'T2' WHERE id = rid;
    RAISE EXCEPTION 'completed refund edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  -- a rejected refund no longer counts against the amount received
  INSERT INTO refunds (id, organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
    VALUES ('aa000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
            'late_payment', 'system', 'requested', 10000, 'THB', 100, 'x', 'rest', req);
  UPDATE refunds SET status = 'rejected', decided_by = apr, decided_at = now(), rejection_reason = 'no' WHERE id = 'aa000000-0000-0000-0000-000000000002';
  INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
    VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
            'late_payment', 'system', 'requested', 10000, 'THB', 100, 'x', 'after rejection', req);
  -- exceptions: only open -> resolved, nothing else changes
  UPDATE payment_exceptions SET status = 'resolved', resolved_at = now(), resolution = 'refund aa' WHERE id = 'a9000000-0000-0000-0000-000000000001';
  BEGIN
    UPDATE payment_exceptions SET status = 'open' WHERE id = 'a9000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'resolved exception reopened';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%exception%' THEN RAISE; END IF;
  END;
END $$;

SET LOCAL ROLE backspin_app;

-- 2. Isolation and privileges.
DO $$ BEGIN
  IF (SELECT count(*) FROM refunds) <> 0 THEN RAISE EXCEPTION 'rows visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM refunds) <> 0 THEN RAISE EXCEPTION 'org B sees org A refunds'; END IF;
  INSERT INTO refunds (id, organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
    VALUES ('bb000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'b7000000-0000-0000-0000-000000000001', 'b6000000-0000-0000-0000-000000000001',
            'cancellation', 'customer', 'requested', 100, 'THB', 1, 'x', 'own', 'd0000000-0000-0000-0000-0000000000b1');
  UPDATE refunds SET status = 'approved', decided_by = 'd0000000-0000-0000-0000-0000000000b2', decided_at = now() WHERE id = 'bb000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own refund update failed'; END IF;
  UPDATE refunds SET status = 'rejected' WHERE id = 'aa000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant refund update succeeded'; END IF;
  BEGIN UPDATE refunds SET amount_minor = 1; RAISE EXCEPTION 'runtime role updated an amount';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM refunds; RAISE EXCEPTION 'runtime role deleted a refund';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN
    INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
              'cancellation', 'customer', 'requested', 1, 'THB', 1, 'x', 'x', 'd0000000-0000-0000-0000-0000000000b1');
    RAISE EXCEPTION 'cross-tenant refund insert succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN NULL;
    WHEN raise_exception THEN -- the guard cannot see the other organization's payment: also a refusal
      IF SQLERRM NOT LIKE '%needs a succeeded payment%' THEN RAISE; END IF;
  END;
END $$;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
BEGIN
  BEGIN UPDATE payment_exceptions SET kind = 'amount_mismatch'; RAISE EXCEPTION 'runtime role changed an exception kind';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM payment_exceptions; RAISE EXCEPTION 'runtime role deleted an exception';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_refunds_test: all assertions passed'
