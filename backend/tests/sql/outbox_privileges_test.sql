-- Privilege tests for the outbox and inbox (ADR-007, least privilege). Run by scripts/db.sh test.
\set ON_ERROR_STOP on
BEGIN;

-- The application role may enqueue but must not read, update or delete the queue.
SET LOCAL ROLE tennisone_app;
DO $$
BEGIN
  INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type)
    VALUES ('test', '00000000-0000-4000-8000-000000000001', 'test.created');
  BEGIN PERFORM count(*) FROM outbox_events; RAISE EXCEPTION 'app role read the outbox';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE outbox_events SET status = 'processed'; RAISE EXCEPTION 'app role updated the outbox';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM outbox_events; RAISE EXCEPTION 'app role deleted from the outbox';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM count(*) FROM inbox_events; RAISE EXCEPTION 'app role read the inbox';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- The worker may read and update events and record inbox rows but must not insert events or delete.
SET LOCAL ROLE tennisone_worker;
DO $$
BEGIN
  IF (SELECT count(*) FROM outbox_events WHERE aggregate_type = 'test') <> 1 THEN
    RAISE EXCEPTION 'worker cannot see the event';
  END IF;
  UPDATE outbox_events SET status = 'processing' WHERE aggregate_type = 'test';
  INSERT INTO inbox_events (consumer, event_id) SELECT 'test', id FROM outbox_events WHERE aggregate_type = 'test';
  BEGIN INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type)
          VALUES ('test', '00000000-0000-4000-8000-000000000002', 'x');
        RAISE EXCEPTION 'worker enqueued an event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM outbox_events; RAISE EXCEPTION 'worker deleted from the outbox';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM inbox_events; RAISE EXCEPTION 'worker deleted from the inbox';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- Inbox is unique per (consumer, event): a second insert for the same pair fails.
DO $$
BEGIN
  BEGIN
    INSERT INTO inbox_events (consumer, event_id)
      SELECT 'test', id FROM outbox_events WHERE aggregate_type = 'test';
    RAISE EXCEPTION 'duplicate inbox row accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
END $$;

ROLLBACK;
\echo 'outbox_privileges_test: all assertions passed'
