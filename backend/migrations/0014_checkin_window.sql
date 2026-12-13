-- Slice 5: check-in window (BR-004, BR-007, REQ-005 OD-3). The window is venue data inside the versioned cancellation
-- policy; bookings read it from their own snapshot only. Both values are set or both are null (null: the venue has no
-- configured window, so the system neither checks in nor marks no-show).

ALTER TABLE cancellation_policies
  ADD COLUMN check_in_opens_minutes_before integer CHECK (check_in_opens_minutes_before >= 0),
  ADD COLUMN check_in_closes_minutes_after integer CHECK (check_in_closes_minutes_after >= 0),
  ADD CONSTRAINT cancellation_policies_check_in_pair
    CHECK ((check_in_opens_minutes_before IS NULL) = (check_in_closes_minutes_after IS NULL));

CREATE OR REPLACE FUNCTION cancellation_policies_immutable() RETURNS trigger LANGUAGE plpgsql AS
$$
BEGIN
  IF NEW.status = 'retired' AND OLD.status = 'published'
     AND ROW(NEW.organization_id, NEW.venue_id, NEW.version, NEW.effective_from, NEW.customer_tiers, NEW.venue_cancel_refund_percent,
             NEW.reschedule_limit, NEW.reschedule_min_notice_hours, NEW.check_in_opens_minutes_before, NEW.check_in_closes_minutes_after)
         IS NOT DISTINCT FROM
         ROW(OLD.organization_id, OLD.venue_id, OLD.version, OLD.effective_from, OLD.customer_tiers, OLD.venue_cancel_refund_percent,
             OLD.reschedule_limit, OLD.reschedule_min_notice_hours, OLD.check_in_opens_minutes_before, OLD.check_in_closes_minutes_after) THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'cancellation policy % is immutable once published', OLD.id;
END
$$;
