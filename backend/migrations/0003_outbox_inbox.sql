-- 0003: transactional outbox and consumer inbox (ADR-007, draft scaffold for Phase 1 item 10).
-- Framework only: no event types or handlers are defined here. Payloads carry identifiers and
-- non-sensitive fields only (DATA_CLASSIFICATION.md); never secrets or unnecessary personal data.
-- Ordering note: `seq` is assigned at insert, not at commit. Producers must insert events for an aggregate
-- while holding that aggregate's row lock so two transactions cannot interleave events for one aggregate.

CREATE TABLE outbox_events (
  seq              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  id               uuid        NOT NULL DEFAULT gen_random_uuid() UNIQUE,
  aggregate_type   text        NOT NULL CHECK (length(aggregate_type) BETWEEN 1 AND 100),
  aggregate_id     uuid        NOT NULL,
  event_type       text        NOT NULL CHECK (length(event_type) BETWEEN 1 AND 100),
  payload          jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
  correlation_id   text        CHECK (correlation_id IS NULL OR length(correlation_id) <= 64),
  dedupe_key       text        UNIQUE CHECK (dedupe_key IS NULL OR length(dedupe_key) BETWEEN 1 AND 200),
  status           text        NOT NULL DEFAULT 'pending'
                               CHECK (status IN ('pending', 'processing', 'processed', 'dead')),
  attempts         integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  available_at     timestamptz NOT NULL DEFAULT now(),
  locked_until     timestamptz,
  last_error_class text        CHECK (last_error_class IS NULL OR length(last_error_class) <= 100),
  created_at       timestamptz NOT NULL DEFAULT now(),
  processed_at     timestamptz
);

-- Claim queries scan pending work in order and look for earlier unfinished events of the same aggregate.
CREATE INDEX outbox_events_claim_idx ON outbox_events (status, available_at, seq)
  WHERE status IN ('pending', 'processing');
CREATE INDEX outbox_events_aggregate_idx ON outbox_events (aggregate_type, aggregate_id, seq);

-- Each consumer records the events it has applied, in the same transaction as the effect, so redelivery
-- never repeats a business action (at-least-once delivery, idempotent consumers).
CREATE TABLE inbox_events (
  consumer      text        NOT NULL CHECK (length(consumer) BETWEEN 1 AND 100),
  event_id      uuid        NOT NULL,
  processed_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (consumer, event_id)
);

-- Least privilege: services that change domain state may add events but cannot read or alter the queue;
-- the worker reads and updates events and records inbox rows. Neither role can delete.
GRANT INSERT ON outbox_events TO tennisone_app;
GRANT SELECT, UPDATE ON outbox_events TO tennisone_worker;
GRANT INSERT, SELECT ON inbox_events TO tennisone_worker;
