// Package player is the only caller of the write services on behalf of a signed-in player (slice 20, ADR-013).
//
// The booking and payment services take a transaction in the venue organization's tenant context, which is a
// member's view. For a player the package therefore (1) takes the user id from its caller, never from a request,
// (2) resolves the court, booking or intent through the customer view, so anything that is not public or not the
// player's own is ErrNotFound, and (3) runs the service with app.actor = 'customer', which switches on the
// restrictive policies of migration 0021: the app role may then write only the player's own booking rows. Those
// policies guard against bugs in code like this; code that leaves the setting unset is not stopped by them.
package player

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/refund"
)

var (
	// ErrNotFound: the court is not public, or the booking or intent is not the caller's, or the id is unknown. The
	// three are indistinguishable on purpose.
	ErrNotFound = errors.New("player: not found")
	// ErrTooManyHolds: the player already has the maximum number of active holds.
	ErrTooManyHolds = errors.New("player: too many active holds")
	// ErrNotCancellable: the booking has started, or is in a state a player cannot cancel from.
	ErrNotCancellable = errors.New("player: booking can no longer be cancelled")
)

const (
	maxSlipRefLength = 200
	maxReasonLength  = 500
)

// Service holds the dependencies. MaxActiveHolds is the cap of active holds per player across all venues.
type Service struct {
	Pool           *database.Pool
	MaxActiveHolds int
	Now            func() time.Time
}

// Hold holds a court interval for the player. A repeated call with the same key returns the first booking, also
// when the player is at the cap. Hold expiry of other players' bookings is cleared first in a system step that is
// not in actor mode; a hold that expires between that step and this one makes the call fail with
// occupancy.ErrSlotUnavailable (the caller retries), because the player's transaction may not clear other
// players' rows.
func (s *Service) Hold(ctx context.Context, userID, idempotencyKey, courtID string, start, end time.Time) (booking.Booking, error) {
	var org string
	err := s.Pool.WithCustomerTx(ctx, userID, func(tx pgx.Tx) error {
		return one(ctx, tx, courtID, &org, `SELECT organization_id::text FROM courts WHERE id = $1 AND status = 'active'`)
	})
	if err != nil {
		return booking.Booking{}, err
	}
	tc := database.TenantContext{UserID: userID, OrgIDs: []string{org}}
	err = s.Pool.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) error {
		_, err := booking.ExpireDue(ctx, tx, s.Now())
		return err
	})
	if err != nil {
		return booking.Booking{}, err
	}
	var b booking.Booking
	err = s.Pool.WithActorTx(ctx, tc, database.ActorCustomer, func(tx pgx.Tx) (err error) {
		// One player's holds are serialised, so two parallel requests cannot both pass the cap check below.
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, userID); err != nil {
			return err
		}
		now := s.Now()
		if b, err = booking.Create(ctx, tx, booking.CreateInput{UserID: userID, CourtID: courtID, IdempotencyKey: idempotencyKey, Start: start, End: end, Now: now}); err != nil {
			return err
		}
		// Count after creating: a retry of an earlier hold is already inside the count, and a refusal rolls the
		// new hold back. The count reads the player's own rows in every organization through the customer role.
		var active int
		if _, err = tx.Exec(ctx, `SET LOCAL ROLE backspin_customer`); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM bookings WHERE status IN ('held', 'awaiting_payment') AND hold_expires_at > $1`, now).Scan(&active); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `RESET ROLE`); err != nil {
			return err
		}
		if active > s.MaxActiveHolds {
			return ErrTooManyHolds
		}
		return nil
	})
	if err != nil {
		return booking.Booking{}, err
	}
	return b, nil
}

// CreateIntent creates (or returns the active) payment intent of the player's own booking.
func (s *Service) CreateIntent(ctx context.Context, userID, bookingID string) (payment.Intent, error) {
	var org string
	err := s.Pool.WithCustomerTx(ctx, userID, func(tx pgx.Tx) error {
		return one(ctx, tx, bookingID, &org, `SELECT organization_id::text FROM bookings WHERE id = $1`)
	})
	if err != nil {
		return payment.Intent{}, err
	}
	var in payment.Intent
	err = s.Pool.WithActorTx(ctx, database.TenantContext{UserID: userID, OrgIDs: []string{org}}, database.ActorCustomer, func(tx pgx.Tx) (err error) {
		in, err = payment.CreateIntent(ctx, tx, bookingID, s.Now())
		return
	})
	return in, err
}

// SubmitSlip attaches a slip to the intent of the player's own booking.
func (s *Service) SubmitSlip(ctx context.Context, userID, intentID, slipRef, slipSHA256 string) (payment.Intent, error) {
	var org, bookingID string
	err := s.Pool.WithCustomerTx(ctx, userID, func(tx pgx.Tx) error {
		if !database.IsUUID(intentID) {
			return ErrNotFound
		}
		err := tx.QueryRow(ctx, `SELECT b.organization_id::text, b.id::text FROM payment_intents p JOIN bookings b ON b.id = p.booking_id WHERE p.id = $1`,
			intentID).Scan(&org, &bookingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return payment.Intent{}, err
	}
	if len(slipRef) > maxSlipRefLength {
		return payment.Intent{}, payment.ErrInvalidInput
	}
	var in payment.Intent
	err = s.Pool.WithActorTx(ctx, database.TenantContext{UserID: userID, OrgIDs: []string{org}}, database.ActorCustomer, func(tx pgx.Tx) (err error) {
		in, err = payment.SubmitSlip(ctx, tx, payment.SlipInput{BookingID: bookingID, SlipRef: slipRef, SlipSHA256: slipSHA256, Now: s.Now()})
		return
	})
	return in, err
}

// one reads a single string column for an id, ErrNotFound when the id is malformed or the row is not visible.
func one(ctx context.Context, tx pgx.Tx, id string, dst *string, query string) error {
	if !database.IsUUID(id) {
		return ErrNotFound
	}
	err := tx.QueryRow(ctx, query, id).Scan(dst)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Cancel cancels the caller's own booking (slice 21). An unpaid booking is released; a paid one gets the refund
// request its own policy snapshot prescribes (initiator customer, status requested, for staff to decide). A booking
// that has started cannot be cancelled; a booking that is already cancelled returns the first result again.
func (s *Service) Cancel(ctx context.Context, userID, bookingID, reason string) (payment.CancelResult, error) {
	var org string
	err := s.Pool.WithCustomerTx(ctx, userID, func(tx pgx.Tx) error {
		return one(ctx, tx, bookingID, &org, `SELECT organization_id::text FROM bookings WHERE id = $1`)
	})
	if err != nil {
		return payment.CancelResult{}, err
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(reason)); n == 0 || n > maxReasonLength {
		return payment.CancelResult{}, payment.ErrInvalidInput
	}
	var res payment.CancelResult
	err = s.Pool.WithActorTx(ctx, database.TenantContext{UserID: userID, OrgIDs: []string{org}}, database.ActorCustomer, func(tx pgx.Tx) error {
		now := s.Now()
		b, err := booking.Load(ctx, tx, bookingID)
		if err != nil {
			return err
		}
		switch b.Status {
		case booking.Cancelled:
		case booking.Held, booking.AwaitingPayment, booking.Confirmed:
			if !b.Start.After(now) {
				return ErrNotCancellable
			}
		default:
			return ErrNotCancellable
		}
		res, err = payment.CancelBooking(ctx, tx, payment.CancelInput{BookingID: bookingID, ActorID: userID, Reason: reason, Initiator: refund.Customer, Now: now})
		return err
	})
	return res, err
}
