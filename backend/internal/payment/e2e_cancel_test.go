package payment

import (
	"context"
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

// The Troops cancellation flow end to end: book 17:00-19:00, pay by slip, staff verify, the customer cancels 30
// hours before start, the policy snapshot gives a full refund, a different person approves it, staff record the
// transfer, the ledger returns to zero, the slot is free again and no occupancy is orphaned.
func TestE2E_TroopsCancelAndRefund(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, in := confirmed(t, env, f, "troops-1")

	c := cancelIn(b, refund.Customer, 30*time.Hour)
	c.ActorID = staff1 // the person who enters the request
	r, err := cancel(t, env, c)
	if err != nil || r.RefundID == "" || r.Refund.AmountMinor != in.AmountMinor {
		t.Fatalf("cancel: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Cancelled {
		t.Fatal("booking not cancelled")
	}
	if err := approve(t, env, r.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	if err := complete(t, env, r.RefundID, staff2, "KBANK-0001"); err != nil {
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
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 2 {
		t.Fatal("expected one receipt and one refund posting")
	}
	again := newBooking(t, env, f, "troops-2", user2, 17, 19, time.Now())
	if again.Status != booking.Held {
		t.Fatalf("the freed slot could not be booked: %+v", again)
	}
}
