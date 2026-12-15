-- Slice 32: in-app notifications for players. The outbox worker writes them (insert only); a player reads their own
-- and marks them read (the read_at column only). Nobody deletes or edits anything else; the application role has no
-- access. The payload holds identifiers, times and amounts only: no name, email, phone, user or organization id (the
-- user is the column). Forward-only; earlier migrations are not edited.

CREATE TABLE notifications (
  id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  kind        text        NOT NULL CHECK (kind IN ('booking_confirmed', 'booking_rescheduled', 'booking_cancelled_by_venue')),
  booking_id  uuid        NOT NULL,
  payload     jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(payload) = 'object'),
  dedupe_key  text        NOT NULL CHECK (length(dedupe_key) BETWEEN 1 AND 200),
  created_at  timestamptz NOT NULL DEFAULT now(),
  read_at     timestamptz,
  UNIQUE (user_id, dedupe_key)
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC, id);

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications FORCE ROW LEVEL SECURITY;

-- Actor mode (slice 21 convention): every table with row level security carries a restrictive policy denying the
-- API role while app.actor = 'customer'. backspin_app has no grant on this table either; this keeps the completeness
-- test of rls_customer_actor_test.sql true to its rule.
CREATE POLICY notifications_customer_actor_all ON notifications AS RESTRICTIVE FOR ALL TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer') WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer');
CREATE POLICY notifications_worker_insert ON notifications FOR INSERT TO backspin_worker WITH CHECK (true);
CREATE POLICY notifications_customer_select ON notifications FOR SELECT TO backspin_customer
  USING (user_id = app.current_user_id());
CREATE POLICY notifications_customer_update ON notifications FOR UPDATE TO backspin_customer
  USING (user_id = app.current_user_id()) WITH CHECK (user_id = app.current_user_id());

GRANT INSERT ON notifications TO backspin_worker;
GRANT SELECT ON notifications TO backspin_customer;
GRANT UPDATE (read_at) ON notifications TO backspin_customer;
