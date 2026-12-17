-- 0023: a blackout can be lifted (slice 29, design 2026-12-31-phase1-slice29-blackout-routes-design.md). Forward-only.
-- Migration 0007 left court_blackouts insert-only and said lifting was a later, separately designed action. The lift
-- is recorded on the blackout row: when, by whom and why. Those three columns are null while the blackout is active
-- and can be set exactly once, all together, with a non-blank reason; nothing else of the row can ever change, and no
-- role can delete a blackout. The blackout's occupancy rows are deleted by the service (the runtime role already may
-- delete court_occupancy rows of its organization). No new role; backspin_worker and backspin_customer get nothing.

ALTER TABLE court_blackouts
  ADD COLUMN lifted_at   timestamptz,
  ADD COLUMN lifted_by   uuid,
  ADD COLUMN lift_reason text;

CREATE FUNCTION court_blackouts_lift_only() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF OLD.lifted_at IS NOT NULL OR OLD.lifted_by IS NOT NULL OR OLD.lift_reason IS NOT NULL THEN
    RAISE EXCEPTION 'blackout % is already lifted', OLD.id;
  END IF;
  IF NEW.lifted_at IS NULL OR NEW.lifted_by IS NULL OR NEW.lift_reason IS NULL OR btrim(NEW.lift_reason) = '' THEN
    RAISE EXCEPTION 'a lift of blackout % needs a time, a user and a reason', OLD.id;
  END IF;
  IF ROW(NEW.id, NEW.court_id, NEW.organization_id, NEW.during, NEW.reason, NEW.created_at)
     IS DISTINCT FROM ROW(OLD.id, OLD.court_id, OLD.organization_id, OLD.during, OLD.reason, OLD.created_at) THEN
    RAISE EXCEPTION 'blackout % can only be lifted, not changed', OLD.id;
  END IF;
  RETURN NEW;
END
$$;
CREATE TRIGGER court_blackouts_lift_only BEFORE UPDATE ON court_blackouts
  FOR EACH ROW EXECUTE FUNCTION court_blackouts_lift_only();

CREATE POLICY court_blackouts_update ON court_blackouts FOR UPDATE TO backspin_app
  USING (organization_id = ANY (app.current_org_ids()))
  WITH CHECK (organization_id = ANY (app.current_org_ids()));
GRANT UPDATE (lifted_at, lifted_by, lift_reason) ON court_blackouts TO backspin_app;
