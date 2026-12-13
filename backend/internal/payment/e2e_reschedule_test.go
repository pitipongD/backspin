package payment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/ledger"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

// The Troops reschedule flow end to end (TJ-R3, TJ-AC-9 to 11): book 17:00-19:00 three days ahead, pay by slip,
// staff verify, the customer moves it once to the next day with enough notice, a second move is refused, the old
// slot is bookable again, and cancelling afterwards refunds by the NEW start. The ledger shows the receipt and the
// refund only: the reschedule moved no money.
func TestE2E_TroopsReschedule(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "troops-r1", 3, 17, 19, slipA)

	r, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19))
	if err != nil || !r.Changed || r.RescheduleNo != 1 {
		t.Fatalf("reschedule: %+v %v", r, err)
	}
	if _, err := reschedule(t, env, move(b, f.Court.ID, 5, 17, 19)); !errors.Is(err, booking.ErrRescheduleLimit) {
		t.Fatalf("second reschedule: want ErrRescheduleLimit, got %v", err)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		nb, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "troops-r2",
			Start: testfixture.Day(3, 17), End: testfixture.Day(3, 19), Now: time.Now()})
		if err != nil || nb.Status != booking.Held {
			t.Errorf("the old slot could not be booked by someone else: %+v %v", nb, err)
		}
		return nil
	})

	newStart := testfixture.Day(4, 17)
	var res CancelResult
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		res, err = CancelBooking(context.Background(), tx, CancelInput{BookingID: b.ID, ActorID: staff1, Reason: "cannot play", Initiator: refund.Customer, Now: newStart.Add(-30 * time.Hour)})
		return
	})
	if res.RefundID == "" || res.Refund.Percent != 100 {
		t.Fatalf("cancel: %+v", res)
	}
	if err := approve(t, env, res.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	if err := complete(t, env, res.RefundID, staff2, "KBANK-R-0001"); err != nil {
		t.Fatal(err)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		bank, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "bank_received", "THB")
		held, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "booking_funds_held", "THB")
		if bank != 0 || held != 0 {
			t.Errorf("ledger not back to zero: bank=%d held=%d", bank, held)
		}
		o, err := occupancy.FindOrphans(context.Background(), tx)
		if err != nil || len(o.OccupancyWithoutBooking)+len(o.BlockingBookingWithoutOccupancy) != 0 {
			t.Errorf("orphans: %+v %v", o, err)
		}
		return nil
	})
	if got := count(t, env, "SELECT count(*) FROM ledger_transactions"); got != 2 {
		t.Fatalf("expected one receipt and one refund posting, got %d", got)
	}
}
