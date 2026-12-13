-- 0009: bookings, transition log and idempotency keys (T1-REQ-005, BR-004, BR-005, T1-AC-093, T1-AC-243).
-- Forward-only; draft under the slice 2 waiver extension. The transition table below is the [PROPOSED] table of
-- REQ-005 section 5; transitions out of `disputed` are not in that table and are left closed until DR-53 is decided.
-- Row visibility is by organization only for now: the player-side (owning user) policy waits for identity (DR-04).
-- user_id has no foreign key until an identity table exists. court_occupancy.source_id stays without a foreign key
-- because blackouts and tournament blocks share the table; the occupancy consistency check covers the link.

CREATE FUNCTION booking_transition_allowed(from_status text, to_status text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS
$$
  SELECT (from_status, to_status) IN (
    ('draft', 'held'), ('draft', 'cancelled'),
    ('held', 'awaiting_payment'), ('held', 'expired'), ('held', 'cancelled'),
    ('awaiting_payment', 'confirmed'), ('awaiting_payment', 'expired'), ('awaiting_payment', 'cancelled'),
    ('awaiting_payment', 'rejected'),
    ('confirmed', 'checked_in'), ('confirmed', 'cancelled'), ('confirmed', 'no_show'),
    ('checked_in', 'completed'),
    ('completed', 'disputed'), ('no_show', 'disputed'), ('cancelled', 'disputed')
  )
$$;

CREATE TABLE bookings (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id           uuid        NOT NULL,
  organization_id   uuid        NOT NULL REFERENCES organizations (id),
  venue_id          uuid        NOT NULL,
  court_id          uuid        NOT NULL,
  starts_at         timestamptz NOT NULL,
  ends_at           timestamptz NOT NULL,
  timezone          text        NOT NULL CHECK (length(btrim(timezone)) > 0),
  status            text        NOT NULL CHECK (status IN ('draft', 'held', 'awaiting_payment', 'confirmed', 'checked_in',
                                  'completed', 'expired', 'cancelled', 'rejected', 'no_show', 'disputed')),
  channel           text        NOT NULL DEFAULT 'player' CHECK (channel IN ('player')),
  quote_snapshot    jsonb       NOT NULL,
  policy_snapshot   jsonb       NOT NULL,
  price_total_minor bigint      NOT NULL CHECK (price_total_minor >= 0),
  currency          char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  version           integer     NOT NULL DEFAULT 1,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  CHECK (starts_at < ends_at),
  UNIQUE (id, organization_id),
  FOREIGN KEY (court_id, venue_id, organization_id) REFERENCES courts (id, venue_id, organization_id)
);
CREATE INDEX bookings_court_starts_idx ON bookings (court_id, starts_at);
CREATE INDEX bookings_user_created_idx ON bookings (user_id, created_at);
CREATE INDEX bookings_org_status_idx ON bookings (organization_id, status, starts_at);

CREATE FUNCTION bookings_guard() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF NEW.id <> OLD.id OR NEW.user_id <> OLD.user_id OR NEW.organization_id <> OLD.organization_id
     OR NEW.venue_id <> OLD.venue_id OR NEW.court_id <> OLD.court_id OR NEW.starts_at <> OLD.starts_at
     OR NEW.ends_at <> OLD.ends_at OR NEW.timezone <> OLD.timezone OR NEW.quote_snapshot <> OLD.quote_snapshot
     OR NEW.policy_snapshot <> OLD.policy_snapshot OR NEW.price_total_minor <> OLD.price_total_minor
     OR NEW.currency <> OLD.currency OR NEW.channel <> OLD.channel THEN
    RAISE EXCEPTION 'booking % is immutable apart from its status', OLD.id;
  END IF;
  IF NEW.status <> OLD.status THEN
    IF NOT booking_transition_allowed(OLD.status, NEW.status) THEN
      RAISE EXCEPTION 'booking status transition % -> % is not allowed', OLD.status, NEW.status;
    END IF;
    NEW.version := OLD.version + 1;
    NEW.updated_at := now();
  END IF;
  RETURN NEW;
END
$$;
CREATE TRIGGER bookings_guard BEFORE UPDATE ON bookings FOR EACH ROW EXECUTE FUNCTION bookings_guard();

CREATE TABLE booking_events (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  booking_id      uuid        NOT NULL,
  organization_id uuid        NOT NULL,
  from_status     text        NOT NULL,
  to_status       text        NOT NULL,
  actor_id        uuid,
  reason          text        NOT NULL DEFAULT '',
  at              timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (booking_id, organization_id) REFERENCES bookings (id, organization_id)
);
CREATE INDEX booking_events_booking_idx ON booking_events (booking_id, at);

CREATE TABLE idempotency_keys (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  scope           text        NOT NULL,
  actor_id        uuid        NOT NULL,
  key_hash        text        NOT NULL,
  request_hash    text        NOT NULL,
  response_ref    text,
  created_at      timestamptz NOT NULL DEFAULT now(),
  expires_at      timestamptz NOT NULL,
  UNIQUE (scope, actor_id, key_hash)
);

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['bookings', 'booking_events', 'idempotency_keys'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR SELECT TO backspin_app, backspin_worker USING (organization_id = ANY (app.current_org_ids()))', t || '_select', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR INSERT TO backspin_app WITH CHECK (organization_id = ANY (app.current_org_ids()))', t || '_insert', t);
    EXECUTE format('GRANT SELECT, INSERT ON %I TO backspin_app', t);
    EXECUTE format('GRANT SELECT ON %I TO backspin_worker', t);
  END LOOP;
END $$;
CREATE POLICY bookings_update ON bookings FOR UPDATE TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT UPDATE (status) ON bookings TO backspin_app, backspin_worker;
-- The guard trigger bumps version and updated_at, so those columns need no direct grant. No DELETE anywhere;
-- booking_events and idempotency_keys are insert-only.
