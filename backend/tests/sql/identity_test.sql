-- Slice 14: identity tables, constraints and privileges (DR-04). Synthetic data only; rolled back.
\set ON_ERROR_STOP on
BEGIN;

-- 1. Constraints (as the owner).
DO $$
BEGIN
  BEGIN INSERT INTO users (password_hash) VALUES ('pbkdf2-sha256$1$a$b'); RAISE EXCEPTION 'user without identifier';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO users (email_normalized, password_hash) VALUES ('a@b.co', 'pbkdf2-sha256$1$a$b'); RAISE EXCEPTION 'unverified email only';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO users (phone_e164, password_hash) VALUES ('0812345678', 'pbkdf2-sha256$1$a$b'); RAISE EXCEPTION 'bad phone format';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO users (email_normalized, email_verified_at, password_hash) VALUES ('A@B.co', now(), 'pbkdf2-sha256$1$a$b'); RAISE EXCEPTION 'upper case email';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO users (email_normalized, email_verified_at, password_hash) VALUES ('a@b.co', now(), 'plaintext'); RAISE EXCEPTION 'plain password accepted';
  EXCEPTION WHEN check_violation THEN NULL; END;
END $$;
INSERT INTO users (id, email_normalized, email_verified_at, password_hash)
  VALUES ('d1000000-0000-0000-0000-000000000001', 'a@b.co', now(), 'pbkdf2-sha256$1$a$b');
INSERT INTO users (id, phone_e164, phone_verified_at, password_hash)
  VALUES ('d1000000-0000-0000-0000-000000000002', '+66812345678', now(), 'pbkdf2-sha256$1$a$b');
DO $$
BEGIN
  BEGIN INSERT INTO users (email_normalized, email_verified_at, password_hash) VALUES ('a@b.co', now(), 'pbkdf2-sha256$1$a$b'); RAISE EXCEPTION 'duplicate email';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN INSERT INTO users (phone_e164, phone_verified_at, password_hash) VALUES ('+66812345678', now(), 'pbkdf2-sha256$1$a$b'); RAISE EXCEPTION 'duplicate phone';
  EXCEPTION WHEN unique_violation THEN NULL; END;
END $$;
INSERT INTO sessions (id, user_id, access_hash, access_expires_at)
  VALUES ('d2000000-0000-0000-0000-000000000001', 'd1000000-0000-0000-0000-000000000001', '\x01', now() + interval '1 hour');
INSERT INTO refresh_tokens (session_id, token_hash, expires_at)
  VALUES ('d2000000-0000-0000-0000-000000000001', '\x02', now() + interval '1 day');

-- 2. The API role: allowed paths work, forbidden ones do not.
SET LOCAL ROLE backspin_app;
SELECT count(*) FROM users;
UPDATE users SET password_hash = 'pbkdf2-sha256$2$a$b', updated_at = now() WHERE id = 'd1000000-0000-0000-0000-000000000001';
UPDATE sessions SET revoked_at = now() WHERE id = 'd2000000-0000-0000-0000-000000000001';
UPDATE refresh_tokens SET used_at = now() WHERE session_id = 'd2000000-0000-0000-0000-000000000001';
INSERT INTO security_events (kind) VALUES ('test');
DO $$
BEGIN
  BEGIN UPDATE users SET email_normalized = 'x@y.co'; RAISE EXCEPTION 'app role changed an email';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE users SET status = 'disabled'; RAISE EXCEPTION 'app role changed a status';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM users; RAISE EXCEPTION 'app role deleted users';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM sessions; RAISE EXCEPTION 'app role deleted sessions';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE sessions SET user_id = 'd1000000-0000-0000-0000-000000000002'; RAISE EXCEPTION 'app role moved a session';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE refresh_tokens SET token_hash = '\x03'; RAISE EXCEPTION 'app role rewrote a refresh hash';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE security_events SET kind = 'x'; RAISE EXCEPTION 'app role edited a security event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM security_events; RAISE EXCEPTION 'app role deleted a security event';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 3. The worker role has no access to identity data.
SET LOCAL ROLE backspin_worker;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM users; RAISE EXCEPTION 'worker read users';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM count(*) FROM sessions; RAISE EXCEPTION 'worker read sessions';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM count(*) FROM verification_challenges; RAISE EXCEPTION 'worker read challenges';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

ROLLBACK;
