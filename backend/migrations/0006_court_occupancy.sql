-- 0006: court occupancy, the single blocking mechanism for a court (ADR-014; BR-003, BR-004). Forward-only;
-- draft under the slice 1 waiver extension. Half-open ranges in UTC; the exclusion constraint decides who wins a
-- race. The turnover buffer is applied by the writer as a trailing pad. source_id has no foreign key yet: the
-- bookings table arrives with item 8, and a blackout may own several rows (one per free sub-range).
-- Only the booking, courts and scheduling services write this table (ADR-014 item 10): the runtime role may insert
-- and delete rows, nobody may update them, and the worker may delete expired holds.

CREATE TABLE court_occupancy (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  court_id        uuid        NOT NULL,
  organization_id uuid        NOT NULL,
  source_type     text        NOT NULL CHECK (source_type IN ('booking', 'blackout', 'tournament_block')),
  source_id       uuid        NOT NULL,
  during          tstzrange   NOT NULL CHECK (NOT isempty(during) AND lower_inc(during) AND NOT upper_inc(during)
                                              AND NOT lower_inf(during) AND NOT upper_inf(during)),
  hold_expires_at timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (court_id, organization_id) REFERENCES courts (id, organization_id),
  EXCLUDE USING gist (court_id WITH =, during WITH &&)
);
-- One occupancy row per booking (a retried hold never creates a second one).
CREATE UNIQUE INDEX court_occupancy_one_per_booking ON court_occupancy (source_id) WHERE source_type = 'booking';
CREATE INDEX court_occupancy_expiry_idx ON court_occupancy (hold_expires_at) WHERE hold_expires_at IS NOT NULL;

ALTER TABLE court_occupancy ENABLE ROW LEVEL SECURITY;
ALTER TABLE court_occupancy FORCE ROW LEVEL SECURITY;
CREATE POLICY court_occupancy_select ON court_occupancy FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY court_occupancy_insert ON court_occupancy FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
CREATE POLICY court_occupancy_delete ON court_occupancy FOR DELETE TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT, DELETE ON court_occupancy TO backspin_app;
GRANT SELECT, DELETE ON court_occupancy TO backspin_worker;
