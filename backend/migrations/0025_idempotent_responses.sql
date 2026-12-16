-- Slice 33: idempotent replay for write routes. The first 2xx answer of a keyed request is stored under the caller and
-- the key; a retry with the same request gets it back byte for byte, the same key with another request is refused.
-- The table is the caller's own: the application role inserts and reads rows whose actor is the caller, nobody updates
-- or deletes, the worker and customer roles have no access. No expiry and no cleanup yet. Forward-only.

CREATE TABLE idempotent_responses (
  id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  actor_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  key_hash     text        NOT NULL,
  scope        text        NOT NULL,
  request_hash text        NOT NULL,
  status       smallint    NOT NULL CHECK (status BETWEEN 200 AND 299),
  body         bytea       NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (actor_id, key_hash)
);

ALTER TABLE idempotent_responses ENABLE ROW LEVEL SECURITY;
ALTER TABLE idempotent_responses FORCE ROW LEVEL SECURITY;

-- Actor mode (slice 21 convention): denied while app.actor = 'customer'. The wrapper runs outside actor mode.
CREATE POLICY idempotent_responses_customer_actor_all ON idempotent_responses AS RESTRICTIVE FOR ALL TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer') WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer');
CREATE POLICY idempotent_responses_select ON idempotent_responses FOR SELECT TO backspin_app
  USING (actor_id = app.current_user_id());
CREATE POLICY idempotent_responses_insert ON idempotent_responses FOR INSERT TO backspin_app
  WITH CHECK (actor_id = app.current_user_id());
GRANT SELECT, INSERT ON idempotent_responses TO backspin_app;
