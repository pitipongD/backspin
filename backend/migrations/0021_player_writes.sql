-- 0021: player writes (slice 20, ADR-013, ADR-014). Forward-only. Runs as the owner role.
-- A player's hold, payment intent and slip run the existing services as backspin_app in the venue organization's
-- tenant context (a member's view). The application sets app.actor = 'customer' for those calls; the RESTRICTIVE
-- policies below then confine what the app role may write. They guard against bugs in the calling code, not against
-- code that can leave the setting unset. They apply to backspin_app only: the worker and staff paths are unchanged.

-- Display copy of the hold expiry (occupancy stays the source of truth for blocking). The customer role reads it
-- through its table grant on bookings; the app and worker roles keep it in step.
ALTER TABLE bookings ADD COLUMN hold_expires_at timestamptz;
UPDATE bookings b SET hold_expires_at = o.hold_expires_at
  FROM court_occupancy o WHERE o.source_type = 'booking' AND o.source_id = b.id AND o.hold_expires_at IS NOT NULL;
GRANT UPDATE (hold_expires_at) ON bookings TO backspin_app, backspin_worker;

CREATE FUNCTION app.current_actor() RETURNS text
LANGUAGE sql STABLE AS
$$ SELECT NULLIF(current_setting('app.actor', true), '') $$;
GRANT EXECUTE ON FUNCTION app.current_actor() TO backspin_app;

DO $$
DECLARE t text;
BEGIN
  -- Denied for every command in actor mode.
  FOREACH t IN ARRAY ARRAY['audit_events', 'booking_reschedules', 'court_blackouts', 'ledger_accounts', 'ledger_entries', 'ledger_transactions',
                           'memberships', 'payment_exceptions', 'refunds'] LOOP
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR ALL TO backspin_app
      USING (app.current_actor() IS DISTINCT FROM 'customer') WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer')$f$, t || '_customer_actor_all', t);
  END LOOP;
  -- Readable (the services need configuration), never writable in actor mode.
  FOREACH t IN ARRAY ARRAY['cancellation_policies', 'court_operating_hours', 'courts', 'organizations', 'price_rules', 'venue_policies', 'venues'] LOOP
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR INSERT TO backspin_app WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer')$f$, t || '_customer_actor_insert', t);
    -- USING stays open on purpose: SELECT ... FOR SHARE/UPDATE applies the UPDATE policy's USING, and a closed USING
    -- silently makes the lock a no-op (the court lock of ADR-014 item 5 depends on it). WITH CHECK refuses the write.
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR UPDATE TO backspin_app
      USING (true) WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer')$f$, t || '_customer_actor_update', t);
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR DELETE TO backspin_app USING (app.current_actor() IS DISTINCT FROM 'customer')$f$, t || '_customer_actor_delete', t);
  END LOOP;
END $$;

-- Writable in actor mode only on the caller's own rows. Reads stay organization-wide: the services compare against
-- other customers' rows (overlap and duplicate-slip checks).
DO $$
DECLARE t text; rule text;
BEGIN
  FOR t, rule IN SELECT * FROM (VALUES
    ('bookings',        'user_id = app.current_user_id()'),
    ('booking_events',  'EXISTS (SELECT 1 FROM bookings b WHERE b.id = booking_events.booking_id AND b.user_id = app.current_user_id())'),
    ('payment_intents', 'EXISTS (SELECT 1 FROM bookings b WHERE b.id = payment_intents.booking_id AND b.user_id = app.current_user_id())'),
    ('court_occupancy', $r$source_type = 'booking' AND EXISTS (SELECT 1 FROM bookings b WHERE b.id = court_occupancy.source_id AND b.user_id = app.current_user_id())$r$),
    ('idempotency_keys','actor_id = app.current_user_id()')) AS v(t, r) LOOP
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR INSERT TO backspin_app WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer' OR (%s))$f$, t || '_customer_actor_insert', t, rule);
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR UPDATE TO backspin_app
      USING (app.current_actor() IS DISTINCT FROM 'customer' OR (%s)) WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer' OR (%s))$f$, t || '_customer_actor_update', t, rule, rule);
    EXECUTE format($f$CREATE POLICY %I ON %I AS RESTRICTIVE FOR DELETE TO backspin_app USING (app.current_actor() IS DISTINCT FROM 'customer' OR (%s))$f$, t || '_customer_actor_delete', t, rule);
  END LOOP;
END $$;
