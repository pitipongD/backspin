-- 0028: create an organization and its first owner (slice 44; T1-REQ-002, AUTHORIZATION_MATRIX section 5, ADR-013).
-- Until now nothing could create an organization: 0002 gave the runtime role no INSERT and no policy on purpose.
-- This adds the one controlled write path as a SECURITY DEFINER function, with a pinned search_path (the pattern of
-- 0016). The runtime role gets EXECUTE on it and still has no INSERT on organizations; the worker and customer
-- roles get nothing. The function makes the organization and its first owner membership in one statement
-- sequence, so an organization never exists without an active owner (the last-owner rule holds from the first row).
--
-- Two things this does NOT do, stated plainly:
-- 1. The user id is a parameter. Nothing in SQL stops the runtime role calling it with another user's id; the
--    guarantee is that the API passes only the authenticated user. The function only refuses unknown and disabled
--    users, blank names and a user over the limit.
-- 2. Like app.orgs_with_due_holds (0016) it relies on the function owner being able to write rows that FORCE ROW
--    LEVEL SECURITY would otherwise hide (a superuser or BYPASSRLS owner, as in local development). If the
--    production owner role is bound by RLS (ADR-015, undecided) the inserts below would be refused and the function
--    would need that decided first.
-- The per-user limit is counted under an advisory lock on the user, so two concurrent calls cannot both pass.
-- Forward-only: there is no down migration; to withdraw it, a later migration drops the function.

CREATE FUNCTION app.create_organization(p_user uuid, p_legal_name text, p_display_name text, p_max_owned integer)
RETURNS TABLE (organization_id uuid, membership_id uuid)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
  v_legal   text := btrim(p_legal_name);
  v_display text := btrim(p_display_name);
  v_org     uuid;
  v_member  uuid;
  v_owned   integer;
BEGIN
  IF v_legal IS NULL OR v_legal = '' OR v_display IS NULL OR v_display = '' THEN
    RAISE EXCEPTION 'organization names must not be blank' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF p_max_owned IS NULL OR p_max_owned < 1 THEN
    RAISE EXCEPTION 'the limit must be at least 1' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_user AND status = 'active') THEN
    RAISE EXCEPTION 'unknown or disabled user' USING ERRCODE = 'invalid_parameter_value';
  END IF;

  PERFORM pg_advisory_xact_lock(hashtextextended('create_organization:' || p_user::text, 0));
  SELECT count(*) INTO v_owned FROM memberships m
   WHERE m.user_id = p_user AND m.role = 'owner' AND m.status = 'active';
  IF v_owned >= p_max_owned THEN
    RAISE EXCEPTION 'organization_limit_reached';
  END IF;

  INSERT INTO organizations (legal_name, display_name) VALUES (v_legal, v_display) RETURNING id INTO v_org;
  INSERT INTO memberships (user_id, organization_id, role, status, granted_by, granted_at)
  VALUES (p_user, v_org, 'owner', 'active', p_user, now()) RETURNING id INTO v_member;
  organization_id := v_org;
  membership_id := v_member;
  RETURN NEXT;
END;
$$;
REVOKE ALL ON FUNCTION app.create_organization(uuid, text, text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.create_organization(uuid, text, text, integer) TO backspin_app;
