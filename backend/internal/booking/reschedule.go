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
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
)

// Errors of the reschedule path.
var (
	ErrRescheduleNotAllowed = errors.New("booking: this booking cannot be rescheduled")
	ErrRescheduleLimit      = errors.New("booking: the reschedule limit of the booking's policy is used up")
	ErrRescheduleNotice     = errors.New("booking: less notice than the booking's policy requires")
	ErrPriceDiffers         = errors.New("booking: the new interval has a different price; no money moves in a reschedule")
	ErrWrongVenue           = errors.New("booking: the new court belongs to another venue")
)

// RescheduleInput moves a confirmed booking to another interval and, optionally, another court of the same venue.
// Now is the time of the request: the notice is measured from it to the booking's current start.
type RescheduleInput struct {
	BookingID, ActorID, Reason, NewCourtID string
	NewStart, NewEnd, Now                  time.Time
}

// RescheduleResult says what happened. Changed is false when the booking already had the requested court and interval.
type RescheduleResult struct {
	Booking      Booking
	RescheduleNo int
	Changed      bool
}

// Reschedule moves a confirmed booking (TJ-R3, BR-004, BR-007). It needs the limit and minimum notice stored in the
// booking's own policy snapshot, the same venue and the same price. The old interval is released only if the new one
// is secured: both happen inside a savepoint, so a failure leaves the caller's transaction usable and the booking,
// its occupancy and its history unchanged. Payment and ledger are untouched. A repeat of the request that already
// succeeded changes nothing.
func Reschedule(ctx context.Context, tx pgx.Tx, in RescheduleInput) (RescheduleResult, error) {
	if !database.IsUUID(in.BookingID) || !database.IsUUID(in.ActorID) || !database.IsUUID(in.NewCourtID) ||
		strings.TrimSpace(in.Reason) == "" || !in.NewStart.Before(in.NewEnd) {
		return RescheduleResult{}, ErrInvalidInput
	}
	b, err := LockForUpdate(ctx, tx, in.BookingID)
	if err != nil {
		return RescheduleResult{}, err
	}
	if b.Status != Confirmed {
		return RescheduleResult{}, fmt.Errorf("%w: booking is %s", ErrRescheduleNotAllowed, b.Status)
	}
	var count int
	var raw []byte
	var tzName string
	if err := tx.QueryRow(ctx, `SELECT reschedule_count, policy_snapshot->'cancellation', timezone FROM bookings WHERE id = $1`, b.ID).Scan(&count, &raw, &tzName); err != nil {
		return RescheduleResult{}, err
	}
	if b.CourtID == in.NewCourtID && b.Start.Equal(in.NewStart) && b.End.Equal(in.NewEnd) {
		return RescheduleResult{Booking: b, RescheduleNo: count}, nil
	}
	policy, err := cancellation.ParseSnapshot(raw)
	if err != nil {
		return RescheduleResult{}, err
	}
	if policy == nil || !policy.CanReschedule() {
		return RescheduleResult{}, fmt.Errorf("%w: the booking's policy snapshot has no reschedule values", ErrRescheduleNotAllowed)
	}
	if count >= *policy.RescheduleLimit {
		return RescheduleResult{}, ErrRescheduleLimit
	}
	if b.Start.Sub(in.Now) < time.Duration(*policy.RescheduleNoticeHours)*time.Hour {
		return RescheduleResult{}, ErrRescheduleNotice
	}

	var venue string
	if err := tx.QueryRow(ctx, `SELECT venue_id::text FROM courts WHERE id = $1`, in.NewCourtID).Scan(&venue); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RescheduleResult{}, occupancy.ErrCourtNotBookable // missing or hidden by tenant isolation
		}
		return RescheduleResult{}, err
	}
	if venue != b.VenueID {
		return RescheduleResult{}, ErrWrongVenue
	}
	tz, err := time.LoadLocation(tzName)
	if err != nil {
		return RescheduleResult{}, err
	}
	_, total, currency, err := priceQuote(ctx, tx, b.VenueID, in.NewCourtID, in.NewStart, in.NewEnd, tz)
	if err != nil {
		return RescheduleResult{}, err
	}
	if total != b.TotalMinor || currency != b.Currency {
		return RescheduleResult{}, ErrPriceDiffers
	}

	no := count + 1
	if err := moveInSavepoint(ctx, tx, b, in, no); err != nil {
		return RescheduleResult{}, err
	}
	b.CourtID, b.Start, b.End = in.NewCourtID, in.NewStart, in.NewEnd
	return RescheduleResult{Booking: b, RescheduleNo: no, Changed: true}, nil
}

func moveInSavepoint(ctx context.Context, tx pgx.Tx, b Booking, in RescheduleInput, no int) (err error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = sp.Rollback(ctx)
		}
	}()
	if err = occupancy.Release(ctx, sp, b.ID); err != nil {
		return err
	}
	h, err := occupancy.CreateHold(ctx, sp, occupancy.HoldInput{CourtID: in.NewCourtID, SourceID: b.ID, Start: in.NewStart, End: in.NewEnd, Now: in.Now})
	if err != nil {
		return err
	}
	if err = markExpired(ctx, sp, h.ExpiredSourceIDs, in.Now); err != nil {
		return err
	}
	if _, err = sp.Exec(ctx, `UPDATE court_occupancy SET hold_expires_at = NULL WHERE source_type = 'booking' AND source_id = $1`, b.ID); err != nil {
		return err
	}
	if _, err = sp.Exec(ctx, `
INSERT INTO booking_reschedules (organization_id, booking_id, reschedule_no, from_court_id, from_starts_at, from_ends_at, to_court_id, to_starts_at, to_ends_at, actor_id, reason, at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		b.OrganizationID, b.ID, no, b.CourtID, b.Start.UTC(), b.End.UTC(), in.NewCourtID, in.NewStart.UTC(), in.NewEnd.UTC(), in.ActorID, in.Reason, in.Now); err != nil {
		return err
	}
	if _, err = sp.Exec(ctx, `UPDATE bookings SET court_id = $2, starts_at = $3, ends_at = $4, reschedule_count = $5 WHERE id = $1`,
		b.ID, in.NewCourtID, in.NewStart.UTC(), in.NewEnd.UTC(), no); err != nil {
		return err
	}
	actor := in.ActorID
	if err = event(ctx, sp, b.ID, b.OrganizationID, Confirmed, Confirmed, &actor, "rescheduled: "+in.Reason, in.Now); err != nil {
		return err
	}
	if err = audit.Record(ctx, sp, audit.Event{OrganizationID: b.OrganizationID, ActorID: in.ActorID, Action: audit.BookingResched, TargetType: "booking", TargetID: b.ID,
		Reason: in.Reason, At: in.Now, Detail: map[string]any{"reschedule_no": no, "from_court_id": b.CourtID, "from_starts_at": b.Start.UTC(), "from_ends_at": b.End.UTC(),
			"to_court_id": in.NewCourtID, "to_starts_at": in.NewStart.UTC(), "to_ends_at": in.NewEnd.UTC()}}); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{"booking_id": b.ID, "user_id": b.UserID, "reschedule_no": no, "from_court_id": b.CourtID, "from_starts_at": b.Start.UTC(), "from_ends_at": b.End.UTC(),
		"to_court_id": in.NewCourtID, "to_starts_at": in.NewStart.UTC(), "to_ends_at": in.NewEnd.UTC()})
	if _, err = outbox.Enqueue(ctx, sp, outbox.NewEvent{AggregateType: "booking", AggregateID: b.ID, EventType: "booking.rescheduled",
		Payload: payload, DedupeKey: fmt.Sprintf("booking.rescheduled:%s:%d", b.ID, no)}); err != nil {
		return err
	}
	return sp.Commit(ctx)
}
