package occupancy

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Orphans lists broken links between bookings and court_occupancy (ADR-014 item 9). Both lists must be empty.
type Orphans struct {
	// OccupancyWithoutBooking holds source IDs of booking occupancy rows that no blocking booking owns.
	OccupancyWithoutBooking []string
	// BlockingBookingWithoutOccupancy holds IDs of blocking bookings that have no occupancy row.
	BlockingBookingWithoutOccupancy []string
}

// FindOrphans reads both directions of the booking and occupancy link inside the tenant context. It only reads:
// repair is a human decision.
func FindOrphans(ctx context.Context, tx pgx.Tx) (Orphans, error) {
	var o Orphans
	var err error
	if o.OccupancyWithoutBooking, err = ids(ctx, tx, `
SELECT o.source_id::text FROM court_occupancy o
WHERE o.source_type = 'booking'
  AND NOT EXISTS (SELECT 1 FROM bookings b WHERE b.id = o.source_id AND b.status IN ('held', 'awaiting_payment', 'confirmed', 'checked_in'))
ORDER BY 1`); err != nil {
		return Orphans{}, err
	}
	if o.BlockingBookingWithoutOccupancy, err = ids(ctx, tx, `
SELECT b.id::text FROM bookings b
WHERE b.status IN ('held', 'awaiting_payment', 'confirmed', 'checked_in')
  AND NOT EXISTS (SELECT 1 FROM court_occupancy o WHERE o.source_type = 'booking' AND o.source_id = b.id)
ORDER BY 1`); err != nil {
		return Orphans{}, err
	}
	return o, nil
}

func ids(ctx context.Context, tx pgx.Tx, q string) ([]string, error) {
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
