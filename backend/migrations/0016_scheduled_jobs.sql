-- 0016: scheduled jobs and the worker's expiry sweep (slice 9; ADR-007 item 6, ADR-014 item 8). Forward-only; draft
-- under the slice 9 waiver extension.
-- scheduled_jobs is global scheduler state, not tenant data: no organization_id and no RLS by design. Only the worker
-- role may touch it (SELECT, UPDATE); jobs are created by migrations, never by a runtime role. A job is claimed with
-- FOR UPDATE SKIP LOCKED and fenced by lock_token, so a runner whose lease expired cannot overwrite the schedule.

CREATE TABLE scheduled_jobs (
  name             text        PRIMARY KEY CHECK (length(btrim(name)) > 0),
  interval_seconds integer     NOT NULL CHECK (interval_seconds > 0),
  next_run_at      timestamptz NOT NULL,
  locked_until     timestamptz,
  lock_token       bigint      NOT NULL DEFAULT 0,
  last_started_at  timestamptz,
  last_finished_at timestamptz,
  last_error_class text        -- a class only ('error', 'panic'), never an error message
);
GRANT SELECT, UPDATE ON scheduled_jobs TO backspin_worker;

-- The sweep interval is a row value (a provisional 30 seconds), not a constant in code.
INSERT INTO scheduled_jobs (name, interval_seconds, next_run_at) VALUES ('booking.expire_due', 30, now());

-- The worker's only cross-tenant read (ADR-013 note): organization IDs that have an expired hold, nothing else.
-- SECURITY DEFINER because the worker cannot list tenants under RLS. The owner must be able to read court_occupancy
-- across tenants (a superuser or BYPASSRLS owner, as in local development); the production owner role is to be
-- decided with ADR-015 and this function returns nothing if the owner is itself bound by FORCE ROW LEVEL SECURITY.
CREATE FUNCTION app.orgs_with_due_holds(p_now timestamptz) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT DISTINCT organization_id FROM court_occupancy WHERE hold_expires_at IS NOT NULL AND hold_expires_at < p_now
$$;
REVOKE ALL ON FUNCTION app.orgs_with_due_holds(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.orgs_with_due_holds(timestamptz) TO backspin_worker;

-- Expiring a booking records a booking_events row (booking.apply). The worker may insert it for the organization in
-- its tenant context only; it still cannot update or delete events.
CREATE POLICY booking_events_worker_insert ON booking_events FOR INSERT TO backspin_worker
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT INSERT ON booking_events TO backspin_worker;
