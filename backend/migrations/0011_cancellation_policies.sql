-- 0011: versioned venue cancellation policies (BR-007, T1-REQ-006, T1-AC-100, T1-AC-254). Forward-only; draft under
-- the slice 3 waiver extension. Values are venue data (DR-17, DR-25) and have no defaults. A published version is
-- never edited: a change is a new version, chosen by effective_from. Bookings copy the version in force into
-- bookings.policy_snapshot, so later versions never change an existing booking's refund outcome.
-- customer_tiers is an array of {"min_hours_before": int, "refund_percent": 0..100}; its order and ranges are
-- validated by the Go package, the database checks only its shape and the percent range of the venue path.

CREATE TABLE cancellation_policies (
  id                          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id             uuid        NOT NULL REFERENCES organizations (id),
  venue_id                    uuid        NOT NULL,
  version                     integer     NOT NULL CHECK (version > 0),
  status                      text        NOT NULL CHECK (status IN ('published', 'retired')),
  effective_from              timestamptz NOT NULL,
  customer_tiers              jsonb       NOT NULL CHECK (jsonb_typeof(customer_tiers) = 'array' AND jsonb_array_length(customer_tiers) > 0),
  venue_cancel_refund_percent smallint    NOT NULL CHECK (venue_cancel_refund_percent BETWEEN 0 AND 100),
  created_at                  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (venue_id, version),
  FOREIGN KEY (venue_id, organization_id) REFERENCES venues (id, organization_id)
);
CREATE INDEX cancellation_policies_venue_idx ON cancellation_policies (venue_id, effective_from);

CREATE FUNCTION cancellation_policies_immutable() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF NEW.status = 'retired' AND OLD.status = 'published'
     AND ROW(NEW.organization_id, NEW.venue_id, NEW.version, NEW.effective_from, NEW.customer_tiers, NEW.venue_cancel_refund_percent)
         IS NOT DISTINCT FROM
         ROW(OLD.organization_id, OLD.venue_id, OLD.version, OLD.effective_from, OLD.customer_tiers, OLD.venue_cancel_refund_percent) THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'cancellation policy % is immutable once published', OLD.id;
END
$$;
CREATE TRIGGER cancellation_policies_immutable BEFORE UPDATE ON cancellation_policies
  FOR EACH ROW EXECUTE FUNCTION cancellation_policies_immutable();

ALTER TABLE cancellation_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE cancellation_policies FORCE ROW LEVEL SECURITY;
CREATE POLICY cancellation_policies_select ON cancellation_policies FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY cancellation_policies_insert ON cancellation_policies FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
CREATE POLICY cancellation_policies_update ON cancellation_policies FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT ON cancellation_policies TO backspin_app;
GRANT UPDATE (status) ON cancellation_policies TO backspin_app;
GRANT SELECT ON cancellation_policies TO backspin_worker;
