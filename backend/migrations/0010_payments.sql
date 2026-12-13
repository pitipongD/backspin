-- 0010: manual bank-transfer slip payments (T1-REQ-007, BR-006, TJ-R1, T1-AC-258, T1-AC-259, T1-AC-261).
-- Forward-only; draft under the slice 2 waiver extension. Payment state is stored apart from booking state.
-- Only the 'bank_transfer_slip' method exists; provider methods arrive with DR-13/14. The amount comes from the
-- booking's quote and is immutable. A slip is a reference plus its SHA-256; no file is stored here.

CREATE FUNCTION payment_transition_allowed(from_status text, to_status text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS
$$
  SELECT (from_status, to_status) IN (
    ('created', 'pending'), ('created', 'cancelled'), ('created', 'expired'),
    ('pending', 'succeeded'), ('pending', 'failed'), ('pending', 'cancelled'), ('pending', 'expired')
  )
$$;

CREATE TABLE payment_intents (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id  uuid        NOT NULL REFERENCES organizations (id),
  booking_id       uuid        NOT NULL,
  method           text        NOT NULL CHECK (method IN ('bank_transfer_slip')),
  amount_minor     bigint      NOT NULL CHECK (amount_minor > 0),
  currency         char(3)     NOT NULL CHECK (currency = 'THB'),
  status           text        NOT NULL CHECK (status IN ('created', 'pending', 'succeeded', 'failed', 'expired', 'cancelled')),
  slip_ref         text,
  slip_sha256      text        CHECK (slip_sha256 ~ '^[0-9a-f]{64}$'),
  submitted_at     timestamptz,
  verified_by      uuid,
  verified_at      timestamptz,
  rejection_reason text,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, organization_id),
  FOREIGN KEY (booking_id, organization_id) REFERENCES bookings (id, organization_id)
);
-- At most one active intent per booking (T1-AC-261).
CREATE UNIQUE INDEX payment_intents_one_active ON payment_intents (booking_id) WHERE status IN ('created', 'pending');
-- The same slip cannot back two payments in one organization, unless the first was rejected.
CREATE UNIQUE INDEX payment_intents_slip_once ON payment_intents (organization_id, slip_sha256)
  WHERE slip_sha256 IS NOT NULL AND status <> 'failed';

CREATE FUNCTION payment_intents_guard() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF NEW.id <> OLD.id OR NEW.organization_id <> OLD.organization_id OR NEW.booking_id <> OLD.booking_id
     OR NEW.method <> OLD.method OR NEW.amount_minor <> OLD.amount_minor OR NEW.currency <> OLD.currency THEN
    RAISE EXCEPTION 'payment intent % is immutable apart from status and slip fields', OLD.id;
  END IF;
  IF NEW.status <> OLD.status AND NOT payment_transition_allowed(OLD.status, NEW.status) THEN
    RAISE EXCEPTION 'payment status transition % -> % is not allowed', OLD.status, NEW.status;
  END IF;
  RETURN NEW;
END
$$;
CREATE TRIGGER payment_intents_guard BEFORE UPDATE ON payment_intents FOR EACH ROW EXECUTE FUNCTION payment_intents_guard();

-- Work items for finance: a receipt that cannot confirm its booking, or an amount that differs from the quote.
-- Resolution (with approver and audit, T1-AC-264/265) is a later slice; this slice only opens them.
CREATE TABLE payment_exceptions (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL,
  payment_id      uuid        NOT NULL,
  kind            text        NOT NULL CHECK (kind IN ('late_payment', 'amount_mismatch')),
  status          text        NOT NULL CHECK (status IN ('open', 'resolved')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  resolved_at     timestamptz,
  resolution      text,
  FOREIGN KEY (payment_id, organization_id) REFERENCES payment_intents (id, organization_id)
);
CREATE UNIQUE INDEX payment_exceptions_one_open ON payment_exceptions (payment_id, kind) WHERE status = 'open';

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['payment_intents', 'payment_exceptions'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR SELECT TO backspin_app, backspin_worker USING (organization_id = ANY (app.current_org_ids()))', t || '_select', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR INSERT TO backspin_app WITH CHECK (organization_id = ANY (app.current_org_ids()))', t || '_insert', t);
    EXECUTE format('GRANT SELECT, INSERT ON %I TO backspin_app', t);
    EXECUTE format('GRANT SELECT ON %I TO backspin_worker', t);
  END LOOP;
END $$;
CREATE POLICY payment_intents_update ON payment_intents FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT UPDATE (status, slip_ref, slip_sha256, submitted_at, verified_by, verified_at, rejection_reason) ON payment_intents TO backspin_app;

-- Confirming a booking makes its occupancy permanent: the runtime role may clear hold_expires_at, and nothing else
-- on court_occupancy (an interval is never edited; ADR-014).
CREATE POLICY court_occupancy_update ON court_occupancy FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT UPDATE (hold_expires_at) ON court_occupancy TO backspin_app;
