-- Slice 4: reschedule of a confirmed booking (TJ-R3, BR-004, BR-007). Reschedule limit and minimum notice are venue
-- data inside the versioned cancellation policy; bookings read them from their own snapshot only.

ALTER TABLE cancellation_policies
  ADD COLUMN reschedule_limit smallint CHECK (reschedule_limit >= 0),
  ADD COLUMN reschedule_min_notice_hours integer CHECK (reschedule_min_notice_hours >= 0),
  ADD CONSTRAINT cancellation_policies_reschedule_pair
    CHECK ((reschedule_limit IS NULL) = (reschedule_min_notice_hours IS NULL));

CREATE OR REPLACE FUNCTION cancellation_policies_immutable() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF NEW.status = 'retired' AND OLD.status = 'published'
     AND ROW(NEW.organization_id, NEW.venue_id, NEW.version, NEW.effective_from, NEW.customer_tiers, NEW.venue_cancel_refund_percent,
             NEW.reschedule_limit, NEW.reschedule_min_notice_hours)
         IS NOT DISTINCT FROM
         ROW(OLD.organization_id, OLD.venue_id, OLD.version, OLD.effective_from, OLD.customer_tiers, OLD.venue_cancel_refund_percent,
             OLD.reschedule_limit, OLD.reschedule_min_notice_hours) THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'cancellation policy % is immutable once published', OLD.id;
END
$$;

-- A booking's court and interval may now change, but only as a recorded reschedule: while confirmed, one at a time
-- (reschedule_count + 1), together with a booking_reschedules row that names exactly the old and the new values.
-- The price, quote and policy snapshots, venue and owner stay immutable. Whether the limit and notice were respected
-- is decided by the service from the booking's own snapshot; the database guarantees the record and the sequence.
ALTER TABLE bookings ADD COLUMN reschedule_count integer NOT NULL DEFAULT 0 CHECK (reschedule_count >= 0);

CREATE TABLE booking_reschedules (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL,
  booking_id      uuid        NOT NULL,
  reschedule_no   integer     NOT NULL CHECK (reschedule_no > 0),
  from_court_id   uuid        NOT NULL,
  from_starts_at  timestamptz NOT NULL,
  from_ends_at    timestamptz NOT NULL,
  to_court_id     uuid        NOT NULL,
  to_starts_at    timestamptz NOT NULL,
  to_ends_at      timestamptz NOT NULL,
  actor_id        uuid        NOT NULL,
  reason          text        NOT NULL CHECK (length(btrim(reason)) > 0),
  at              timestamptz NOT NULL DEFAULT now(),
  UNIQUE (booking_id, reschedule_no),
  CHECK (from_starts_at < from_ends_at AND to_starts_at < to_ends_at),
  CHECK ((from_court_id, from_starts_at, from_ends_at) IS DISTINCT FROM (to_court_id, to_starts_at, to_ends_at)),
  FOREIGN KEY (booking_id, organization_id) REFERENCES bookings (id, organization_id)
);
CREATE INDEX booking_reschedules_booking_idx ON booking_reschedules (booking_id, reschedule_no);

ALTER TABLE booking_reschedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_reschedules FORCE ROW LEVEL SECURITY;
CREATE POLICY booking_reschedules_select ON booking_reschedules FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY booking_reschedules_insert ON booking_reschedules FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT ON booking_reschedules TO backspin_app;
GRANT SELECT ON booking_reschedules TO backspin_worker;
GRANT UPDATE (court_id, starts_at, ends_at, reschedule_count) ON bookings TO backspin_app;

-- A history row without the move it describes is refused at commit.
CREATE FUNCTION booking_reschedules_matches_booking() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM bookings b WHERE b.id = NEW.booking_id AND b.reschedule_count >= NEW.reschedule_no) THEN
    RAISE EXCEPTION 'reschedule % of booking % has no matching move', NEW.reschedule_no, NEW.booking_id;
  END IF;
  RETURN NULL;
END
$$;
CREATE CONSTRAINT TRIGGER booking_reschedules_matches_booking AFTER INSERT ON booking_reschedules
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION booking_reschedules_matches_booking();

CREATE OR REPLACE FUNCTION bookings_guard() RETURNS trigger LANGUAGE plpgsql AS
$$
DECLARE moved boolean;
BEGIN
  IF NEW.id <> OLD.id OR NEW.user_id <> OLD.user_id OR NEW.organization_id <> OLD.organization_id
     OR NEW.venue_id <> OLD.venue_id OR NEW.timezone <> OLD.timezone OR NEW.quote_snapshot <> OLD.quote_snapshot
     OR NEW.policy_snapshot <> OLD.policy_snapshot OR NEW.price_total_minor <> OLD.price_total_minor
     OR NEW.currency <> OLD.currency OR NEW.channel <> OLD.channel THEN
    RAISE EXCEPTION 'booking % is immutable apart from its status and a recorded reschedule', OLD.id;
  END IF;
  moved := NEW.court_id <> OLD.court_id OR NEW.starts_at <> OLD.starts_at OR NEW.ends_at <> OLD.ends_at
           OR NEW.reschedule_count <> OLD.reschedule_count;
  IF moved THEN
    IF OLD.status <> 'confirmed' OR NEW.status <> OLD.status
       OR NEW.reschedule_count <> OLD.reschedule_count + 1
       OR NOT EXISTS (SELECT 1 FROM booking_reschedules r
                      WHERE r.booking_id = NEW.id AND r.reschedule_no = NEW.reschedule_count
                        AND r.from_court_id = OLD.court_id AND r.from_starts_at = OLD.starts_at AND r.from_ends_at = OLD.ends_at
                        AND r.to_court_id = NEW.court_id AND r.to_starts_at = NEW.starts_at AND r.to_ends_at = NEW.ends_at) THEN
      RAISE EXCEPTION 'booking % is immutable apart from its status and a recorded reschedule', OLD.id;
    END IF;
    NEW.version := OLD.version + 1;
    NEW.updated_at := now();
    RETURN NEW;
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
