-- 0007: court blackouts, the record of maintenance or closure intervals (REQ-003, ADR-014 item 6). Forward-only;
-- draft under the slice 1 waiver extension. The blocking itself lives in court_occupancy (source_type 'blackout',
-- source_id = this row's id, one occupancy row per free sub-range). A reason is mandatory. Rows are never updated
-- or deleted by the runtime role; lifting a blackout is a later, separately designed action.

CREATE TABLE court_blackouts (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  court_id        uuid        NOT NULL,
  organization_id uuid        NOT NULL,
  during          tstzrange   NOT NULL CHECK (NOT isempty(during) AND lower_inc(during) AND NOT upper_inc(during)
                                              AND NOT lower_inf(during) AND NOT upper_inf(during)),
  reason          text        NOT NULL CHECK (length(btrim(reason)) > 0),
  created_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (court_id, organization_id) REFERENCES courts (id, organization_id)
);
CREATE INDEX court_blackouts_court_idx ON court_blackouts (court_id);

ALTER TABLE court_blackouts ENABLE ROW LEVEL SECURITY;
ALTER TABLE court_blackouts FORCE ROW LEVEL SECURITY;
CREATE POLICY court_blackouts_select ON court_blackouts FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY court_blackouts_insert ON court_blackouts FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT ON court_blackouts TO backspin_app;
GRANT SELECT ON court_blackouts TO backspin_worker;
