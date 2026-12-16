-- Idempotent replay (slice 33): the application role stores and reads only the caller's own answers; nobody updates
-- or deletes; the worker and customer roles have no access; actor mode is denied (T1-AC-066, ADR-013).
-- Synthetic data only; rolled back.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES
  ('d0000000-0000-0000-0000-0000000000d1', 'q1@example.com', now(), 'pbkdf2-sha256$1$a$b'),
  ('d0000000-0000-0000-0000-0000000000d2', 'q2@example.com', now(), 'pbkdf2-sha256$1$a$b');
INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES
  ('d0000000-0000-0000-0000-0000000000d2', 'k-other', '/x', 'r', 201, '\x7b7d');

-- 1. Constraints (as owner).
DO $$
BEGIN
  BEGIN INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d2', 'k-other', '/y', 'r2', 200, '\x');
    RAISE EXCEPTION 'a second answer for the same actor and key was accepted';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d1', 'a', '/x', 'r', 199, '\x');
    RAISE EXCEPTION 'status 199 was accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d1', 'b', '/x', 'r', 300, '\x');
    RAISE EXCEPTION 'status 300 was accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
END $$;

-- 2. The application role stores and reads its own rows only.
SET LOCAL ROLE backspin_app;
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-0000000000d1';
DO $$
BEGIN
  INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d1', 'mine', '/x', 'r', 201, '\x7b7d');
  IF (SELECT count(*) FROM idempotent_responses) <> 1 THEN RAISE EXCEPTION 'the caller does not see exactly their own row'; END IF;
  BEGIN INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d2', 'forged', '/x', 'r', 201, '\x');
    RAISE EXCEPTION 'an answer for another user was inserted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE idempotent_responses SET status = 200; RAISE EXCEPTION 'an answer was updated';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM idempotent_responses; RAISE EXCEPTION 'an answer was deleted';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 3. Without a user the application role sees and writes nothing.
SET LOCAL ROLE backspin_app;
SET LOCAL app.user_id = '';
DO $$
BEGIN
  IF (SELECT count(*) FROM idempotent_responses) <> 0 THEN RAISE EXCEPTION 'rows visible without a user'; END IF;
  BEGIN INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d1', 'nouser', '/x', 'r', 201, '\x');
    RAISE EXCEPTION 'an answer was inserted without a user';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 4. Actor mode is denied.
SET LOCAL ROLE backspin_app;
SET LOCAL app.user_id = 'd0000000-0000-0000-0000-0000000000d1';
SET LOCAL app.actor = 'customer';
DO $$
BEGIN
  IF (SELECT count(*) FROM idempotent_responses) <> 0 THEN RAISE EXCEPTION 'rows visible in actor mode'; END IF;
  BEGIN INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ('d0000000-0000-0000-0000-0000000000d1', 'actor', '/x', 'r', 201, '\x');
    RAISE EXCEPTION 'an answer was inserted in actor mode';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 5. The worker and customer roles have no access.
SET LOCAL ROLE backspin_worker;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM idempotent_responses; RAISE EXCEPTION 'the worker read answers';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;
SET LOCAL ROLE backspin_customer;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM idempotent_responses; RAISE EXCEPTION 'the customer role read answers';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

DO $$ BEGIN RAISE NOTICE 'rls_idempotent_responses_test: all assertions passed'; END $$;
ROLLBACK;
