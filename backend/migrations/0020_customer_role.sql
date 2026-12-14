-- 0020: the customer role (slice 19, ADR-013). Forward-only. Runs as the owner role.
-- backspin_customer reads public venue data and the caller's own booking rows, and writes nothing. It has no login:
-- backspin_app is a member (SET only, no inherited privileges) and switches with SET LOCAL ROLE inside a transaction,
-- so a handler mistake such as a missing WHERE user_id cannot reach another customer's rows.
-- Every other table is denied by having no grant; tests/sql/rls_customer_test.sql fails when a table is not classified.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'backspin_customer') THEN
    CREATE ROLE backspin_customer NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;
END
$$;
GRANT backspin_customer TO backspin_app WITH INHERIT FALSE, SET TRUE;

GRANT USAGE ON SCHEMA app TO backspin_customer;
GRANT EXECUTE ON FUNCTION app.current_user_id() TO backspin_customer;

-- Public data: published venues and what hangs off them.
CREATE POLICY venues_customer_select ON venues FOR SELECT TO backspin_customer
  USING (status = 'published');
CREATE POLICY venue_policies_customer_select ON venue_policies FOR SELECT TO backspin_customer
  USING (EXISTS (SELECT 1 FROM venues v WHERE v.id = venue_policies.venue_id));
CREATE POLICY courts_customer_select ON courts FOR SELECT TO backspin_customer
  USING (status IN ('active', 'maintenance') AND EXISTS (SELECT 1 FROM venues v WHERE v.id = courts.venue_id));
CREATE POLICY court_operating_hours_customer_select ON court_operating_hours FOR SELECT TO backspin_customer
  USING (EXISTS (SELECT 1 FROM courts c WHERE c.id = court_operating_hours.court_id));
CREATE POLICY price_rules_customer_select ON price_rules FOR SELECT TO backspin_customer
  USING (status = 'published' AND EXISTS (SELECT 1 FROM venues v WHERE v.id = price_rules.venue_id));
CREATE POLICY cancellation_policies_customer_select ON cancellation_policies FOR SELECT TO backspin_customer
  USING (status = 'published' AND EXISTS (SELECT 1 FROM venues v WHERE v.id = cancellation_policies.venue_id));
CREATE POLICY court_occupancy_customer_select ON court_occupancy FOR SELECT TO backspin_customer
  USING (EXISTS (SELECT 1 FROM courts c WHERE c.id = court_occupancy.court_id));

-- Own rows: the booking's user decides; intents, events and refunds follow their booking (which is itself filtered).
CREATE POLICY bookings_customer_select ON bookings FOR SELECT TO backspin_customer
  USING (user_id = app.current_user_id());
CREATE POLICY payment_intents_customer_select ON payment_intents FOR SELECT TO backspin_customer
  USING (EXISTS (SELECT 1 FROM bookings b WHERE b.id = payment_intents.booking_id));
CREATE POLICY booking_events_customer_select ON booking_events FOR SELECT TO backspin_customer
  USING (EXISTS (SELECT 1 FROM bookings b WHERE b.id = booking_events.booking_id));
CREATE POLICY refunds_customer_select ON refunds FOR SELECT TO backspin_customer
  USING (EXISTS (SELECT 1 FROM bookings b WHERE b.id = refunds.booking_id));

-- Grants: SELECT only. Columns that identify other tenants' sources or staff actions are left out.
GRANT SELECT ON venues, venue_policies, courts, court_operating_hours, price_rules, cancellation_policies, bookings TO backspin_customer;
GRANT SELECT (court_id, during, hold_expires_at) ON court_occupancy TO backspin_customer;
GRANT SELECT (id, booking_id, method, amount_minor, currency, status, slip_ref, submitted_at, verified_at, rejection_reason, created_at)
  ON payment_intents TO backspin_customer;
GRANT SELECT (id, booking_id, from_status, to_status, at) ON booking_events TO backspin_customer;
GRANT SELECT (id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, policy_version, requested_at)
  ON refunds TO backspin_customer;
