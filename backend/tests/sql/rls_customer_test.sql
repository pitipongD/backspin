-- Slice 19: the customer role (backspin_customer): public venue data, own booking rows, nothing else, no writes
-- (ADR-013, design 2026-12-25-phase1-slice19-player-access-design.md). Synthetic data only; rolled back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'VA published', 'Asia/Bangkok', 'published'),
  ('a1000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'VA draft', 'Asia/Bangkok', 'draft'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'VB published', 'Asia/Bangkok', 'published');
INSERT INTO venue_policies (venue_id, organization_id, slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 60, 10, 900, 0),
  ('a1000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 60, 10, 900, 0);
INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES
  ('a2000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'C1', 'active'),
  ('a2000000-0000-0000-0000-000000000002', 'a1000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'C2 in a draft venue', 'active'),
  ('b2000000-0000-0000-0000-000000000001', 'b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'C1', 'active');
INSERT INTO court_operating_hours (court_id, organization_id, weekday, local_open, local_close, effective_from) VALUES
  ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 1, '06:00', '22:00', '2026-01-01'),
  ('a2000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 1, '06:00', '22:00', '2026-01-01');
INSERT INTO price_rules (venue_id, court_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes) VALUES
  ('a1000000-0000-0000-0000-000000000001', NULL, '11111111-1111-1111-1111-111111111111', 1, 'published', 127, 360, 1320, 30000, 'THB', 60),
  ('a1000000-0000-0000-0000-000000000001', NULL, '11111111-1111-1111-1111-111111111111', 2, 'draft', 127, 360, 1320, 99000, 'THB', 60);
INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent) VALUES
  ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 1, 'published', now() - interval '1 day', '[{"min_hours_before":24,"refund_percent":100}]', 100);
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency) VALUES
  ('a6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB'),
  ('a6000000-0000-0000-0000-000000000002', 'd0000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001', '2026-12-20 05:00+00', '2026-12-20 06:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB'),
  ('b6000000-0000-0000-0000-000000000001', 'd0000000-0000-0000-0000-000000000003', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 'b2000000-0000-0000-0000-000000000001', '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB');
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during) VALUES
  ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking', 'a6000000-0000-0000-0000-000000000001', tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00')),
  ('a2000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'blackout', 'a6000000-0000-0000-0000-0000000000f1', tstzrange('2026-12-20 03:00+00', '2026-12-20 04:00+00'));
INSERT INTO payment_intents (id, organization_id, booking_id, method, amount_minor, currency, status, slip_ref, slip_sha256, submitted_at) VALUES
  ('a7000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000001', 'bank_transfer_slip', 30000, 'THB', 'pending', 's1', repeat('a', 64), now()),
  ('a7000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'a6000000-0000-0000-0000-000000000002', 'bank_transfer_slip', 30000, 'THB', 'pending', 's2', repeat('b', 64), now());
INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, actor_id, reason) VALUES
  ('a6000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'held', 'awaiting_payment', 'd0000000-0000-0000-0000-0000000000aa', 'staff note'),
  ('a6000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'held', 'awaiting_payment', 'd0000000-0000-0000-0000-0000000000aa', 'staff note');

-- 1. Without a user: public data only, no booking rows. The development database also holds the pilot venue, so
--    every count is limited to this test's own synthetic ids (prefix a1/a2/b1/b2 followed by zeros).
SET LOCAL ROLE backspin_customer;
DO $$ BEGIN
  IF (SELECT count(*) FROM venues WHERE id::text ~ '^[ab]1000000-') <> 2 THEN RAISE EXCEPTION 'published venues: expected 2'; END IF;
  IF (SELECT count(*) FROM venues WHERE status <> 'published') <> 0 THEN RAISE EXCEPTION 'an unpublished venue is visible'; END IF;
  IF (SELECT count(*) FROM courts WHERE id::text ~ '^[ab]2000000-') <> 2 THEN RAISE EXCEPTION 'courts of published venues: expected 2'; END IF;
  IF (SELECT count(*) FROM venue_policies WHERE venue_id::text ~ '^[ab]1000000-') <> 1 THEN RAISE EXCEPTION 'venue policies: expected 1'; END IF;
  IF (SELECT count(*) FROM court_operating_hours WHERE court_id::text ~ '^[ab]2000000-') <> 1 THEN RAISE EXCEPTION 'operating hours of a draft venue are visible'; END IF;
  IF (SELECT count(*) FROM price_rules WHERE venue_id::text ~ '^[ab]1000000-') <> 1 OR (SELECT count(*) FROM price_rules WHERE status <> 'published') <> 0 THEN
    RAISE EXCEPTION 'only published price rules are visible';
  END IF;
  IF (SELECT count(*) FROM cancellation_policies WHERE venue_id::text ~ '^[ab]1000000-') <> 1 THEN RAISE EXCEPTION 'cancellation policy of a published venue is not visible'; END IF;
  IF (SELECT count(*) FROM court_occupancy WHERE court_id::text ~ '^[ab]2000000-') <> 1 THEN RAISE EXCEPTION 'busy intervals: expected 1 (draft venue hidden)'; END IF;
  IF (SELECT count(*) FROM bookings) + (SELECT count(*) FROM payment_intents) + (SELECT count(*) FROM booking_events) + (SELECT count(*) FROM refunds) <> 0 THEN
    RAISE EXCEPTION 'booking rows visible without a user';
  END IF;
END $$;

-- 2. The busy intervals expose court and time only.
DO $$ BEGIN
  PERFORM court_id, during, hold_expires_at FROM court_occupancy;
  BEGIN PERFORM source_id FROM court_occupancy; RAISE EXCEPTION 'source_id readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM source_type FROM court_occupancy; RAISE EXCEPTION 'source_type readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM organization_id FROM court_occupancy; RAISE EXCEPTION 'organization_id of occupancy readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM * FROM court_occupancy; RAISE EXCEPTION 'select * on occupancy allowed';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 3. Staff-only columns are not readable even on the customer's own rows.
DO $$ BEGIN
  BEGIN PERFORM verified_by FROM payment_intents; RAISE EXCEPTION 'verified_by readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM slip_sha256 FROM payment_intents; RAISE EXCEPTION 'slip_sha256 readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM actor_id FROM booking_events; RAISE EXCEPTION 'actor_id of events readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM reason FROM booking_events; RAISE EXCEPTION 'internal reason of events readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM requested_by FROM refunds; RAISE EXCEPTION 'requested_by of refunds readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM decided_by FROM refunds; RAISE EXCEPTION 'decided_by of refunds readable';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 4. Tables the customer must not read at all.
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['ledger_entries', 'ledger_transactions', 'ledger_accounts', 'audit_events', 'memberships', 'users', 'sessions',
                           'refresh_tokens', 'verification_challenges', 'auth_failures', 'security_events', 'payment_exceptions',
                           'booking_reschedules', 'idempotency_keys', 'court_blackouts', 'organizations', 'outbox_events', 'inbox_events', 'scheduled_jobs'] LOOP
    BEGIN
      EXECUTE format('SELECT 1 FROM %I LIMIT 1', t);
      RAISE EXCEPTION '% readable by the customer role', t;
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  END LOOP;
END $$;

-- 5. A user sees exactly their own booking rows.
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-000000000001';
DO $$ BEGIN
  IF (SELECT count(*) FROM bookings) <> 1 OR (SELECT id FROM bookings) <> 'a6000000-0000-0000-0000-000000000001' THEN RAISE EXCEPTION 'user 1 bookings'; END IF;
  IF (SELECT count(*) FROM payment_intents) <> 1 OR (SELECT id FROM payment_intents) <> 'a7000000-0000-0000-0000-000000000001' THEN RAISE EXCEPTION 'user 1 payment intents'; END IF;
  IF (SELECT count(*) FROM booking_events) <> 1 THEN RAISE EXCEPTION 'user 1 events'; END IF;
END $$;
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-000000000002';
DO $$ BEGIN
  IF (SELECT count(*) FROM bookings) <> 1 OR (SELECT id FROM bookings) <> 'a6000000-0000-0000-0000-000000000002' THEN RAISE EXCEPTION 'user 2 bookings'; END IF;
  IF (SELECT count(*) FROM payment_intents WHERE booking_id = 'a6000000-0000-0000-0000-000000000001') <> 0 THEN RAISE EXCEPTION 'user 2 sees user 1 intent'; END IF;
END $$;
-- a user of another organization's booking sees no other row either
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-000000000003';
DO $$ BEGIN
  IF (SELECT count(*) FROM bookings) <> 1 OR (SELECT count(*) FROM payment_intents) <> 0 THEN RAISE EXCEPTION 'user 3 rows'; END IF;
END $$;
-- an unknown user sees nothing of the booking tables
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-0000000000ff';
DO $$ BEGIN
  IF (SELECT count(*) FROM bookings) + (SELECT count(*) FROM payment_intents) + (SELECT count(*) FROM booking_events) <> 0 THEN RAISE EXCEPTION 'unknown user sees rows'; END IF;
END $$;

-- 6. The customer role writes nothing, anywhere.
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-000000000001';
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['venues', 'courts', 'venue_policies', 'court_operating_hours', 'price_rules', 'cancellation_policies', 'court_occupancy',
                           'bookings', 'payment_intents', 'booking_events', 'refunds', 'memberships', 'audit_events'] LOOP
    BEGIN EXECUTE format('DELETE FROM %I', t); RAISE EXCEPTION 'DELETE allowed on %', t;
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN EXECUTE format('UPDATE %I SET id = id', t); RAISE EXCEPTION 'UPDATE allowed on %', t;
    EXCEPTION WHEN insufficient_privilege THEN NULL; WHEN undefined_column THEN NULL; END;
  END LOOP;
  BEGIN INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
    VALUES ('d0000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 'a2000000-0000-0000-0000-000000000001',
            '2026-12-21 03:00+00', '2026-12-21 04:00+00', 'Asia/Bangkok', 'held', '{}', '{}', 1, 'THB');
    RAISE EXCEPTION 'INSERT allowed on bookings';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
    VALUES ('a2000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'booking', gen_random_uuid(), tstzrange('2026-12-22 03:00+00', '2026-12-22 04:00+00'));
    RAISE EXCEPTION 'INSERT allowed on court_occupancy';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 7. The role is switched only by membership: backspin_app may SET ROLE to it and back, the worker may not.
RESET ROLE;
DO $$ BEGIN
  IF NOT pg_has_role('backspin_app', 'backspin_customer', 'SET') THEN RAISE EXCEPTION 'backspin_app cannot switch to the customer role'; END IF;
  IF pg_has_role('backspin_app', 'backspin_customer', 'USAGE') THEN RAISE EXCEPTION 'backspin_app inherits the customer privileges'; END IF;
  IF pg_has_role('backspin_worker', 'backspin_customer', 'MEMBER') THEN RAISE EXCEPTION 'the worker is a member of the customer role'; END IF;
  IF (SELECT rolcanlogin OR rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole FROM pg_roles WHERE rolname = 'backspin_customer') THEN
    RAISE EXCEPTION 'the customer role has login, superuser, bypassrls or creation rights';
  END IF;
END $$;

-- 8. Completeness: every table in the public schema is classified. A table that is in neither list fails here, so a
--    table added later cannot be forgotten.
DO $$
DECLARE
  readable text[] := ARRAY['venues', 'venue_policies', 'courts', 'court_operating_hours', 'price_rules', 'cancellation_policies', 'court_occupancy',
                           'bookings', 'booking_events', 'payment_intents', 'refunds', 'notifications'];
  denied text[] := ARRAY['audit_events', 'auth_failures', 'booking_reschedules', 'court_blackouts', 'idempotency_keys', 'inbox_events', 'ledger_accounts',
                         'idempotent_responses', 'invitations', 'ledger_entries', 'ledger_transactions', 'memberships', 'organizations', 'outbox_events', 'payment_exceptions',
                         'refresh_tokens', 'scheduled_jobs', 'schema_migrations', 'security_events', 'sessions', 'users', 'verification_challenges'];
  t text;
BEGIN
  FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY 1 LOOP
    IF t <> ALL (readable) AND t <> ALL (denied) THEN RAISE EXCEPTION 'table % has no customer classification', t; END IF;
    IF t = ANY (readable) AND NOT has_any_column_privilege('backspin_customer', format('public.%I', t), 'SELECT') THEN
      RAISE EXCEPTION 'table % is classified readable but the customer role cannot read it', t;
    END IF;
    IF t = ANY (denied) AND has_any_column_privilege('backspin_customer', format('public.%I', t), 'SELECT') THEN
      RAISE EXCEPTION 'table % is classified denied but the customer role can read it', t;
    END IF;
    -- Slice 32: a player may mark their own notification read, so notifications.read_at (and no other column) is
    -- updatable. Everything else stays read-only.
    IF t = 'notifications' THEN
      IF NOT has_column_privilege('backspin_customer', 'public.notifications', 'read_at', 'UPDATE')
         OR has_column_privilege('backspin_customer', 'public.notifications', 'kind', 'UPDATE')
         OR has_column_privilege('backspin_customer', 'public.notifications', 'payload', 'UPDATE')
         OR has_column_privilege('backspin_customer', 'public.notifications', 'user_id', 'UPDATE')
         OR has_table_privilege('backspin_customer', 'public.notifications', 'INSERT, DELETE, TRUNCATE, REFERENCES, TRIGGER') THEN
        RAISE EXCEPTION 'notifications grants the customer role more than SELECT and UPDATE(read_at)';
      END IF;
      CONTINUE;
    END IF;
    IF has_any_column_privilege('backspin_customer', format('public.%I', t), 'INSERT, UPDATE')
       OR has_table_privilege('backspin_customer', format('public.%I', t), 'DELETE, TRUNCATE, REFERENCES, TRIGGER') THEN
      RAISE EXCEPTION 'table % grants the customer role more than SELECT', t;
    END IF;
  END LOOP;
END $$;

DO $$ BEGIN RAISE NOTICE 'rls_customer_test: all assertions passed'; END $$;

ROLLBACK;
