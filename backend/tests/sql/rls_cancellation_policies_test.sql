-- Cancellation policies: shape checks, immutability once published, RLS and privileges (T1-AC-254, ADR-013).
-- Synthetic data only; rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'V', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'V', 'Asia/Bangkok', 'published');
INSERT INTO cancellation_policies (id, organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent) VALUES
  ('a8000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 1, 'published', now(),
   '[{"min_hours_before": 24, "refund_percent": 100}, {"min_hours_before": 0, "refund_percent": 0}]', 100),
  ('b8000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'b1000000-0000-0000-0000-000000000001', 1, 'published', now(),
   '[{"min_hours_before": 0, "refund_percent": 50}]', 100);

DO $$
BEGIN
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 1, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100);
    RAISE EXCEPTION 'duplicate version accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 2, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 101);
    RAISE EXCEPTION 'percent above 100 accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 2, 'published', now(), '[]', 100);
    RAISE EXCEPTION 'empty tiers accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 2, 'published', now(), '{"a": 1}', 100);
    RAISE EXCEPTION 'non-array tiers accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent)
      VALUES ('11111111-1111-1111-1111-111111111111', 'b1000000-0000-0000-0000-000000000001', 2, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100);
    RAISE EXCEPTION 'policy for another organization venue accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN
    UPDATE cancellation_policies SET venue_cancel_refund_percent = 10 WHERE id = 'a8000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'published policy edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  -- Slice 4: reschedule values are both set or both null, non-negative, and immutable once published.
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, reschedule_limit)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 3, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100, 1);
    RAISE EXCEPTION 'half-set reschedule values accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, reschedule_limit, reschedule_min_notice_hours)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 3, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100, -1, 24);
    RAISE EXCEPTION 'negative reschedule limit accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  INSERT INTO cancellation_policies (id, organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, reschedule_limit, reschedule_min_notice_hours)
    VALUES ('a8000000-0000-0000-0000-000000000003', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 3, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100, 1, 24);
  BEGIN
    UPDATE cancellation_policies SET reschedule_limit = 5 WHERE id = 'a8000000-0000-0000-0000-000000000003';
    RAISE EXCEPTION 'published reschedule limit edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE cancellation_policies SET reschedule_min_notice_hours = 1 WHERE id = 'a8000000-0000-0000-0000-000000000003';
    RAISE EXCEPTION 'published reschedule notice edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  -- Slice 5: the check-in window is both-or-neither, non-negative and immutable once published.
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, check_in_opens_minutes_before)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 4, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100, 30);
    RAISE EXCEPTION 'half-set check-in window accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, check_in_opens_minutes_before, check_in_closes_minutes_after)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 4, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100, -1, 15);
    RAISE EXCEPTION 'negative check-in window accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  INSERT INTO cancellation_policies (id, organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, check_in_opens_minutes_before, check_in_closes_minutes_after)
    VALUES ('a8000000-0000-0000-0000-000000000004', '11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 4, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100, 30, 15);
  BEGIN
    UPDATE cancellation_policies SET check_in_opens_minutes_before = 60 WHERE id = 'a8000000-0000-0000-0000-000000000004';
    RAISE EXCEPTION 'published check-in window edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  BEGIN
    UPDATE cancellation_policies SET check_in_closes_minutes_after = 60 WHERE id = 'a8000000-0000-0000-0000-000000000004';
    RAISE EXCEPTION 'published check-in close edited';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
  UPDATE cancellation_policies SET status = 'retired' WHERE id = 'a8000000-0000-0000-0000-000000000001';
  BEGIN
    UPDATE cancellation_policies SET status = 'published' WHERE id = 'a8000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'retired policy republished';
  EXCEPTION WHEN raise_exception THEN
    IF SQLERRM NOT LIKE '%immutable%' THEN RAISE; END IF;
  END;
END $$;

SET LOCAL ROLE backspin_app;

DO $$ BEGIN
  IF (SELECT count(*) FROM cancellation_policies) <> 0 THEN RAISE EXCEPTION 'rows visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$
DECLARE n integer;
BEGIN
  IF (SELECT count(*) FROM cancellation_policies) <> 1 THEN RAISE EXCEPTION 'tenant context did not isolate policies'; END IF;
  UPDATE cancellation_policies SET status = 'retired' WHERE id = 'a8000000-0000-0000-0000-000000000001';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'cross-tenant policy update succeeded'; END IF;
  BEGIN
    INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent)
      VALUES ('11111111-1111-1111-1111-111111111111', 'a1000000-0000-0000-0000-000000000001', 5, 'published', now(), '[{"min_hours_before": 0, "refund_percent": 0}]', 100);
    RAISE EXCEPTION 'cross-tenant policy insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM cancellation_policies; RAISE EXCEPTION 'runtime role deleted a policy';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE cancellation_policies SET customer_tiers = '[]'; RAISE EXCEPTION 'runtime role edited tiers';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_cancellation_policies_test: all assertions passed'
