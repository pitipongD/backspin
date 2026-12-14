-- Slice 15: memberships constraints, RLS and privileges (ADR-013, AUTHORIZATION_MATRIX). Synthetic data only; rolled back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'VA', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'VB', 'Asia/Bangkok', 'published');
INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES
  ('c1000000-0000-0000-0000-000000000001', 'u1@example.com', now(), 'pbkdf2-sha256$1$a$b'),
  ('c1000000-0000-0000-0000-000000000002', 'u2@example.com', now(), 'pbkdf2-sha256$1$a$b'),
  ('c1000000-0000-0000-0000-000000000003', 'u3@example.com', now(), 'pbkdf2-sha256$1$a$b');

-- 1. Constraints (as the owner).
DO $$
BEGIN
  BEGIN INSERT INTO memberships (user_id, organization_id, role, venue_id, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'owner', 'a1000000-0000-0000-0000-000000000001', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'owner with a venue accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'manager', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'manager without a venue accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO memberships (user_id, organization_id, role, venue_id, functions, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'staff', 'a1000000-0000-0000-0000-000000000001', '{bookings.view,root.everything}', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'unknown function accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO memberships (user_id, organization_id, role, venue_id, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'manager', 'b1000000-0000-0000-0000-000000000001', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'venue of another organization accepted'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at, status)
    VALUES ('c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'owner', 'c1000000-0000-0000-0000-000000000001', now(), 'revoked');
    RAISE EXCEPTION 'revoked without revoked_at accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
END $$;
INSERT INTO memberships (id, user_id, organization_id, role, granted_by, granted_at) VALUES
  ('e1000000-0000-0000-0000-000000000001', 'c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'owner', 'c1000000-0000-0000-0000-000000000001', now());
INSERT INTO memberships (id, user_id, organization_id, role, venue_id, functions, granted_by, granted_at) VALUES
  ('e1000000-0000-0000-0000-000000000002', 'c1000000-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', 'staff', 'a1000000-0000-0000-0000-000000000001', '{bookings.view}', 'c1000000-0000-0000-0000-000000000001', now());
INSERT INTO memberships (id, user_id, organization_id, role, granted_by, granted_at) VALUES
  ('e2000000-0000-0000-0000-000000000001', 'c1000000-0000-0000-0000-000000000003', '22222222-2222-2222-2222-222222222222', 'owner', 'c1000000-0000-0000-0000-000000000003', now()),
  ('e2000000-0000-0000-0000-000000000002', 'c1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'owner', 'c1000000-0000-0000-0000-000000000003', now());
DO $$
BEGIN
  BEGIN INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'owner', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'duplicate active owner accepted'; EXCEPTION WHEN unique_violation THEN NULL; END;
END $$;

SET LOCAL ROLE backspin_app;

-- 2. No context: nothing visible.
DO $$ BEGIN
  IF (SELECT count(*) FROM memberships) <> 0 THEN RAISE EXCEPTION 'rows visible without context'; END IF;
END $$;

-- 3. User context only (no organizations): exactly that user's own rows, in every organization.
SET LOCAL app.user_id = 'c1000000-0000-0000-0000-000000000001';
DO $$ BEGIN
  IF (SELECT count(*) FROM memberships) <> 2 THEN RAISE EXCEPTION 'own rows: expected 2, got %', (SELECT count(*) FROM memberships); END IF;
  IF (SELECT count(*) FROM memberships WHERE user_id <> 'c1000000-0000-0000-0000-000000000001') <> 0 THEN
    RAISE EXCEPTION 'the own-rows rule exposed another user'; END IF;
END $$;

-- 4. Organization A context for user 1: A's rows (2) plus the user's own row in B (3), never B's other owner.
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
DO $$ BEGIN
  IF (SELECT count(*) FROM memberships) <> 3 THEN RAISE EXCEPTION 'org A context: expected 3, got %', (SELECT count(*) FROM memberships); END IF;
  IF (SELECT count(*) FROM memberships WHERE user_id = 'c1000000-0000-0000-0000-000000000003') <> 0 THEN
    RAISE EXCEPTION 'another tenant''s member is visible'; END IF;
END $$;

-- 5. Writes: inside A yes (revocation columns), into B no; no role or user rewrite; no delete.
UPDATE memberships SET status = 'revoked', revoked_by = 'c1000000-0000-0000-0000-000000000001', revoked_at = now(), version = version + 1
  WHERE id = 'e1000000-0000-0000-0000-000000000002';
DO $$
DECLARE n int;
BEGIN
  BEGIN INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'owner', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'insert into another organization'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  UPDATE memberships SET version = version + 1 WHERE id = 'e2000000-0000-0000-0000-000000000002';
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n <> 0 THEN RAISE EXCEPTION 'updated a row of another organization through the own-rows rule'; END IF;
  BEGIN UPDATE memberships SET role = 'owner'; RAISE EXCEPTION 'role rewritten'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE memberships SET user_id = 'c1000000-0000-0000-0000-000000000002'; RAISE EXCEPTION 'user rewritten'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN DELETE FROM memberships; RAISE EXCEPTION 'memberships deleted'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

-- 6. The worker reads under the same rule and cannot write.
SET LOCAL ROLE backspin_worker;
SET LOCAL app.user_id = '';
SET LOCAL app.org_ids = '{22222222-2222-2222-2222-222222222222}';
DO $$ BEGIN
  IF (SELECT count(*) FROM memberships) <> 2 THEN RAISE EXCEPTION 'worker select: expected 2, got %', (SELECT count(*) FROM memberships); END IF;
  BEGIN UPDATE memberships SET version = version + 1; RAISE EXCEPTION 'worker updated'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at)
    VALUES ('c1000000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'owner', 'c1000000-0000-0000-0000-000000000001', now());
    RAISE EXCEPTION 'worker inserted'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

ROLLBACK;
