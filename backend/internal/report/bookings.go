package report

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// loadBookings counts the venue's bookings that start in [from, to) by status, and adds up the price of those that
// stand (confirmed, checked_in, completed, no_show) per currency, ordered by currency. It is booked value, not revenue.
func loadBookings(ctx context.Context, tx pgx.Tx, venueID string, from, to time.Time, into *BookingDay) error {
	q, err := tx.Query(ctx, `SELECT status, count(*)::int FROM bookings WHERE venue_id = $1 AND starts_at >= $2 AND starts_at < $3 GROUP BY status`, venueID, from, to)
	if err != nil {
		return err
	}
	for q.Next() {
		var s string
		var n int
		if err := q.Scan(&s, &n); err != nil {
			q.Close()
			return err
		}
		into.ByStatus[s] = n
	}
	q.Close()
	if err := q.Err(); err != nil {
		return err
	}
	q, err = tx.Query(ctx, `
SELECT currency::text, sum(price_total_minor)::bigint FROM bookings
WHERE venue_id = $1 AND starts_at >= $2 AND starts_at < $3 AND status IN ('confirmed', 'checked_in', 'completed', 'no_show')
GROUP BY currency ORDER BY currency`, venueID, from, to)
	if err != nil {
		return err
	}
	defer q.Close()
	for q.Next() {
		var v BookedValue
		if err := q.Scan(&v.Currency, &v.AmountMinor); err != nil {
			return err
		}
		into.BookedValue = append(into.BookedValue, v)
	}
	return q.Err()
}

// loadOpen lists what is outstanding for the venue now: open payment exceptions and refunds that are requested or
// approved. It does not depend on the report date.
func loadOpen(ctx context.Context, tx pgx.Tx, venueID string) (Open, error) {
	out := Open{Exceptions: []ExceptionOpen{}, Refunds: []RefundOpen{}}
	q, err := tx.Query(ctx, `
SELECT e.kind, count(*)::int, COALESCE(sum(p.amount_minor), 0)::bigint
FROM payment_exceptions e
JOIN payment_intents p ON p.id = e.payment_id AND p.organization_id = e.organization_id
JOIN bookings b ON b.id = p.booking_id
WHERE e.status = 'open' AND b.venue_id = $1
GROUP BY e.kind ORDER BY e.kind`, venueID)
	if err != nil {
		return out, err
	}
	for q.Next() {
		var x ExceptionOpen
		if err := q.Scan(&x.Kind, &x.Count, &x.AmountMinor); err != nil {
			q.Close()
			return out, err
		}
		out.Exceptions = append(out.Exceptions, x)
	}
	q.Close()
	if err := q.Err(); err != nil {
		return out, err
	}
	q, err = tx.Query(ctx, `
SELECT r.status, count(*)::int, COALESCE(sum(r.amount_minor), 0)::bigint
FROM refunds r JOIN bookings b ON b.id = r.booking_id
WHERE r.status IN ('requested', 'approved') AND b.venue_id = $1
GROUP BY r.status ORDER BY r.status`, venueID)
	if err != nil {
		return out, err
	}
	defer q.Close()
	for q.Next() {
		var x RefundOpen
		if err := q.Scan(&x.Status, &x.Count, &x.AmountMinor); err != nil {
			return out, err
		}
		out.Refunds = append(out.Refunds, x)
	}
	return out, q.Err()
}
