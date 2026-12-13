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
	"backspin/backend/internal/testfixture"
)

func noOrphans(t *testing.T, env *testdb.Env) {
	t.Helper()
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		o, err := occupancy.FindOrphans(context.Background(), tx)
		if err != nil || len(o.OccupancyWithoutBooking)+len(o.BlockingBookingWithoutOccupancy) != 0 {
			t.Errorf("orphans: %+v %v", o, err)
		}
		return nil
	})
}

// Troops day flow: book 17:00-19:00, pay by slip, staff verify, the customer arrives and is checked in at the start,
// the booking completes after 19:00. The ledger keeps the receipt and nothing else.
func TestE2E_TroopsCheckInAndComplete(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishWindowPolicy(t, env, f.Venue.ID)
	b := confirmedAt(t, env, f, f.Court.ID, "troops-c1", 3, 17, 19, slipA)

	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start.Add(-10*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if bookingStatus(t, env, b.ID) != booking.CheckedIn {
		t.Fatal("not checked in")
	}
	if _, err := life(t, env, testdb.OrgA, booking.Complete, lin(b, b.End.Add(5*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if bookingStatus(t, env, b.ID) != booking.Completed {
		t.Fatal("not completed")
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		bank, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "bank_received", "THB")
		held, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "booking_funds_held", "THB")
		// Balance is debits minus credits: the bank is debited, the held-funds account credited.
		if bank != b.TotalMinor || held != -b.TotalMinor {
			t.Errorf("ledger: bank=%d held=%d want %d and %d", bank, held, b.TotalMinor, -b.TotalMinor)
		}
		return nil
	})
	noOrphans(t, env)
	if count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1", b.ID) < 5 {
		t.Fatal("event log incomplete")
	}
}

// The customer never arrives: after the window closes staff mark a no-show. The court is bookable again; the money
// stays held because no rule for it exists yet.
func TestE2E_TroopsNoShow(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishWindowPolicy(t, env, f.Venue.ID)
	b := confirmedAt(t, env, f, f.Court.ID, "troops-c2", 3, 17, 19, slipA)

	if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, b.Start.Add(10*time.Minute))); err == nil {
		t.Fatal("a no-show inside the window must be refused")
	}
	if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, b.Start.Add(30*time.Minute))); err != nil {
		t.Fatal(err)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		held, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "booking_funds_held", "THB")
		if held != -b.TotalMinor { // credit balance: the money is still held
			t.Errorf("funds held=%d want %d", held, -b.TotalMinor)
		}
		nb, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "troops-c3",
			Start: testfixture.Day(3, 17), End: testfixture.Day(3, 19), Now: time.Now()})
		if err != nil || nb.Status != booking.Held {
			t.Errorf("slot not bookable after no-show: %+v %v", nb, err)
		}
		return nil
	})
	if count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID) != 0 {
		t.Fatal("a no-show created a refund")
	}
}
