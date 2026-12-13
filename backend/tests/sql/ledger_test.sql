-- Ledger: balance constraint, immutability and tenant isolation (T1-AC-131, T1-AC-132, ADR-013). Rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO ledger_accounts (id, organization_id, account_type, currency) VALUES
  ('a4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'bank_received', 'THB'),
  ('a4000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'booking_funds_held', 'THB'),
  ('b4000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'bank_received', 'THB');

-- 1. Balance is enforced when the transaction commits (forced here with SET CONSTRAINTS IMMEDIATE).
DO $$
BEGIN
  -- balanced: accepted
  INSERT INTO ledger_transactions (id, organization_id, kind, reference_type, reference_id)
    VALUES ('a5000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'receipt', 'payment', 'c0000000-0000-0000-0000-000000000001');
  INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency) VALUES
    ('a5000000-0000-0000-0000-000000000001', 'a4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'debit', 30000, 'THB'),
    ('a5000000-0000-0000-0000-000000000001', 'a4000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'credit', 30000, 'THB');
  SET CONSTRAINTS ledger_entries_balanced IMMEDIATE;
  SET CONSTRAINTS ledger_entries_balanced DEFERRED;
  -- unbalanced: refused
  BEGIN
    INSERT INTO ledger_transactions (id, organization_id, kind, reference_type, reference_id)
      VALUES ('a5000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'receipt', 'payment', 'c0000000-0000-0000-0000-000000000002');
    INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency) VALUES
      ('a5000000-0000-0000-0000-000000000002', 'a4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'debit', 30000, 'THB'),
      ('a5000000-0000-0000-0000-000000000002', 'a4000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'credit', 29999, 'THB');
    SET CONSTRAINTS ledger_entries_balanced IMMEDIATE;
    RAISE EXCEPTION 'unbalanced ledger transaction accepted';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%not balanced%' THEN RAISE; END IF;
  END;
  SET CONSTRAINTS ledger_entries_balanced DEFERRED;
END $$;

-- 2. Row constraints (as owner).
DO $$
BEGIN
  BEGIN
    INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency)
      VALUES ('a5000000-0000-0000-0000-000000000001', 'a4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'debit', 0, 'THB');
    RAISE EXCEPTION 'zero amount accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency)
      VALUES ('a5000000-0000-0000-0000-000000000001', 'a4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'sideways', 5, 'THB');
    RAISE EXCEPTION 'bad direction accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency)
      VALUES ('a5000000-0000-0000-0000-000000000001', 'a4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'debit', 5, 'USD');
    RAISE EXCEPTION 'entry currency differing from the account currency accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency)
      VALUES ('a5000000-0000-0000-0000-000000000001', 'b4000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'debit', 5, 'THB');
    RAISE EXCEPTION 'entry using another organization account accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    INSERT INTO ledger_transactions (organization_id, kind, reference_type, reference_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'receipt', 'payment', 'c0000000-0000-0000-0000-000000000001');
    RAISE EXCEPTION 'second posting for the same reference accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    INSERT INTO ledger_accounts (organization_id, account_type, currency) VALUES ('11111111-1111-1111-1111-111111111111', 'mystery', 'THB');
    RAISE EXCEPTION 'unknown account type accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
END $$;

SET LOCAL ROLE backspin_app;

-- 3. Isolation and immutability for the runtime role.
DO $$ BEGIN
  IF (SELECT count(*) FROM ledger_entries) <> 0 THEN RAISE EXCEPTION 'entries visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM ledger_entries) <> 2 OR (SELECT count(*) FROM ledger_accounts) <> 2 THEN
    RAISE EXCEPTION 'tenant context did not isolate the ledger';
  END IF;
  BEGIN UPDATE ledger_entries SET amount_minor = 1; RAISE EXCEPTION 'runtime role updated an entry';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM ledger_entries; RAISE EXCEPTION 'runtime role deleted an entry';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE ledger_transactions SET kind = 'x'; RAISE EXCEPTION 'runtime role updated a transaction';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM ledger_transactions; RAISE EXCEPTION 'runtime role deleted a transaction';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN
    INSERT INTO ledger_accounts (organization_id, account_type, currency) VALUES ('22222222-2222-2222-2222-222222222222', 'booking_funds_held', 'THB');
    RAISE EXCEPTION 'cross-tenant account insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'ledger_test: all assertions passed'
