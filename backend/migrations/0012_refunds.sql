-- 0012: refunds (T1-REQ-007, BR-006, BR-007, T1-AC-025, T1-AC-134, T1-AC-260). Forward-only; draft under the slice 3
-- waiver extension. Refund state is separate from payment and booking state. Amounts come from the policy snapshot
-- (calculated by the server); the database enforces what must hold whatever the code does: a decision by a person
-- other than the requester, a legal state machine, immutable amounts, and total refunds never above the amount
-- received. Every refund needs a second person until DR-16 sets a threshold. Completing a refund posts a
-- compensating ledger transaction (done by the service, not here).

CREATE FUNCTION refund_transition_allowed(from_status text, to_status text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS
$$
  SELECT (from_status, to_status) IN (('requested', 'approved'), ('requested', 'rejected'), ('approved', 'completed'))
$$;

CREATE TABLE refunds (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id  uuid        NOT NULL REFERENCES organizations (id),
  payment_id       uuid        NOT NULL,
  booking_id       uuid        NOT NULL,
  kind             text        NOT NULL CHECK (kind IN ('cancellation', 'late_payment')),
  initiator        text        NOT NULL CHECK (initiator IN ('customer', 'venue', 'system')),
  status           text        NOT NULL CHECK (status IN ('requested', 'approved', 'rejected', 'completed')),
  amount_minor     bigint      NOT NULL CHECK (amount_minor > 0),
  currency         char(3)     NOT NULL CHECK (currency = 'THB'),
  percent          smallint    NOT NULL CHECK (percent BETWEEN 0 AND 100),
  explanation      text        NOT NULL,
  policy_version   integer,
  reason           text        NOT NULL CHECK (length(btrim(reason)) > 0),
  requested_by     uuid        NOT NULL,
  requested_at     timestamptz NOT NULL DEFAULT now(),
  decided_by       uuid,
  decided_at       timestamptz,
  rejection_reason text,
  transfer_ref     text,
  completed_by     uuid,
  completed_at     timestamptz,
  UNIQUE (id, organization_id),
  FOREIGN KEY (payment_id, organization_id) REFERENCES payment_intents (id, organization_id),
  FOREIGN KEY (booking_id, organization_id) REFERENCES bookings (id, organization_id),
  CHECK (decided_by IS NULL OR decided_by <> requested_by),
  CHECK ((status = 'requested') = (decided_by IS NULL AND decided_at IS NULL)),
  CHECK (status <> 'rejected' OR length(btrim(COALESCE(rejection_reason, ''))) > 0),
  CHECK (status <> 'completed' OR (length(btrim(COALESCE(transfer_ref, ''))) > 0 AND completed_by IS NOT NULL AND completed_at IS NOT NULL))
);
-- One live refund per payment and kind; a rejected one frees the slot.
CREATE UNIQUE INDEX refunds_one_live ON refunds (payment_id, kind) WHERE status <> 'rejected';
CREATE INDEX refunds_booking_idx ON refunds (booking_id);

CREATE FUNCTION refunds_guard() RETURNS trigger LANGUAGE plpgsql AS
$$
DECLARE
  received bigint;
  pay_status text;
  other bigint;
BEGIN
  IF TG_OP = 'UPDATE' THEN
    IF ROW(NEW.id, NEW.organization_id, NEW.payment_id, NEW.booking_id, NEW.kind, NEW.initiator, NEW.amount_minor,
           NEW.currency, NEW.percent, NEW.explanation, NEW.policy_version, NEW.reason, NEW.requested_by, NEW.requested_at)
       IS DISTINCT FROM
       ROW(OLD.id, OLD.organization_id, OLD.payment_id, OLD.booking_id, OLD.kind, OLD.initiator, OLD.amount_minor,
           OLD.currency, OLD.percent, OLD.explanation, OLD.policy_version, OLD.reason, OLD.requested_by, OLD.requested_at) THEN
      RAISE EXCEPTION 'refund % is immutable apart from its decision and completion fields', OLD.id;
    END IF;
    IF NEW.status = OLD.status THEN
      IF ROW(NEW.decided_by, NEW.decided_at, NEW.rejection_reason, NEW.transfer_ref, NEW.completed_by, NEW.completed_at)
         IS DISTINCT FROM
         ROW(OLD.decided_by, OLD.decided_at, OLD.rejection_reason, OLD.transfer_ref, OLD.completed_by, OLD.completed_at) THEN
        RAISE EXCEPTION 'refund % is immutable once its status is set', OLD.id;
      END IF;
      RETURN NEW;
    END IF;
    IF NOT refund_transition_allowed(OLD.status, NEW.status) THEN
      RAISE EXCEPTION 'refund status transition % -> % is not allowed', OLD.status, NEW.status;
    END IF;
  END IF;
  IF NEW.status <> 'rejected' THEN
    SELECT amount_minor, status INTO received, pay_status FROM payment_intents WHERE id = NEW.payment_id FOR UPDATE;
    IF pay_status IS DISTINCT FROM 'succeeded' THEN
      RAISE EXCEPTION 'refund % needs a succeeded payment', NEW.id;
    END IF;
    SELECT COALESCE(sum(amount_minor), 0) INTO other FROM refunds WHERE payment_id = NEW.payment_id AND status <> 'rejected' AND id <> NEW.id;
    IF other + NEW.amount_minor > received THEN
      RAISE EXCEPTION 'refunds would exceed the amount received for payment %', NEW.payment_id;
    END IF;
  END IF;
  RETURN NEW;
END
$$;
CREATE TRIGGER refunds_guard BEFORE INSERT OR UPDATE ON refunds FOR EACH ROW EXECUTE FUNCTION refunds_guard();

ALTER TABLE refunds ENABLE ROW LEVEL SECURITY;
ALTER TABLE refunds FORCE ROW LEVEL SECURITY;
CREATE POLICY refunds_select ON refunds FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY refunds_insert ON refunds FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
CREATE POLICY refunds_update ON refunds FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT ON refunds TO backspin_app;
GRANT UPDATE (status, decided_by, decided_at, rejection_reason, transfer_ref, completed_by, completed_at) ON refunds TO backspin_app;
GRANT SELECT ON refunds TO backspin_worker;

-- A late-payment or mismatch exception may be resolved once, by the refund path (T1-AC-264); nothing else changes.
CREATE FUNCTION payment_exceptions_guard() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF OLD.status = 'open' AND NEW.status = 'resolved' AND NEW.resolved_at IS NOT NULL
     AND length(btrim(COALESCE(NEW.resolution, ''))) > 0
     AND ROW(NEW.id, NEW.organization_id, NEW.payment_id, NEW.kind, NEW.created_at)
         IS NOT DISTINCT FROM ROW(OLD.id, OLD.organization_id, OLD.payment_id, OLD.kind, OLD.created_at) THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'payment exception % can only move from open to resolved with a resolution', OLD.id;
END
$$;
CREATE TRIGGER payment_exceptions_guard BEFORE UPDATE ON payment_exceptions FOR EACH ROW EXECUTE FUNCTION payment_exceptions_guard();
CREATE POLICY payment_exceptions_update ON payment_exceptions FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids())) WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT UPDATE (status, resolved_at, resolution) ON payment_exceptions TO backspin_app;
