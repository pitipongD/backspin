-- RLS, constraint and immutability tests for price_rules (DR-28, BR-005). Synthetic data only; rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'V', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'V', 'Asia/Bangkok', 'published');
INSERT INTO price_rules (id, venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes) VALUES
  ('a3000000-0000-0000-0000-000000000001', 'a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 1, 'published', 127, 360, 1080, 30000, 'THB', 60),
  ('b3000000-0000-0000-0000-000000000001', 'b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 1, 'published', 127, 360, 1080, 30000, 'THB', 60);

-- 1. Constraints and immutability (as owner; the trigger applies to every role).
DO $$
BEGIN
  BEGIN
    INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
      VALUES ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 2, 'draft', 127, 600, 600, 1, 'THB', 60);
    RAISE EXCEPTION 'empty time window accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
      VALUES ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 2, 'draft', 127, 600, 700, -1, 'THB', 60);
    RAISE EXCEPTION 'negative amount accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
      VALUES ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 2, 'draft', 0, 600, 700, 1, 'THB', 60);
    RAISE EXCEPTION 'empty weekday mask accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes, date_from)
      VALUES ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 2, 'draft', 127, 600, 700, 1, 'THB', 60, '2026-12-31');
    RAISE EXCEPTION 'half date range accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
      VALUES ('a1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 2, 'draft', 127, 600, 700, 1, 'THB', 60);
    RAISE EXCEPTION 'rule under another organization venue accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    UPDATE price_rules SET amount_minor = 99999 WHERE id = 'a3000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'published rule was edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  UPDATE price_rules SET status = 'retired' WHERE id = 'a3000000-0000-0000-0000-000000000001'; -- allowed
  IF (SELECT status FROM price_rules WHERE id = 'a3000000-0000-0000-0000-000000000001') <> 'retired' THEN
    RAISE EXCEPTION 'retire failed';
  END IF;
END $$;

SET LOCAL ROLE backspin_app;

-- 2. No context: nothing visible. 3. Club A context: only Club A.
DO $$ BEGIN
  IF (SELECT count(*) FROM price_rules) <> 0 THEN RAISE EXCEPTION 'rows visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$ BEGIN
  IF (SELECT count(*) FROM price_rules) <> 1 THEN RAISE EXCEPTION 'tenant context did not isolate rules'; END IF;
END $$;

-- 4. Cross-tenant insert fails; no DELETE.
DO $$
DECLARE n integer;
BEGIN
  BEGIN
    INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
      VALUES ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 2, 'draft', 127, 600, 700, 1, 'THB', 60);
    RAISE EXCEPTION 'cross-tenant price rule insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  UPDATE price_rules SET status = 'retired' WHERE id = 'b3000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant price rule update succeeded'; END IF;
  BEGIN
    DELETE FROM price_rules;
    RAISE EXCEPTION 'runtime role deleted price rules';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_price_rules_test: all assertions passed'
