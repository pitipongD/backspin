-- 0008: double-entry ledger (T1-REQ-007, BR-006, T1-AC-131, T1-AC-132). Forward-only; draft under the slice 2
-- waiver extension. Account types are PROVISIONAL until finance decides DR-13 and DR-14: bank_received is the
-- asset account for money received by transfer, booking_funds_held the liability for money held against a booking.
-- Entries are immutable: the runtime role can only insert and read. Every transaction must balance per currency;
-- the check is a deferred constraint trigger so a transaction's entries can be inserted in any order.

CREATE TABLE ledger_accounts (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  account_type    text        NOT NULL CHECK (account_type IN ('bank_received', 'booking_funds_held')),
  currency        char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, account_type, currency),
  UNIQUE (id, organization_id),
  UNIQUE (id, currency)
);

CREATE TABLE ledger_transactions (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  kind            text        NOT NULL CHECK (length(btrim(kind)) > 0),
  reference_type  text        NOT NULL CHECK (length(btrim(reference_type)) > 0),
  reference_id    uuid        NOT NULL,
  description     text        NOT NULL DEFAULT '',
  posted_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, kind, reference_type, reference_id), -- one posting per business event: retries are idempotent
  UNIQUE (id, organization_id)
);

CREATE TABLE ledger_entries (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  transaction_id  uuid        NOT NULL,
  account_id      uuid        NOT NULL,
  organization_id uuid        NOT NULL,
  direction       text        NOT NULL CHECK (direction IN ('debit', 'credit')),
  amount_minor    bigint      NOT NULL CHECK (amount_minor > 0),
  currency        char(3)     NOT NULL,
  posted_at       timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (transaction_id, organization_id) REFERENCES ledger_transactions (id, organization_id),
  FOREIGN KEY (account_id, organization_id) REFERENCES ledger_accounts (id, organization_id),
  FOREIGN KEY (account_id, currency) REFERENCES ledger_accounts (id, currency)
);
CREATE INDEX ledger_entries_tx_idx ON ledger_entries (transaction_id);
CREATE INDEX ledger_entries_account_idx ON ledger_entries (account_id);

CREATE FUNCTION ledger_check_balance() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF EXISTS (
    SELECT 1 FROM ledger_entries
    WHERE transaction_id = NEW.transaction_id
    GROUP BY currency
    HAVING sum(CASE direction WHEN 'debit' THEN amount_minor ELSE -amount_minor END) <> 0
  ) THEN
    RAISE EXCEPTION 'ledger transaction % is not balanced', NEW.transaction_id;
  END IF;
  RETURN NULL;
END
$$;
CREATE CONSTRAINT TRIGGER ledger_entries_balanced AFTER INSERT ON ledger_entries
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ledger_check_balance();

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['ledger_accounts', 'ledger_transactions', 'ledger_entries'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR SELECT TO backspin_app, backspin_worker USING (organization_id = ANY (app.current_org_ids()))', t || '_select', t);
    EXECUTE format('CREATE POLICY %I ON %I FOR INSERT TO backspin_app WITH CHECK (organization_id = ANY (app.current_org_ids()))', t || '_insert', t);
    EXECUTE format('GRANT SELECT, INSERT ON %I TO backspin_app', t);
    EXECUTE format('GRANT SELECT ON %I TO backspin_worker', t);
  END LOOP;
END $$;
-- No UPDATE or DELETE grants anywhere: corrections are compensating transactions (BR-006).
