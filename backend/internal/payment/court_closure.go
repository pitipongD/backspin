package payment

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/refund"
)

// Slice 31: closing a court and cancelling the bookings inside it, in one transaction (DR-17 default: the venue
// cancels, the player gets a full refund request; notice and compensation are not part of this).

// ErrTooManyConflicts is returned when more bookings than maxClosureBookings are inside the closure. Nothing is written.
var ErrTooManyConflicts = errors.New("payment: more than 50 bookings are inside the closure")

// maxClosureBookings is a variable only so a test can lower it.
var maxClosureBookings = 50

// ClosureCancel is one booking the closure cancelled. RefundID is empty (and RefundMinor 0) when nothing is owed.
type ClosureCancel struct {
	BookingID, RefundID string
	RefundMinor         int64
}

// ClosureSkip is a booking inside the closure that was left alone, with the reason ("started").
type ClosureSkip struct{ BookingID, Reason string }

// ClosureResult says what the closure did. Conflicts lists the ids of every booking inside the interval.
type ClosureResult struct {
	Blackout  occupancy.BlackoutResult
	Conflicts []string
	Cancelled []ClosureCancel
	Skipped   []ClosureSkip
}

// CloseCourtCancellingBookings applies the blackout (which locks the court row and audits), cancels every conflicting
// booking that has not started as the venue, in ascending id order, then blocks the time they freed with the same
// blackout. The input must carry an actor. Any failure returns an error and the caller rolls the transaction back.
func CloseCourtCancellingBookings(ctx context.Context, tx pgx.Tx, in occupancy.BlackoutInput) (ClosureResult, error) {
	var res ClosureResult
	if in.ActorID == "" {
		return res, ErrInvalidInput
	}
	in.CancelRequested = true
	var err error
	if res.Blackout, err = occupancy.ApplyBlackout(ctx, tx, in); err != nil {
		return res, err
	}
	res.Conflicts = []string{}
	if len(res.Blackout.ConflictSourceIDs) > 0 {
		rows, err := tx.Query(ctx, `SELECT id::text FROM bookings WHERE id = ANY($1::uuid[]) ORDER BY id`, res.Blackout.ConflictSourceIDs)
		if err != nil {
			return res, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return res, err
			}
			res.Conflicts = append(res.Conflicts, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return res, err
		}
	}
	if len(res.Conflicts) > maxClosureBookings {
		return res, ErrTooManyConflicts
	}
	for _, id := range res.Conflicts {
		b, err := booking.LockForUpdate(ctx, tx, id)
		if err != nil {
			return res, err
		}
		if err := booking.CancellableAt(b, in.Now); err != nil {
			if errors.Is(err, booking.ErrNotCancellable) {
				res.Skipped = append(res.Skipped, ClosureSkip{BookingID: id, Reason: "started"})
				continue
			}
			return res, err
		}
		r, err := CancelBooking(ctx, tx, CancelInput{BookingID: id, ActorID: in.ActorID, Initiator: refund.Venue, Now: in.Now,
			Reason: "court closed: " + strings.TrimSpace(in.Reason)})
		if err != nil {
			return res, err
		}
		c := ClosureCancel{BookingID: id, RefundID: r.RefundID}
		if r.RefundID != "" && r.Refund != nil {
			c.RefundMinor = r.Refund.AmountMinor
		}
		res.Cancelled = append(res.Cancelled, c)
	}
	if _, err := occupancy.CoverBlackout(ctx, tx, res.Blackout.BlackoutID, in.Now); err != nil {
		return res, err
	}
	return res, nil
}
