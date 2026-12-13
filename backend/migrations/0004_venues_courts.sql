-- 0004: venues, venue policy values, courts and weekly operating hours (Phase 1 slice 1; BR-002, BR-003, ADR-013).
-- Forward-only. Draft under the slice 1 waiver extension (CHANGE_RECORDS/2026-12-13-phase-1-slice-1-waiver-extension.md).
-- No venue data is seeded here; Troops values live in backend/seeds (dev only). Venue-local times are `time`
-- columns read in venues.timezone (IANA). Court attribute catalogues (surface, lighting) are open (REQ-003 OD-4),
-- so they are plain columns for now. Overnight windows are refused until REQ-003 OD-3 is decided.

CREATE TABLE venues (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  name            text        NOT NULL CHECK (length(btrim(name)) > 0),
  timezone        text        NOT NULL CHECK (length(btrim(timezone)) > 0),
  status          text        NOT NULL DEFAULT 'draft' CHECK (status IN
                    ('draft', 'pending_review', 'approved', 'published', 'rejected', 'suspended', 'unpublished', 'archived')),
  version         integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, organization_id)
);

-- Venue policy values (DR-25): configurable per venue, never constants in code. No defaults on purpose.
CREATE TABLE venue_policies (
  venue_id             uuid        PRIMARY KEY,
  organization_id      uuid        NOT NULL,
  slot_minutes         integer     NOT NULL CHECK (slot_minutes > 0),
  booking_horizon_days integer     NOT NULL CHECK (booking_horizon_days > 0),
  hold_ttl_seconds     integer     NOT NULL CHECK (hold_ttl_seconds > 0),
  buffer_minutes       integer     NOT NULL CHECK (buffer_minutes >= 0),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (venue_id, organization_id) REFERENCES venues (id, organization_id)
);

CREATE TABLE courts (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  venue_id        uuid        NOT NULL,
  organization_id uuid        NOT NULL,
  name            text        NOT NULL CHECK (length(btrim(name)) > 0),
  surface         text,
  indoor_outdoor  text        CHECK (indoor_outdoor IN ('indoor', 'outdoor')),
  lighting        boolean,
  capacity        smallint    CHECK (capacity > 0),
  status          text        NOT NULL DEFAULT 'draft' CHECK (status IN
                    ('draft', 'active', 'maintenance', 'suspended', 'archived')),
  version         integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, organization_id),
  UNIQUE (id, venue_id, organization_id),
  FOREIGN KEY (venue_id, organization_id) REFERENCES venues (id, organization_id)
);
CREATE INDEX courts_venue_idx ON courts (venue_id);

CREATE TABLE court_operating_hours (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  court_id        uuid        NOT NULL,
  organization_id uuid        NOT NULL,
  weekday         smallint    NOT NULL CHECK (weekday BETWEEN 0 AND 6), -- 0 = Sunday, as in ISO-less PostgreSQL EXTRACT(dow)
  local_open      time        NOT NULL,
  local_close     time        NOT NULL,
  effective_from  date        NOT NULL,
  effective_to    date,
  CHECK (local_open < local_close),
  CHECK (effective_to IS NULL OR effective_to >= effective_from),
  FOREIGN KEY (court_id, organization_id) REFERENCES courts (id, organization_id)
);
CREATE INDEX court_operating_hours_court_idx ON court_operating_hours (court_id, weekday);

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['venues', 'venue_policies', 'courts', 'court_operating_hours'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR SELECT TO backspin_app, backspin_worker USING (organization_id = ANY (app.current_org_ids()))', t || '_select', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR INSERT TO backspin_app WITH CHECK (organization_id = ANY (app.current_org_ids()))', t || '_insert', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR UPDATE TO backspin_app USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()))', t || '_update', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE ON %I TO backspin_app', t);
    EXECUTE format('GRANT SELECT ON %I TO backspin_worker', t);
  END LOOP;
END $$;
-- No DELETE grant: venues and courts are archived, never deleted. Operating-hour windows are replaced by
-- closing the old window with effective_to and adding a new one (history stays readable).
