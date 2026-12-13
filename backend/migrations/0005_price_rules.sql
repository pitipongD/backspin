-- 0005: versioned price rules (T1-REQ-006, BR-005, DR-28). Forward-only; draft under the slice 1 waiver extension.
-- A rule prices `per_minutes` of court time inside a local time window on selected weekdays. A rule with court_id
-- is more specific than a venue-wide rule; a rule with an explicit date range is more specific than a weekly
-- pattern (DR-28). Equal-specificity overlaps are rejected when a rule is published (application, pricing package).
-- Money is integer minor units plus an ISO currency (BR-005). Published rules are immutable except for retiring
-- them; a price change is a new rule version.

CREATE TABLE price_rules (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  venue_id        uuid        NOT NULL,
  court_id        uuid,
  organization_id uuid        NOT NULL,
  version         integer     NOT NULL CHECK (version >= 1),
  status          text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'retired')),
  weekday_mask    smallint    NOT NULL CHECK (weekday_mask BETWEEN 1 AND 127), -- bit 0 = Sunday ... bit 6 = Saturday
  from_minute     smallint    NOT NULL CHECK (from_minute BETWEEN 0 AND 1439), -- local minute of day, inclusive
  to_minute       smallint    NOT NULL CHECK (to_minute BETWEEN 1 AND 1440),   -- exclusive; 1440 = end of day
  date_from       date,
  date_to         date,
  amount_minor    bigint      NOT NULL CHECK (amount_minor >= 0),
  currency        char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  per_minutes     integer     NOT NULL CHECK (per_minutes > 0),
  created_at      timestamptz NOT NULL DEFAULT now(),
  CHECK (from_minute < to_minute),
  CHECK ((date_from IS NULL) = (date_to IS NULL)),
  CHECK (date_to IS NULL OR date_to >= date_from),
  FOREIGN KEY (venue_id, organization_id) REFERENCES venues (id, organization_id),
  FOREIGN KEY (court_id, venue_id, organization_id) REFERENCES courts (id, venue_id, organization_id)
);
CREATE INDEX price_rules_venue_idx ON price_rules (venue_id, status);

CREATE FUNCTION price_rules_immutable() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF OLD.status IN ('published', 'retired') THEN
    IF NEW.status = 'retired' AND OLD.status = 'published'
       AND ROW(NEW.venue_id, NEW.court_id, NEW.organization_id, NEW.version, NEW.weekday_mask, NEW.from_minute,
               NEW.to_minute, NEW.date_from, NEW.date_to, NEW.amount_minor, NEW.currency, NEW.per_minutes)
           IS NOT DISTINCT FROM
           ROW(OLD.venue_id, OLD.court_id, OLD.organization_id, OLD.version, OLD.weekday_mask, OLD.from_minute,
               OLD.to_minute, OLD.date_from, OLD.date_to, OLD.amount_minor, OLD.currency, OLD.per_minutes) THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'price rule % is immutable once published', OLD.id;
  END IF;
  RETURN NEW;
END
$$;
CREATE TRIGGER price_rules_immutable BEFORE UPDATE ON price_rules
  FOR EACH ROW EXECUTE FUNCTION price_rules_immutable();

ALTER TABLE price_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE price_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY price_rules_select ON price_rules FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY price_rules_insert ON price_rules FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
CREATE POLICY price_rules_update ON price_rules FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT, UPDATE ON price_rules TO backspin_app;
GRANT SELECT ON price_rules TO backspin_worker;
