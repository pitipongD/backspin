-- 0001: runtime roles and tenant-context helpers (ADR-013 rule 4, unverified until run in CI).
-- Forward-only. Runs as the owner role. Draft: requires approval of ADR-013/015 schema review before real use.

CREATE EXTENSION IF NOT EXISTS btree_gist; -- required by ADR-014 (court_occupancy exclusion constraint)

-- Runtime roles: not owners, no superuser, and no BYPASSRLS (ADR-013). They are NOLOGIN groups here;
-- scripts/db-bootstrap-roles.sh gives them a login password from the environment for local development.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tennisone_app') THEN
    CREATE ROLE tennisone_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tennisone_worker') THEN
    CREATE ROLE tennisone_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;
END
$$;

CREATE SCHEMA IF NOT EXISTS app;
GRANT USAGE ON SCHEMA app TO tennisone_app, tennisone_worker;

-- Request context is set per transaction with SET LOCAL (never session-level SET), so it is safe with
-- transaction-mode pooling (ADR-013). Missing or empty settings yield no access.
CREATE OR REPLACE FUNCTION app.current_user_id() RETURNS uuid
LANGUAGE sql STABLE AS
$$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;

CREATE OR REPLACE FUNCTION app.current_org_ids() RETURNS uuid[]
LANGUAGE sql STABLE AS
$$ SELECT COALESCE(NULLIF(current_setting('app.org_ids', true), '')::uuid[], ARRAY[]::uuid[]) $$;

GRANT EXECUTE ON FUNCTION app.current_user_id(), app.current_org_ids() TO tennisone_app, tennisone_worker;
