-- Slice 57: the invitee's side of an invitation (T1-REQ-002, ADR-013). Synthetic data only; everything rolls back.
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO organizations (id, legal_name, display_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'Club A Co', 'Club A'),
  ('22222222-2222-2222-2222-222222222222', 'Club B Co', 'Club B'),
  ('33333333-3333-3333-3333-333333333333', 'Club C Co', 'Club C');
INSERT INTO venues (id, organization_id, name, timezone, status) VALUES
  ('a1000000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'VA', 'Asia/Bangkok', 'published');
INSERT INTO users (id, email_normalized, email_verified_at, phone_e164, phone_verified_at, password_hash) VALUES
  ('c5700000-0000-0000-0000-000000000001', 'invitee@example.com', now(), NULL, NULL, 'pbkdf2-sha256$1$a$b'),
  ('c5700000-0000-0000-0000-000000000002', 'other@example.com', now(), NULL, NULL, 'pbkdf2-sha256$1$a$b'),
  -- an account that typed an email but verified only its phone: that email is not verified
  ('c5700000-0000-0000-0000-000000000003', 'unverified@example.com', NULL, '+66811111111', now(), 'pbkdf2-sha256$1$a$b');
INSERT INTO invitations (id, organization_id, email_normalized, role, venue_id, functions, invited_by, created_at, expires_at) VALUES
  ('f5700000-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', 'invitee@example.com', 'staff', 'a1000000-0000-0000-0000-000000000001', '{bookings.view}', 'c5700000-0000-0000-0000-000000000002', now(), now() + interval '1 day'),
  ('f5700000-0000-0000-0000-000000000002', '22222222-2222-2222-2222-222222222222', 'someone.else@example.com', 'owner', NULL, '{}', 'c5700000-0000-0000-0000-000000000002', now(), now() + interval '1 day'),
  ('f5700000-0000-0000-0000-000000000003', '33333333-3333-3333-3333-333333333333', 'unverified@example.com', 'owner', NULL, '{}', 'c5700000-0000-0000-0000-000000000002', now(), now() + interval '1 day');

-- 1. A verified invitee, in no organization, sees exactly the invitation addressed to them and that organization.
SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{}';
SET LOCAL app.user_id = 'c5700000-0000-0000-0000-000000000001';
DO $$
BEGIN
  IF (SELECT count(*) FROM invitations) <> 1 OR NOT EXISTS (SELECT 1 FROM invitations WHERE id = 'f5700000-0000-0000-0000-000000000001') THEN
    RAISE EXCEPTION 'the invitee must see exactly their own invitation';
  END IF;
  IF (SELECT count(*) FROM organizations) <> 1 OR NOT EXISTS (SELECT 1 FROM organizations WHERE id = '11111111-1111-1111-1111-111111111111') THEN
    RAISE EXCEPTION 'the invitee must see exactly the inviting organization';
  END IF;
  -- 2. Only pending to accepted, only on status, only on their own row.
  BEGIN UPDATE invitations SET status = 'cancelled' WHERE id = 'f5700000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'the invitee set cancelled';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE invitations SET role = 'owner' WHERE id = 'f5700000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'the invitee changed the role';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN UPDATE invitations SET email_normalized = 'x@example.com' WHERE id = 'f5700000-0000-0000-0000-000000000001';
    RAISE EXCEPTION 'the invitee changed the email';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  UPDATE invitations SET status = 'accepted' WHERE id = 'f5700000-0000-0000-0000-000000000002';
  IF (SELECT status FROM invitations WHERE id = 'f5700000-0000-0000-0000-000000000001') <> 'pending' THEN RAISE EXCEPTION 'unexpected state'; END IF;
  UPDATE invitations SET status = 'accepted' WHERE id = 'f5700000-0000-0000-0000-000000000001';
  IF (SELECT status FROM invitations WHERE id = 'f5700000-0000-0000-0000-000000000001') <> 'accepted' THEN RAISE EXCEPTION 'the invitee could not accept'; END IF;
  -- once accepted it cannot be moved again
  -- (the policy only sees pending rows, so this matches nothing and changes nothing)
  UPDATE invitations SET status = 'pending' WHERE id = 'f5700000-0000-0000-0000-000000000001';
  IF (SELECT status FROM invitations WHERE id = 'f5700000-0000-0000-0000-000000000001') <> 'accepted' THEN
    RAISE EXCEPTION 'an accepted invitation was set back to pending';
  END IF;
  BEGIN DELETE FROM invitations; RAISE EXCEPTION 'the invitee deleted an invitation';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;
-- the other user's invitation was not touched by the attempt above
DO $$ BEGIN
  IF (SELECT status FROM invitations WHERE id = 'f5700000-0000-0000-0000-000000000002') <> 'pending' THEN
    RAISE EXCEPTION 'the invitee changed someone else''s invitation';
  END IF;
END $$;

-- 3. An email that is not verified matches nothing, even when the strings are equal.
SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{}';
SET LOCAL app.user_id = 'c5700000-0000-0000-0000-000000000003';
DO $$
BEGIN
  IF (SELECT count(*) FROM invitations) <> 0 THEN RAISE EXCEPTION 'an unverified email matched an invitation'; END IF;
  IF (SELECT count(*) FROM organizations) <> 0 THEN RAISE EXCEPTION 'an unverified email exposed an organization'; END IF;
END $$;
RESET ROLE;

-- 4. No user context, no rows.
SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{}';
SET LOCAL app.user_id = '';
DO $$ BEGIN
  IF (SELECT count(*) FROM invitations) <> 0 OR (SELECT count(*) FROM organizations) <> 0 THEN RAISE EXCEPTION 'rows visible without a user'; END IF;
END $$;
RESET ROLE;

-- 5. Actor mode (customer): denied.
SET LOCAL ROLE backspin_app;
SET LOCAL app.org_ids = '{}';
SET LOCAL app.user_id = 'c5700000-0000-0000-0000-000000000001';
SET LOCAL app.actor = 'customer';
DO $$ BEGIN
  IF (SELECT count(*) FROM invitations) <> 0 THEN RAISE EXCEPTION 'customer actor saw invitations'; END IF;
END $$;
RESET ROLE;

DO $$ BEGIN RAISE NOTICE 'invitee_policies_test: all assertions passed'; END $$;
ROLLBACK;
