-- Slice 21: a player cancels their own booking. Migration 0021 denied refunds and audit events to the actor mode
-- completely; cancelling needs exactly two things from them, for the caller's own booking:
--   refunds       read (CancelBooking looks for the live refund), insert of a requested customer cancellation refund
--   audit_events  insert of the booking.cancel and refund.request events the cancel writes (never read)
-- Everything else of these tables stays denied. Policies are RESTRICTIVE for backspin_app and active only when
-- app.actor = 'customer'; staff and worker paths are unchanged. 0021 is not edited: its blanket policies are replaced.

DROP POLICY refunds_customer_actor_all ON refunds;
DROP POLICY audit_events_customer_actor_all ON audit_events;

-- refunds
CREATE POLICY refunds_customer_actor_select ON refunds AS RESTRICTIVE FOR SELECT TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer'
         OR EXISTS (SELECT 1 FROM bookings b WHERE b.id = refunds.booking_id AND b.user_id = app.current_user_id()));
CREATE POLICY refunds_customer_actor_insert ON refunds AS RESTRICTIVE FOR INSERT TO backspin_app
  WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer'
              OR (kind = 'cancellation' AND initiator = 'customer' AND status = 'requested'
                  AND requested_by = app.current_user_id()
                  AND EXISTS (SELECT 1 FROM bookings b WHERE b.id = refunds.booking_id AND b.user_id = app.current_user_id())));
CREATE POLICY refunds_customer_actor_update ON refunds AS RESTRICTIVE FOR UPDATE TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer') WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer');
CREATE POLICY refunds_customer_actor_delete ON refunds AS RESTRICTIVE FOR DELETE TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer');

-- audit_events
CREATE POLICY audit_events_customer_actor_select ON audit_events AS RESTRICTIVE FOR SELECT TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer');
CREATE POLICY audit_events_customer_actor_insert ON audit_events AS RESTRICTIVE FOR INSERT TO backspin_app
  WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer'
              OR (actor_type = 'user' AND actor_id = app.current_user_id()
                  AND ((action = 'booking.cancel' AND target_type = 'booking'
                        AND EXISTS (SELECT 1 FROM bookings b WHERE b.id = audit_events.target_id AND b.user_id = app.current_user_id()))
                    OR (action = 'refund.request' AND target_type = 'refund'
                        AND EXISTS (SELECT 1 FROM refunds r JOIN bookings b ON b.id = r.booking_id
                                    WHERE r.id = audit_events.target_id AND b.user_id = app.current_user_id())))));
CREATE POLICY audit_events_customer_actor_update ON audit_events AS RESTRICTIVE FOR UPDATE TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer') WITH CHECK (app.current_actor() IS DISTINCT FROM 'customer');
CREATE POLICY audit_events_customer_actor_delete ON audit_events AS RESTRICTIVE FOR DELETE TO backspin_app
  USING (app.current_actor() IS DISTINCT FROM 'customer');
