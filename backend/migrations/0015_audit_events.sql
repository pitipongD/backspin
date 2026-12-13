-- Slice 6: append-only audit events (BR-017, T1-REQ-021, T1-AC-064, 110, 111, 275). Draft under the slice 6 waiver
-- extension; the field list is [PROPOSED] in REQ-021 section 7. Events hold references and small non-personal facts
-- (ids, status, versions, amounts), never names, contact data, slip files or bank references. The actor is an
-- unchecked identifier until identity exists (DR-04). Hash chaining or external storage (OD-4) is not built.

CREATE TABLE audit_events (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  seq             bigint      GENERATED ALWAYS AS IDENTITY,   -- insertion order; occurred_at is the caller's business time
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  occurred_at     timestamptz NOT NULL DEFAULT now(),
  recorded_at     timestamptz NOT NULL DEFAULT now(),         -- the database clock at insertion; callers cannot set it
  actor_type      text        NOT NULL CHECK (actor_type IN ('user', 'system')),
  actor_id        uuid,
  action          text        NOT NULL CHECK (length(btrim(action)) > 0),
  target_type     text        NOT NULL CHECK (length(btrim(target_type)) > 0),
  target_id       uuid        NOT NULL,
  reason          text        NOT NULL CHECK (length(btrim(reason)) > 0),
  correlation_id  text        NOT NULL CHECK (length(btrim(correlation_id)) > 0),
  detail          jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(detail) = 'object'),
  CHECK ((actor_type = 'user') = (actor_id IS NOT NULL))
);
CREATE INDEX audit_events_org_seq_idx ON audit_events (organization_id, seq);
CREATE INDEX audit_events_target_idx ON audit_events (organization_id, target_type, target_id);

-- Nobody changes or removes an audit row through SQL, the table owner included. (A superuser can still disable
-- triggers; protection against that belongs to storage and backup level, REQ-021 section 7.)
CREATE FUNCTION audit_events_append_only() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  RAISE EXCEPTION 'audit events are append-only';
END
$$;
CREATE TRIGGER audit_events_append_only BEFORE UPDATE OR DELETE ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_events_select ON audit_events FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY audit_events_insert ON audit_events FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT ON audit_events TO backspin_app;
GRANT SELECT ON audit_events TO backspin_worker;
