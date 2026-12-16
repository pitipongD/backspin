// Package notification turns outbox events into in-app notifications for players (slice 32). Delivery is at least
// once; the outbox inbox and the unique (user, dedupe key) make a redelivered event write one row. The stored
// payload is built from an allow-list of identifiers, times and amounts: never a name, email, phone, user or
// organization id. The client renders the text from the kind and the payload.
package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
)

// Kinds of notification (the values the database accepts).
const (
	KindConfirmed        = "booking_confirmed"
	KindRescheduled      = "booking_rescheduled"
	KindCancelledByVenue = "booking_cancelled_by_venue"
	KindSlipRejected     = "payment_slip_rejected"
)

// Consumer is the inbox name of these handlers.
const Consumer = "notifications"

var (
	confirmedFields   = []string{"booking_id", "court_id", "starts_at", "ends_at", "amount_minor", "currency", "late"}
	rescheduledFields = []string{"booking_id", "reschedule_no", "from_court_id", "from_starts_at", "from_ends_at", "to_court_id", "to_starts_at", "to_ends_at"}
	cancelledFields   = []string{"booking_id", "court_id", "starts_at", "ends_at", "refund_id", "refund_amount_minor"}
	// slipRejectedFields leaves out the staff's reason on purpose: it is free text; the player reads it from their payments.
	slipRejectedFields = []string{"booking_id", "payment_id", "amount_minor", "currency", "hold_expires_at"}
)

// Register adds the consumers for booking.confirmed, booking.rescheduled, booking.cancelled and payment.rejected to the registry.
func Register(reg *outbox.Registry) error {
	if err := reg.Register("booking.confirmed", Consumer, handler(KindConfirmed, confirmedFields, nil)); err != nil {
		return err
	}
	if err := reg.Register("booking.rescheduled", Consumer, handler(KindRescheduled, rescheduledFields, nil)); err != nil {
		return err
	}
	if err := reg.Register("payment.rejected", Consumer, handler(KindSlipRejected, slipRejectedFields, nil)); err != nil {
		return err
	}
	// A player who cancels knows it: only a venue cancel is told.
	venueOnly := func(p map[string]any) bool { return p["initiator"] == "venue" }
	return reg.Register("booking.cancelled", Consumer, handler(KindCancelledByVenue, cancelledFields, venueOnly))
}

// handler builds the outbox handler for one kind. An event without a valid user id, or one the filter rejects, is
// acknowledged and writes nothing; a database error is returned so the event is retried.
func handler(kind string, fields []string, accept func(map[string]any) bool) outbox.Handler {
	return func(ctx context.Context, tx pgx.Tx, ev outbox.Event) error {
		var in map[string]any
		if err := json.Unmarshal(ev.Payload, &in); err != nil {
			return nil
		}
		user, _ := in["user_id"].(string)
		if !database.IsUUID(user) || (accept != nil && !accept(in)) {
			return nil
		}
		stored := map[string]any{}
		for _, f := range fields {
			if v, ok := in[f]; ok {
				stored[f] = v
			}
		}
		raw, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		bookingID, _ := in["booking_id"].(string)
		if !database.IsUUID(bookingID) {
			bookingID = ev.AggregateID
		}
		return insert(ctx, tx, user, kind, bookingID, raw, ev.EventType+":"+ev.ID)
	}
}

// insert writes one row. The worker role may insert but not read, and ON CONFLICT needs the right to read the
// conflict columns, so a duplicate is detected from the unique violation inside a savepoint and treated as done.
func insert(ctx context.Context, tx pgx.Tx, user, kind, bookingID string, payload []byte, dedupe string) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("notification: savepoint: %w", err)
	}
	_, err = sp.Exec(ctx, `INSERT INTO notifications (user_id, kind, booking_id, payload, dedupe_key) VALUES ($1, $2, $3, $4, $5)`,
		user, kind, bookingID, payload, dedupe)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return sp.Rollback(ctx) // already written by an earlier delivery
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		return fmt.Errorf("notification: insert: %w", err)
	}
	return sp.Commit(ctx)
}
