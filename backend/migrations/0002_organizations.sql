-- 0002: organizations, the tenant root, with row-level security (ADR-013).
-- Draft scaffold for Phase 1 item 2. Only the minimum columns that do not depend on open decisions
-- (verification fields and KYC depend on DR-23; identity on DR-04). Creating an organization needs an
-- identity and a controlled write path, so the runtime role gets no INSERT policy yet.

CREATE TABLE organizations (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  legal_name    text        NOT NULL CHECK (length(btrim(legal_name)) > 0),
  display_name  text        NOT NULL CHECK (length(btrim(display_name)) > 0),
  version       integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations FORCE ROW LEVEL SECURITY;

-- Tenant tables allow rows whose organization is in the actor's active grants (ADR-013 rule 4).
CREATE POLICY organizations_select ON organizations
  FOR SELECT TO tennisone_app, tennisone_worker
  USING (id = ANY (app.current_org_ids()));

CREATE POLICY organizations_update ON organizations
  FOR UPDATE TO tennisone_app
  USING (id = ANY (app.current_org_ids()))
  WITH CHECK (id = ANY (app.current_org_ids()));

-- No INSERT or DELETE policy for runtime roles: deny by default. The application role never deletes tenants.
GRANT SELECT, UPDATE ON organizations TO tennisone_app;
GRANT SELECT ON organizations TO tennisone_worker;
