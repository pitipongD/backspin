-- Slice 56: invitations (T1-REQ-002, ADR-013). Constraints, row-level security, privileges and actor mode.
-- Synthetic data only; everything rolls back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'VA', 'Asia/Bangkok', 'published'),
  ('b1000000-0000-0000-0000-000000000001', '22222222-2222-2222-2222-222222222222', 'VB', 'Asia/Bangkok', 'published');
INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES
  ('c5600000-0000-0000-0000-000000000001', 'inv1@example.com', now(), 'pbkdf2-sha256$1$a$b');

-- 1. Constraints (as the owner role of the database).
DO $$
BEGIN
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, venue_id, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'owner', 'a1000000-0000-0000-0000-000000000001', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'owner with a venue accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'manager', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'manager without a venue accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'staff', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'staff without a venue accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, venue_id, functions, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'staff', 'a1000000-0000-0000-0000-000000000001', '{bookings.view,root.everything}', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'unknown function accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, venue_id, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'manager', 'b1000000-0000-0000-0000-000000000001', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'venue of another organization accepted'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, invited_by, status, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'owner', 'c5600000-0000-0000-0000-000000000001', 'accepted_by_magic', now(), now() + interval '1 day');
    RAISE EXCEPTION 'unknown status accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'x@example.com', 'owner', 'c5600000-0000-0000-0000-000000000001', now(), now());
    RAISE EXCEPTION 'expiry not after creation accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', '  ', 'owner', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'blank email accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
END $$;

INSERT INTO invitations (id, organization_id, email_normalized, role, venue_id, functions, invited_by, created_at, expires_at) VALUES
  ('f5600000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'staff1@example.com', 'staff', 'a1000000-0000-0000-0000-000000000001', '{bookings.view}', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '14 days'),
  ('f5600000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'mgr2@example.com', 'manager', 'b1000000-0000-0000-0000-000000000001', '{}', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '14 days');

-- 2. The runtime role reads and inserts inside its own tenant context only.
SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{11111111-1111-1111-1111-111111111111}';
SET LOCAL app.user_id = 'c5600000-0000-0000-0000-000000000001';
DO $$
BEGIN
  IF (SELECT count(*) FROM invitations) <> 1 THEN RAISE EXCEPTION 'the app role must see exactly its own organization''s invitation'; END IF;
  INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
    VALUES ('11111111-1111-1111-1111-111111111111', 'own@example.com', 'owner', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
  BEGIN
    INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
      VALUES ('22222222-2222-2222-2222-222222222222', 'other@example.com', 'owner', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'insert into another organization was allowed';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
  -- 3. Since slice 57 the app role may UPDATE only the status column, and only through the invitee policy (an invitation
  --    addressed to the caller's verified email, pending to accepted). The organization's own users cannot update:
  --    no other column, no other transition, and a row not addressed to them is not touched.
  BEGIN UPDATE invitations SET role = 'owner'; RAISE EXCEPTION 'app role changed a column other than status';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  UPDATE invitations SET status = 'cancelled';
  UPDATE invitations SET status = 'accepted';
  IF EXISTS (SELECT 1 FROM invitations WHERE status <> 'pending') THEN RAISE EXCEPTION 'app role accepted an invitation addressed to someone else'; END IF;
  -- no DELETE for the runtime role.
  BEGIN DELETE FROM invitations; RAISE EXCEPTION 'app role deleted an invitation';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;

-- 4. Actor mode (customer): denied for every command.
SET LOCAL app.actor = 'customer';
DO $$
BEGIN
  IF (SELECT count(*) FROM invitations) <> 0 THEN RAISE EXCEPTION 'customer actor saw invitations'; END IF;
  BEGIN
    INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
      VALUES ('11111111-1111-1111-1111-111111111111', 'actor@example.com', 'owner', 'c5600000-0000-0000-0000-000000000001', now(), now() + interval '1 day');
    RAISE EXCEPTION 'customer actor inserted an invitation';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
END $$;
RESET ROLE;

-- 5. The worker and customer roles have no access at all.
SET LOCAL ROLE backspin_worker;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM invitations; RAISE EXCEPTION 'worker read invitations';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;
SET LOCAL ROLE backspin_customer;
DO $$
BEGIN
  BEGIN PERFORM count(*) FROM invitations; RAISE EXCEPTION 'customer role read invitations';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;

DO $$ BEGIN RAISE NOTICE 'invitations_test: all assertions passed'; END $$;
ROLLBACK;
