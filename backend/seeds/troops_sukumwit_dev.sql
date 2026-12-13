-- Development seed for the Troops Sukumwit pilot venue. SYNTHETIC, LOCAL ONLY: never run against a shared or
-- production database. Run with `scripts/db.sh seed` (as the owner role, which bypasses RLS). Idempotent.
--
-- Everything below is a PLACEHOLDER to be confirmed with the venue, except where docs/OPERATIONS/
-- TROOPS-JOURNEY-ADAPTATION.md section 5 quotes the PDF: booking unit 1 hour, walk-in horizon 10 days, band
-- boundary 18:00, night price = day price + 100 THB. NOT from the PDF and invented for development: the number
-- of courts, opening hours (06:00-22:00), hold duration, buffer, and the absolute prices (day 300 THB, night
-- 400 THB per hour). Do not treat any of these as Troops facts. [CONFIRM WITH VENUE]

BEGIN;

INSERT INTO organizations (id, legal_name, display_name)
VALUES ('5eed0000-0000-4000-8000-000000000001', 'Troops (dev seed)', 'Troops')
ON CONFLICT (id) DO NOTHING;

INSERT INTO venues (id, organization_id, name, timezone, status)
VALUES ('5eed0000-0000-4000-8000-000000000002', '5eed0000-0000-4000-8000-000000000001', 'Troops Sukumwit', 'Asia/Bangkok', 'published')
ON CONFLICT (id) DO NOTHING;

INSERT INTO venue_policies (venue_id, organization_id, slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes)
VALUES ('5eed0000-0000-4000-8000-000000000002', '5eed0000-0000-4000-8000-000000000001', 60, 10, 900, 0)
ON CONFLICT (venue_id) DO NOTHING;

INSERT INTO courts (id, venue_id, organization_id, name, surface, indoor_outdoor, lighting, capacity, status)
VALUES
  ('5eed0000-0000-4000-8000-000000000011', '5eed0000-0000-4000-8000-000000000002', '5eed0000-0000-4000-8000-000000000001', 'Court 1', 'hard', 'outdoor', true, 4, 'active'),
  ('5eed0000-0000-4000-8000-000000000012', '5eed0000-0000-4000-8000-000000000002', '5eed0000-0000-4000-8000-000000000001', 'Court 2', 'hard', 'outdoor', true, 4, 'active')
ON CONFLICT (id) DO NOTHING;

INSERT INTO court_operating_hours (id, court_id, organization_id, weekday, local_open, local_close, effective_from)
SELECT gen_random_uuid(), c.id, c.organization_id, d, '06:00', '22:00', DATE '2026-01-01'
FROM courts c CROSS JOIN generate_series(0, 6) AS d
WHERE c.venue_id = '5eed0000-0000-4000-8000-000000000002'
  AND NOT EXISTS (SELECT 1 FROM court_operating_hours h WHERE h.court_id = c.id);

INSERT INTO price_rules (id, venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
VALUES
  ('5eed0000-0000-4000-8000-000000000021', '5eed0000-0000-4000-8000-000000000002', '5eed0000-0000-4000-8000-000000000001', 1, 'published', 127, 360, 1080, 30000, 'THB', 60),
  ('5eed0000-0000-4000-8000-000000000022', '5eed0000-0000-4000-8000-000000000002', '5eed0000-0000-4000-8000-000000000001', 2, 'published', 127, 1080, 1320, 40000, 'THB', 60)
ON CONFLICT (id) DO NOTHING;

-- PLACEHOLDER cancellation policy for local development only (slice 3). The refund percentages and hours are
-- invented to exercise the flow; the venue has not stated any. Replace with the venue's real values. The reschedule
-- values (once, 24 hours' notice) come from the Journey PDF and are also unconfirmed. The check-in window (opens 30
-- minutes before the start, closes 15 minutes after) is invented for local testing (OD-3 has no value).
INSERT INTO cancellation_policies (id, organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, reschedule_limit, reschedule_min_notice_hours, check_in_opens_minutes_before, check_in_closes_minutes_after)
VALUES ('5eed0000-0000-4000-8000-000000000031', '5eed0000-0000-4000-8000-000000000001', '5eed0000-0000-4000-8000-000000000002', 1, 'published', TIMESTAMPTZ '2026-01-01 00:00+07',
        '[{"min_hours_before": 24, "refund_percent": 100}, {"min_hours_before": 0, "refund_percent": 0}]', 100, 1, 24, 30, 15)
ON CONFLICT (id) DO NOTHING;

COMMIT;
