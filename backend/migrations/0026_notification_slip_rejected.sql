-- Slice 35: a fourth kind of in-app notification, a rejected slip. Only the kind check changes: no table, role or
-- grant. The payload for this kind holds identifiers, the amount and the hold deadline, never the staff's reason.
-- Forward-only; earlier migrations are not edited.

ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
  CHECK (kind IN ('booking_confirmed', 'booking_rescheduled', 'booking_cancelled_by_venue', 'payment_slip_rejected'));
