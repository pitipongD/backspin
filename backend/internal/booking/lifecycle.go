package booking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
)

// Errors of the check-in, completion and no-show path.
var (
	ErrCheckInNotConfigured = errors.New("booking: the booking's policy snapshot has no check-in window")
	ErrOutsideCheckInWindow = errors.New("booking: outside the check-in window")
	ErrNotYetEnded          = errors.New("booking: the booked interval has not ended")
	ErrWindowStillOpen      = errors.New("booking: the check-in window has not closed")
)

// LifecycleInput is a staff action on a booking. ActorID is recorded but not authorized: identity and permissions
// are not built (DR-04). Now is passed in so callers and tests control time. Reason is required for MarkNoShow.
type LifecycleInput struct {
	BookingID, ActorID, Reason string
	Now                        time.Time
}

// LifecycleResult says what happened. Changed is false when the booking was already in the target state.
type LifecycleResult struct {
	Booking Booking
	Changed bool
}

// CheckIn moves a confirmed booking to checked_in from (start - opens) to (start + closes), both ends included, using
// the window in the booking's own policy snapshot (T1-AC-096). The court stays held.
func CheckIn(ctx context.Context, tx pgx.Tx, in LifecycleInput) (LifecycleResult, error) {
	return step(ctx, tx, in, CheckedIn, "booking.checked_in", audit.BookingCheckIn, "checked in", func(b Booking, w *window) error {
		if w == nil {
			return ErrCheckInNotConfigured
		}
		if in.Now.Before(b.Start.Add(-w.opens)) || in.Now.After(b.Start.Add(w.closes)) {
			return ErrOutsideCheckInWindow
		}
		return nil
	})
}

// Complete moves a checked-in booking to completed at or after its booked end and releases the court.
func Complete(ctx context.Context, tx pgx.Tx, in LifecycleInput) (LifecycleResult, error) {
	return step(ctx, tx, in, Completed, "booking.completed", audit.BookingComplete, "completed", func(b Booking, _ *window) error {
		if in.Now.Before(b.End) {
			return ErrNotYetEnded
		}
		return nil
	})
}

// MarkNoShow moves a confirmed booking to no_show strictly after the check-in window has closed and releases the
// court (T1-AC-096). It creates no refund and no ledger entry: what a no-show does to the money is not decided.
func MarkNoShow(ctx context.Context, tx pgx.Tx, in LifecycleInput) (LifecycleResult, error) {
	if strings.TrimSpace(in.Reason) == "" {
		return LifecycleResult{}, ErrInvalidInput
	}
	return step(ctx, tx, in, NoShow, "booking.no_show", audit.BookingNoShow, in.Reason, func(b Booking, w *window) error {
		if w == nil {
			return ErrCheckInNotConfigured
		}
		if !in.Now.After(b.Start.Add(w.closes)) {
			return ErrWindowStillOpen
		}
		return nil
	})
}

type window struct{ opens, closes time.Duration }

// step is the shared body: validate, lock the booking, no-op when already in the target state, check the source
// status, check the time rule, then apply the transition and queue the event.
func step(ctx context.Context, tx pgx.Tx, in LifecycleInput, to Status, eventType, auditAction, reason string, timeRule func(Booking, *window) error) (LifecycleResult, error) {
	if !database.IsUUID(in.BookingID) || !database.IsUUID(in.ActorID) {
		return LifecycleResult{}, ErrInvalidInput
	}
	b, err := LockForUpdate(ctx, tx, in.BookingID)
	if err != nil {
		return LifecycleResult{}, err
	}
	if b.Status == to {
		return LifecycleResult{Booking: b}, nil
	}
	if !CanTransition(b.Status, to) {
		return LifecycleResult{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, b.Status, to)
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT policy_snapshot->'cancellation' FROM bookings WHERE id = $1`, b.ID).Scan(&raw); err != nil {
		return LifecycleResult{}, err
	}
	policy, err := cancellation.ParseSnapshot(raw)
	if err != nil {
		return LifecycleResult{}, err
	}
	var w *window
	if policy != nil && policy.HasCheckInWindow() {
		w = &window{opens: time.Duration(*policy.CheckInOpensMinutes) * time.Minute, closes: time.Duration(*policy.CheckInClosesMinutes) * time.Minute}
	}
	if err := timeRule(b, w); err != nil {
		return LifecycleResult{}, err
	}
	actor := in.ActorID
	if err := apply(ctx, tx, b, to, &actor, reason, in.Now); err != nil {
		return LifecycleResult{}, err
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: b.OrganizationID, ActorID: in.ActorID, Action: auditAction, TargetType: "booking", TargetID: b.ID,
		Reason: reason, At: in.Now, Detail: map[string]any{"previous_status": string(b.Status), "status": string(to)}}); err != nil {
		return LifecycleResult{}, err
	}
	payload, _ := json.Marshal(map[string]any{"booking_id": b.ID, "court_id": b.CourtID, "starts_at": b.Start.UTC(), "ends_at": b.End.UTC(), "status": string(to)})
	if _, err := outbox.Enqueue(ctx, tx, outbox.NewEvent{AggregateType: "booking", AggregateID: b.ID, EventType: eventType,
		Payload: payload, DedupeKey: eventType + ":" + b.ID}); err != nil {
		return LifecycleResult{}, err
	}
	b.Status = to
	return LifecycleResult{Booking: b, Changed: true}, nil
}
