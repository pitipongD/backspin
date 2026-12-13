-- Audit events: append-only for every role, tenant isolated, shape constraints (BR-017, T1-AC-064, 110, 111, 275).
-- Synthetic data only; rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO audit_events (id, organization_id, occurred_at, actor_type, actor_id, action, target_type, target_id, reason, correlation_id, detail) VALUES
  ('a9000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', now(), 'user', 'd0000000-0000-0000-0000-000000000001', 'refund.approve', 'refund', 'f0000000-0000-0000-0000-000000000001', 'approved', 'c-1', '{"amount_minor": 100}'),
  ('b9000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', now(), 'system', NULL, 'booking.cancel', 'booking', 'f0000000-0000-0000-0000-000000000002', 'expired', 'c-2', '{}');

-- 1. Shape constraints and immutability (apply to every role, the owner included).
DO $$
BEGIN
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'user', NULL, 'x', 'booking', 'f0000000-0000-0000-0000-000000000003', 'r', 'c');
    RAISE EXCEPTION 'user event without an actor accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'system', 'd0000000-0000-0000-0000-000000000001', 'x', 'booking', 'f0000000-0000-0000-0000-000000000003', 'r', 'c');
    RAISE EXCEPTION 'system event with an actor accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', 'x', 'booking', 'f0000000-0000-0000-0000-000000000003', '  ', 'c');
    RAISE EXCEPTION 'blank reason accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', ' ', 'booking', 'f0000000-0000-0000-0000-000000000003', 'r', 'c');
    RAISE EXCEPTION 'blank action accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
      VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', 'x', 'booking', 'f0000000-0000-0000-0000-000000000003', 'r', '');
    RAISE EXCEPTION 'blank correlation id accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id, detail)
      VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', 'x', 'booking', 'f0000000-0000-0000-0000-000000000003', 'r', 'c', '[1]');
    RAISE EXCEPTION 'non-object detail accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    UPDATE audit_events SET reason = 'changed' WHERE id = 'a9000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'owner updated an audit event';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%append-only%' THEN RAISE; END IF; END;
  BEGIN
    DELETE FROM audit_events WHERE id = 'a9000000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'owner deleted an audit event';
  EXCEPTION WHEN raise_exception THEN IF SQLERRM NOT LIKE '%append-only%' THEN RAISE; END IF; END;
END $$;

-- 2. Isolation and privileges of the runtime role.
SET LOCAL ROLE backspin_app;
DO $$ BEGIN
  IF (SELECT count(*) FROM audit_events) <> 0 THEN RAISE EXCEPTION 'audit events visible without tenant context'; END IF;
END $$;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$
BEGIN
  IF (SELECT count(*) FROM audit_events) <> 1 THEN RAISE EXCEPTION 'tenant A does not see exactly its own event'; END IF;
  INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
    VALUES ('11111111-1111-1111-1111-111111111111', 'user', 'd0000000-0000-0000-0000-000000000001', 'x', 'booking', 'f0000000-0000-0000-0000-000000000004', 'ok', 'c-3');
  BEGIN
    INSERT INTO audit_events (organization_id, actor_type, actor_id, action, target_type, target_id, reason, correlation_id)
      VALUES ('22222222-2222-2222-2222-222222222222', 'user', 'd0000000-0000-0000-0000-000000000001', 'x', 'booking', 'f0000000-0000-0000-0000-000000000004', 'no', 'c-4');
    RAISE EXCEPTION 'cross-tenant audit insert succeeded';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE audit_events SET reason = 'x'; RAISE EXCEPTION 'runtime role updated an audit event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM audit_events; RAISE EXCEPTION 'runtime role deleted an audit event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

RESET ROLE;
ROLLBACK;
\echo 'rls_audit_events_test: all assertions passed'
