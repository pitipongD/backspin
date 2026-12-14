-- 0019: organization memberships (slice 15; AUTHORIZATION_MATRIX.md roles OWN, MGR, STF; REQ-001 T1-AC-002 to 004, 077).
-- A tenant table (ADR-013). Authority to grant and revoke is checked in the service; row-level security is the
-- second line. The lookup of "which organizations is this user in" runs before any organization is known, so a user
-- may also read their own rows. No DELETE: a membership ends by revocation and stays as history.
-- The function names are the PROPOSED catalogue of the matrix; changing it needs a change record and a new migration.

CREATE TABLE memberships (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         uuid        NOT NULL REFERENCES users (id),
  organization_id uuid        NOT NULL REFERENCES organizations (id),
  role            text        NOT NULL CHECK (role IN ('owner', 'manager', 'staff')),
  venue_id        uuid,
  functions       text[]      NOT NULL DEFAULT '{}',
  status          text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
  granted_by      uuid        NOT NULL,
  granted_at      timestamptz NOT NULL,
  expires_at      timestamptz,
  revoked_by      uuid,
  revoked_at      timestamptz,
  version         integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  -- the venue must belong to the same organization
  FOREIGN KEY (venue_id, organization_id) REFERENCES venues (id, organization_id),
  CONSTRAINT memberships_scope CHECK (
    (role = 'owner' AND venue_id IS NULL AND cardinality(functions) = 0)
    OR (role = 'manager' AND venue_id IS NOT NULL AND cardinality(functions) = 0)
    OR (role = 'staff' AND venue_id IS NOT NULL)),
  CONSTRAINT memberships_known_functions CHECK (functions <@ ARRAY[
    'bookings.view', 'bookings.manage', 'checkin', 'courts.manage', 'hours.manage',
    'blackouts.manage', 'pricing.manage', 'staff.manage', 'finance.view', 'reports.view']::text[]),
  CONSTRAINT memberships_revocation CHECK ((status = 'revoked') = (revoked_at IS NOT NULL AND revoked_by IS NOT NULL))
);
-- one active row per user, organization, role and venue
CREATE UNIQUE INDEX memberships_one_active ON memberships
  (user_id, organization_id, role, COALESCE(venue_id, '00000000-0000-0000-0000-000000000000')) WHERE status = 'active';
CREATE INDEX memberships_user_idx ON memberships (user_id);
CREATE INDEX memberships_org_idx ON memberships (organization_id, status);

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;

CREATE POLICY memberships_select ON memberships FOR SELECT TO backspin_app, backspin_worker
  USING (organization_id = ANY (app.current_org_ids()) OR user_id = app.current_user_id());
CREATE POLICY memberships_insert ON memberships FOR INSERT TO backspin_app
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
CREATE POLICY memberships_update ON memberships FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids()))
  WITH CHECK (organization_id = ANY (app.current_org_ids()));

GRANT SELECT, INSERT ON memberships TO backspin_app;
GRANT UPDATE (status, revoked_by, revoked_at, version) ON memberships TO backspin_app;
GRANT SELECT ON memberships TO backspin_worker;
