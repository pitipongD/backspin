package availability

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/pricing"
)

// Day returns the availability grid of one court for one venue-local date (YYYY-MM-DD). It reads inside the
// caller's tenant transaction and takes no lock. It returns occupancy.ErrCourtNotBookable when the court is missing,
// hidden by row-level security, not active, or its venue is not published or has no policy, and ErrInvalidDate
// (before any database access) for a date that is not a real calendar date.
func Day(ctx context.Context, tx pgx.Tx, courtID, date string, now time.Time) (Grid, error) {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return Grid{}, ErrInvalidDate
	}
	in := Input{CourtID: courtID, Date: date, Now: now}
	var courtStatus, venueStatus, tzName string
	err = tx.QueryRow(ctx, `
SELECT c.status, v.status, v.id::text, v.timezone, p.slot_minutes, p.booking_horizon_days, p.buffer_minutes
FROM courts c
JOIN venues v ON v.id = c.venue_id AND v.organization_id = c.organization_id
JOIN venue_policies p ON p.venue_id = v.id
WHERE c.id = $1`, courtID).
		Scan(&courtStatus, &venueStatus, &in.VenueID, &tzName, &in.Policy.SlotMinutes, &in.Policy.BookingHorizonDays, &in.Policy.BufferMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grid{}, occupancy.ErrCourtNotBookable // missing, hidden by RLS, or the venue has no policy
	}
	if err != nil {
		return Grid{}, err
	}
	if courtStatus != "active" || venueStatus != "published" {
		return Grid{}, occupancy.ErrCourtNotBookable
	}
	if in.Timezone, err = time.LoadLocation(tzName); err != nil {
		return Grid{}, err
	}

	rows, err := tx.Query(ctx, `
SELECT (EXTRACT(HOUR FROM local_open) * 60 + EXTRACT(MINUTE FROM local_open))::int,
       (EXTRACT(HOUR FROM local_close) * 60 + EXTRACT(MINUTE FROM local_close))::int
FROM court_operating_hours
WHERE court_id = $1 AND weekday = $2 AND effective_from <= $3::date AND (effective_to IS NULL OR effective_to >= $3::date)
ORDER BY local_open`, courtID, int(day.Weekday()), day)
	if err != nil {
		return Grid{}, err
	}
	for rows.Next() {
		var w Window
		if err := rows.Scan(&w.OpenMinute, &w.CloseMinute); err != nil {
			rows.Close()
			return Grid{}, err
		}
		if w.CloseMinute == 0 { // closes at local midnight
			w.CloseMinute = 1440
		}
		in.Windows = append(in.Windows, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Grid{}, err
	}

	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, in.Timezone)
	to := from.AddDate(0, 0, 1).Add(time.Duration(in.Policy.BufferMinutes) * time.Minute)
	orows, err := tx.Query(ctx, `
SELECT lower(during), upper(during), hold_expires_at FROM court_occupancy
WHERE court_id = $1 AND during && tstzrange($2, $3)`, courtID, from, to)
	if err != nil {
		return Grid{}, err
	}
	for orows.Next() {
		var o Occupied
		if err := orows.Scan(&o.From, &o.To, &o.ExpiresAt); err != nil {
			orows.Close()
			return Grid{}, err
		}
		in.Occupied = append(in.Occupied, o)
	}
	orows.Close()
	if err := orows.Err(); err != nil {
		return Grid{}, err
	}

	if in.Rules, err = pricing.LoadPublished(ctx, tx, in.VenueID); err != nil {
		return Grid{}, err
	}
	return Build(in)
}
