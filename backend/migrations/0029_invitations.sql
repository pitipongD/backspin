-- 0029: invitations, the sending side (slice 56; T1-REQ-001, T1-REQ-002, ADR-013, THREAT_MODEL T-03).
-- An invitation records that an organization asked a person, by verified email, to take a role. It grants nothing:
-- accepting it is a later slice. The table is the organization's own, like memberships: the application role reads and
-- inserts rows of the organizations in its tenant context and nothing else; there is no UPDATE and no DELETE, no
-- SECURITY DEFINER function, and the worker and customer roles have no access. Actor mode (slice 21 convention): denied
-- for every command while app.actor = 'customer'.
--
-- What this does NOT do, stated plainly:
-- 1. It does not enforce "one pending invitation per email, role and venue" with an index: an index cannot ignore
--    expired rows (status stays 'pending' and nothing updates it yet), so the application checks it under a lock.
-- 2. It does not store a token. The invitee is identified by the verified email of the signed-in user at acceptance.
-- 3. It does not say whether the email belongs to an account; nothing here looks at users.
-- The email is personal data (C2): never logged, never copied into audit rows. Forward-only: to withdraw it, a later
-- migration drops the table.

CREATE TABLE invitations (
  id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  email_normalized text       NOT NULL CHECK (email_normalized <> '' AND email_normalized = lower(btrim(email_normalized))),
  role            text        NOT NULL CHECK (role IN ('owner', 'manager', 'staff')),
  venue_id        uuid,
  functions       text[]      NOT NULL DEFAULT '{}',
  status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'cancelled', 'expired')),
  invited_by      uuid        NOT NULL REFERENCES users (id),
  created_at      timestamptz NOT NULL,
  expires_at      timestamptz NOT NULL,
  CONSTRAINT invitations_expiry CHECK (expires_at > created_at),
  -- the venue must belong to the same organization
  FOREIGN KEY (venue_id, organization_id) REFERENCES venues (id, organization_id),
  CONSTRAINT invitations_scope CHECK (
    (role = 'owner' AND venue_id IS NULL AND cardinality(functions) = 0)
    OR (role = 'manager' AND venue_id IS NOT NULL AND cardinality(functions) = 0)
    OR (role = 'staff' AND venue_id IS NOT NULL)),
  CONSTRAINT invitations_known_functions CHECK (functions <@ ARRAY[
    'bookings.view', 'bookings.manage', 'checkin', 'courts.manage', 'hours.manage',
    'blackouts.manage', 'pricing.manage', 'staff.manage', 'finance.view', 'reports.view']::text[])
);
CREATE INDEX invitations_org_idx ON invitations (organization_id, status, expires_at);

ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations FORCE ROW LEVEL SECURITY;

CREATE POLICY invitations_customer_actor_all ON invitations AS RESTRICTIVE FOR ALL TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer') WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer');
CREATE POLICY invitations_select ON invitations FOR SELECT TO backspin_app
  USING (organization_id = ANY (app.current_org_ids()));
CREATE POLICY invitations_insert ON invitations FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT SELECT, INSERT ON invitations TO backspin_app;
