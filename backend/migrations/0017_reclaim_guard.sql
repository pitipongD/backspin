-- Slice 11: late-payment re-claim guard (DR-09 decided, DR-55 part B option 1; proposal, not yet approved).
-- `expired` stays terminal in booking_transition_allowed and in the Go transition table. The only way out is this
-- data-based exception in the bookings guard: `expired -> confirmed` is allowed when the booking has a succeeded
-- payment and an open late_payment exception on it, which only the slip verification path creates.
-- The body is the 0013 function (reschedule rule included) plus that one condition.
CREATE OR REPLACE FUNCTION bookings_guard() RETURNS trigger LANGUAGE plpgsql AS
$$
DECLARE moved boolean;
BEGIN
  IF NEW.id <> OLD.id OR NEW.user_id <> OLD.user_id OR NEW.organization_id <> OLD.organization_id
     OR NEW.venue_id <> OLD.venue_id OR NEW.timezone <> OLD.timezone OR NEW.quote_snapshot <> OLD.quote_snapshot
     OR NEW.policy_snapshot <> OLD.policy_snapshot OR NEW.price_total_minor <> OLD.price_total_minor
     OR NEW.currency <> OLD.currency OR NEW.channel <> OLD.channel THEN
    RAISE EXCEPTION 'booking % is immutable apart from its status and a recorded reschedule', OLD.id;
  END IF;
  moved := NEW.court_id <> OLD.court_id OR NEW.starts_at <> OLD.starts_at OR NEW.ends_at <> OLD.ends_at
           OR NEW.reschedule_count <> OLD.reschedule_count;
  IF moved THEN
    IF OLD.status <> 'confirmed' OR NEW.status <> OLD.status
       OR NEW.reschedule_count <> OLD.reschedule_count + 1
       OR NOT EXISTS (SELECT 1 FROM booking_reschedules r
                      WHERE r.booking_id = NEW.id AND r.reschedule_no = NEW.reschedule_count
                        AND r.from_court_id = OLD.court_id AND r.from_starts_at = OLD.starts_at AND r.from_ends_at = OLD.ends_at
                        AND r.to_court_id = NEW.court_id AND r.to_starts_at = NEW.starts_at AND r.to_ends_at = NEW.ends_at) THEN
      RAISE EXCEPTION 'booking % is immutable apart from its status and a recorded reschedule', OLD.id;
    END IF;
    NEW.version := OLD.version + 1;
    NEW.updated_at := now();
    RETURN NEW;
  END IF;
  IF NEW.status <> OLD.status THEN
    IF NOT booking_transition_allowed(OLD.status, NEW.status)
       AND NOT (OLD.status = 'expired' AND NEW.status = 'confirmed' AND EXISTS (
         SELECT 1 FROM payment_exceptions e
         JOIN payment_intents p ON p.id = e.payment_id AND p.organization_id = e.organization_id
         WHERE p.booking_id = OLD.id AND p.status = 'succeeded' AND e.kind = 'late_payment' AND e.status = 'open')) THEN
      RAISE EXCEPTION 'booking status transition % -> % is not allowed', OLD.status, NEW.status;
    END IF;
    NEW.version := OLD.version + 1;
    NEW.updated_at := now();
  END IF;
  RETURN NEW;
END
$$;
