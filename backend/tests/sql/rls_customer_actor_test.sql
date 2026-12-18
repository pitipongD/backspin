-- Slice 20: actor mode. With app.actor = 'customer' the app role may write only the caller's own booking rows and
-- nothing else of the tenant data; without it the staff behaviour is unchanged. Synthetic data only; rolled back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'VA', 'Asia/Bangkok', 'published');
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C1', 'active');
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency) VALUES
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB'),
  ('a6000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 05:00+00', '2026-12-20 06:00+00', 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB'),
  ('a6000000-0000-0000-0000-000000000003', 'd0000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-22 05:00+00', '2026-12-22 06:00+00', 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB');
INSERT INTO court_occupancy (id, court_id, organization_id, source_type, source_id, during, hold_expires_at) VALUES
  ('a8000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking', 'a6000000-0000-0000-0000-000000000001', tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00'), now() + interval '1 day'),
  ('a8000000-0000-0000-0000-000000000002', 'a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking', 'a6000000-0000-0000-0000-000000000002', tstzrange('2026-12-20 05:00+00', '2026-12-20 06:00+00'), now() + interval '1 day');
INSERT INTO payment_intents (id, organization_id, booking_id, method, amount_minor, currency, status) VALUES
  ('a7000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'succeeded'),
  ('a7000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000002', 'bank_transfer_slip', 30000, 'THB', 'succeeded');
INSERT INTO booking_events (id, booking_id, organization_id, from_status, to_status, reason) VALUES
  ('a9000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'held', 'awaiting_payment', 't'),
  ('a9000000-0000-0000-0000-000000000002', 'a6000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'held', 'awaiting_payment', 't');
INSERT INTO idempotency_keys (id, organization_id, scope, actor_id, key_hash, request_hash, expires_at) VALUES
  ('aa000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking.create', 'd0000000-0000-0000-0000-000000000001', 'k1', 'r', now() + interval '1 day'),
  ('aa000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'booking.create', 'd0000000-0000-0000-0000-000000000002', 'k2', 'r', now() + interval '1 day');

INSERT INTO refunds (id, organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by) VALUES
  ('ab000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000002', 'a6000000-0000-0000-0000-000000000002', 'cancellation', 'customer', 'requested', 100, 'THB', 50, 'seed', 'seed', 'd0000000-0000-0000-0000-000000000002');

SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-000000000001';

-- 1. Without the actor setting (staff): writes to anyone's rows work, as before.
DO $$
DECLARE n int;
BEGIN
  UPDATE bookings SET reschedule_count = reschedule_count WHERE id = 'a6000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'staff update of a booking: % rows', n; END IF;
  UPDATE venues SET name = 'VA' WHERE id = 'a1000000-0000-0000-0000-000000000001'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'staff update of a venue: % rows', n; END IF;
END $$;

-- 2. An empty actor behaves as no actor.
SET LOCAL app.actor = '';
DO $$
DECLARE n int;
BEGIN
  UPDATE bookings SET reschedule_count = reschedule_count WHERE id = 'a6000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'empty actor must not restrict: % rows', n; END IF;
END $$;

-- 3. Actor mode, user 1: own rows writable, another player's rows and tenant configuration not.
SET LOCAL app.actor = 'customer';
DO $$
DECLARE n int;
BEGIN
  UPDATE bookings SET reschedule_count = reschedule_count WHERE id = 'a6000000-0000-0000-0000-000000000001'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own booking update: % rows', n; END IF;
  UPDATE payment_intents SET status = status WHERE id = 'a7000000-0000-0000-0000-000000000001'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own intent update: % rows', n; END IF;
  UPDATE court_occupancy SET hold_expires_at = now() + interval '2 days' WHERE id = 'a8000000-0000-0000-0000-000000000001'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 1 THEN RAISE EXCEPTION 'own occupancy update: % rows', n; END IF;
  INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, reason)
    VALUES ('a6000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'awaiting_payment', 'awaiting_payment', 'own event');

  UPDATE bookings SET reschedule_count = reschedule_count WHERE id = 'a6000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'another player''s booking updated: % rows', n; END IF;
  UPDATE payment_intents SET status = status WHERE id = 'a7000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'another player''s intent updated: % rows', n; END IF;
  UPDATE court_occupancy SET hold_expires_at = now() WHERE id = 'a8000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'another player''s occupancy updated: % rows', n; END IF;
  DELETE FROM court_occupancy WHERE id = 'a8000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'another player''s occupancy deleted: % rows', n; END IF;
  BEGIN UPDATE venues SET name = 'changed' WHERE id = 'a1000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'venue updated in actor mode';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE courts SET name = 'changed' WHERE id = 'a2000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'court updated in actor mode';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  -- the court lock of ADR-014 item 5 still works in actor mode (a closed UPDATE policy would make it a silent no-op)
  SELECT count(*) INTO n FROM (SELECT 1 FROM courts WHERE id = 'a2000000-0000-0000-0000-000000000001' FOR SHARE) x;
  IF n <> 1 THEN RAISE EXCEPTION 'the court row lock is a no-op in actor mode: % rows', n; END IF;
  SELECT count(*) INTO n FROM (SELECT 1 FROM courts WHERE id = 'a2000000-0000-0000-0000-000000000001' FOR UPDATE) x;
  IF n <> 1 THEN RAISE EXCEPTION 'the court FOR UPDATE lock is a no-op in actor mode: % rows', n; END IF;

  BEGIN INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
    VALUES ('d0000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001',
            '2026-12-21 03:00+00', '2026-12-21 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 1, 'THB');
    RAISE EXCEPTION 'a booking for another user was inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, reason)
    VALUES ('a6000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'awaiting_payment', 'cancelled', 'forged');
    RAISE EXCEPTION 'an event on another player''s booking was inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
    VALUES ('11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000002', 'bank_transfer_slip', 1, 'THB', 'created');
    RAISE EXCEPTION 'an intent on another player''s booking was inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
    VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking', 'a6000000-0000-0000-0000-000000000003', tstzrange('2026-12-22 05:00+00', '2026-12-22 06:00+00'));
    RAISE EXCEPTION 'occupancy for another player''s booking was inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
    VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'blackout', gen_random_uuid(), tstzrange('2026-12-22 03:00+00', '2026-12-22 04:00+00'));
    RAISE EXCEPTION 'a blackout row was inserted in actor mode';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO idempotency_keys (organization_id, scope, actor_id, key_hash, request_hash, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'booking.create', 'd0000000-0000-0000-0000-000000000002', 'forged', 'r', now() + interval '1 day');
    RAISE EXCEPTION 'an idempotency key for another user was inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  INSERT INTO idempotency_keys (organization_id, scope, actor_id, key_hash, request_hash, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'booking.create', 'd0000000-0000-0000-0000-000000000001', 'own', 'r', now() + interval '1 day');
END $$;

-- 3b. Slice 21: what cancelling needs. Refunds: readable for own bookings; insertable only as a requested customer
--     cancellation refund of an own booking requested by the caller; never updated or deleted. Audit events:
--     insertable only for the caller's own cancel and refund request; never read, updated or deleted.
DO $$
DECLARE n int;
BEGIN
  INSERT INTO refunds (id, organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
    VALUES ('ab000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001',
            'cancellation', 'customer', 'requested', 100, 'THB', 50, 'own', 'own', 'd0000000-0000-0000-0000-000000000001');
  SELECT count(*) INTO n FROM refunds;
  IF n <> 1 THEN RAISE EXCEPTION 'refund reads must show only own bookings: % rows', n; END IF;
  n := 0;
  BEGIN UPDATE refunds SET explanation = 'x' WHERE id = 'ab000000-0000-0000-0000-000000000001'; GET DIAGNOSTICS n = ROW_COUNT; EXCEPTION WHEN insufficient_privilege THEN n := 0; END;
  IF n <> 0 THEN RAISE EXCEPTION 'own refund updated in actor mode: % rows', n; END IF;
  n := 0;
  BEGIN DELETE FROM refunds WHERE id = 'ab000000-0000-0000-0000-000000000001'; GET DIAGNOSTICS n = ROW_COUNT; EXCEPTION WHEN insufficient_privilege THEN n := 0; END;
  IF n <> 0 THEN RAISE EXCEPTION 'own refund deleted in actor mode: % rows', n; END IF;
  n := 0;
  BEGIN UPDATE refunds SET explanation = 'x' WHERE id = 'ab000000-0000-0000-0000-000000000002'; GET DIAGNOSTICS n = ROW_COUNT; EXCEPTION WHEN insufficient_privilege THEN n := 0; END;
  IF n <> 0 THEN RAISE EXCEPTION 'another player''s refund updated: % rows', n; END IF;
END $$;

-- each forged refund is refused (payment a7..02 is user 2's, so these also fail the own-booking rule)
DO $$
DECLARE
  forged text[][] := ARRAY[
    -- payment, booking, kind, initiator, status, requested_by
    ARRAY['a7000000-0000-0000-0000-000000000002', 'a6000000-0000-0000-0000-000000000002', 'cancellation', 'customer', 'requested', 'd0000000-0000-0000-0000-000000000001'],
    ARRAY['a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001', 'cancellation', 'venue',    'requested', 'd0000000-0000-0000-0000-000000000001'],
    ARRAY['a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001', 'cancellation', 'system',   'requested', 'd0000000-0000-0000-0000-000000000001'],
    ARRAY['a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001', 'late_payment', 'customer', 'requested', 'd0000000-0000-0000-0000-000000000001'],
    ARRAY['a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000001', 'cancellation', 'customer', 'requested', 'd0000000-0000-0000-0000-000000000002'],
    -- the caller's own (lockable) payment but another player's booking: only the policy can refuse this
    ARRAY['a7000000-0000-0000-0000-000000000001', 'a6000000-0000-0000-0000-000000000002', 'cancellation', 'customer', 'requested', 'd0000000-0000-0000-0000-000000000001']];
  r text[];
  done boolean;
BEGIN
  FOREACH r SLICE 1 IN ARRAY forged LOOP
    -- refused by the policy, or by the refund guard, whose FOR UPDATE on another player's payment finds no row
    done := false;
    BEGIN
      INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
        VALUES ('11111111-1111-1111-1111-111111111111', r[1]::uuid, r[2]::uuid, r[3], r[4], r[5], 1, 'THB', 1, 'forged', 'forged', r[6]::uuid);
      done := true;
    EXCEPTION WHEN insufficient_privilege OR raise_exception THEN NULL; END;
    IF done THEN RAISE EXCEPTION 'a forged refund was inserted: %', r; END IF;
  END LOOP;
END $$;

DO $$
DECLARE n int;
BEGIN
  INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
    VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', 'booking.cancel', 'booking', 'a6000000-0000-0000-0000-000000000001', 'own', 'c1');
  INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
    VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', 'refund.request', 'refund', 'ab000000-0000-0000-0000-000000000001', 'own', 'c2');
  SELECT count(*) INTO n FROM audit_events;
  IF n <> 0 THEN RAISE EXCEPTION 'audit events are readable in actor mode: % rows', n; END IF;
  n := 0;
  BEGIN UPDATE audit_events SET reason = 'x'; GET DIAGNOSTICS n = ROW_COUNT; EXCEPTION WHEN insufficient_privilege THEN n := 0; END;
  IF n <> 0 THEN RAISE EXCEPTION 'audit events updated in actor mode: % rows', n; END IF;
  n := 0;
  BEGIN DELETE FROM audit_events; GET DIAGNOSTICS n = ROW_COUNT; EXCEPTION WHEN insufficient_privilege THEN n := 0; END;
  IF n <> 0 THEN RAISE EXCEPTION 'audit events deleted in actor mode: % rows', n; END IF;
END $$;

DO $$
DECLARE
  forged text[][] := ARRAY[
    -- actor_type, actor_id, action, target_type, target_id
    ARRAY['user',   'd0000000-0000-0000-0000-000000000001', 'booking.cancel',   'booking', 'a6000000-0000-0000-0000-000000000002'],
    ARRAY['user',   'd0000000-0000-0000-0000-000000000002', 'booking.cancel',   'booking', 'a6000000-0000-0000-0000-000000000001'],
    ARRAY['user',   'd0000000-0000-0000-0000-000000000001', 'booking.complete', 'booking', 'a6000000-0000-0000-0000-000000000001'],
    ARRAY['user',   'd0000000-0000-0000-0000-000000000001', 'booking.cancel',   'refund',  'a6000000-0000-0000-0000-000000000001'],
    ARRAY['user',   'd0000000-0000-0000-0000-000000000001', 'refund.request',   'refund',  'ab000000-0000-0000-0000-000000000002'],
    ARRAY['user',   'd0000000-0000-0000-0000-000000000001', 'refund.request',   'booking', 'a6000000-0000-0000-0000-000000000001']];
  r text[];
BEGIN
  FOREACH r SLICE 1 IN ARRAY forged LOOP
    BEGIN
      INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
        VALUES ('11111111-1111-1111-1111-111111111111', r[1], r[2]::uuid, r[3], r[4], r[5]::uuid, 'forged', 'cf');
      RAISE EXCEPTION 'a forged audit event was inserted: %', r;
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  END LOOP;
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, action, target_type, target_id, reason, correlation_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'system', 'booking.cancel', 'booking', 'a6000000-0000-0000-0000-000000000001', 'forged', 'cf');
    RAISE EXCEPTION 'a system audit event was inserted in actor mode';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 4. Reads the services need stay organization-wide in actor mode (overlap and duplicate-slip checks); the tables a
--    player flow never reads show nothing.
DO $$ BEGIN
  IF (SELECT count(*) FROM bookings) <> 3 OR (SELECT count(*) FROM payment_intents) <> 2 OR (SELECT count(*) FROM court_occupancy) <> 2 THEN
    RAISE EXCEPTION 'organization-wide reads were restricted';
  END IF;
  IF (SELECT count(*) FROM venues) <> 1 OR (SELECT count(*) FROM courts) <> 1 THEN RAISE EXCEPTION 'configuration reads were restricted'; END IF;
END $$;

-- 5. Completeness: every table with row-level security is classified, and each classification has its restrictive
--    policy. A table in no list fails here with its name.
RESET ROLE;
DO $$
DECLARE
  deny_all text[] := ARRAY['booking_reschedules', 'court_blackouts', 'ledger_accounts', 'ledger_entries', 'ledger_transactions',
                           'idempotent_responses', 'invitations', 'memberships', 'notifications', 'payment_exceptions'];
  own_scoped text[] := ARRAY['audit_events', 'refunds'];
  deny_writes text[] := ARRAY['cancellation_policies', 'court_operating_hours', 'courts', 'organizations', 'price_rules', 'venue_policies', 'venues'];
  own_writes text[] := ARRAY['booking_events', 'bookings', 'court_occupancy', 'idempotency_keys', 'payment_intents'];
  t text;
  n int;
BEGIN
  FOR t IN SELECT c.relname FROM pg_class c JOIN pg_namespace s ON s.oid = c.relnamespace
           WHERE s.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity ORDER BY 1 LOOP
    IF t <> ALL (deny_all) AND t <> ALL (own_scoped) AND t <> ALL (deny_writes) AND t <> ALL (own_writes) THEN
      RAISE EXCEPTION 'table % has row-level security but no actor-mode classification', t;
    END IF;
    SELECT count(*) INTO n FROM pg_policy p WHERE p.polrelid = format('public.%I', t)::regclass AND NOT p.polpermissive AND p.polname LIKE '%\_customer\_actor%';
    IF n = 0 THEN RAISE EXCEPTION 'table % has no restrictive actor-mode policy', t; END IF;
    IF t = ANY (deny_all) AND NOT EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = format('public.%I', t)::regclass AND NOT p.polpermissive AND p.polcmd = '*') THEN
      RAISE EXCEPTION 'table % must be denied for every command in actor mode', t;
    END IF;
    IF t = ANY (own_scoped) AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = format('public.%I', t)::regclass AND NOT p.polpermissive AND p.polcmd = '*') THEN
      RAISE EXCEPTION 'table % must have per-command actor-mode policies, not a blanket one', t;
    END IF;
  END LOOP;
END $$;

DO $$ BEGIN RAISE NOTICE 'rls_customer_actor_test: all assertions passed'; END $$;
ROLLBACK;
