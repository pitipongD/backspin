package report

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

func tomorrowDate() string { return testfixture.Tomorrow(0).Format("2006-01-02") }

// heldBooking creates a booking and leaves it held.
func heldBooking(t *testing.T, env *testdb.Env, f testfixture.Fixture, key string, day, startH, endH int) booking.Booking {
	t.Helper()
	var b booking.Booking
	mustTenant(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(context.Background(), tx, booking.CreateInput{UserID: user1, CourtID: f.Court.ID, IdempotencyKey: key,
			Start: testfixture.Day(day, startH), End: testfixture.Day(day, endH), Now: time.Now()})
		return
	})
	return b
}

// @T1-AC-137
func TestDay_BookingsByStatusAndBookedValue(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b1, _ := paidBooking(t, env, testdb.OrgA, f, "b1", 6, 7) // 06:00 local is 23:00 UTC the day before
	b2, _ := paidBooking(t, env, testdb.OrgA, f, "b2", 7, 8)
	b3, _ := paidBooking(t, env, testdb.OrgA, f, "b3", 8, 9)
	b4, _ := paidBooking(t, env, testdb.OrgA, f, "b4", 9, 10)
	b5 := heldBooking(t, env, f, "b5", 1, 10, 11)
	heldBooking(t, env, f, "b6", 1, 11, 12)
	heldBooking(t, env, f, "b7", 2, 10, 11) // the day after: not counted
	_ = b1
	setStatus(t, env, b2.ID, "checked_in")
	setStatus(t, env, b2.ID, "completed")
	setStatus(t, env, b3.ID, "no_show")
	setStatus(t, env, b4.ID, "cancelled")
	setStatus(t, env, b5.ID, "expired")

	r, err := day(t, env, testdb.OrgA, f.Venue.ID, tomorrowDate())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"confirmed": 1, "completed": 1, "no_show": 1, "cancelled": 1, "expired": 1, "held": 1}
	for _, s := range booking.Statuses() {
		if r.Bookings.ByStatus[string(s)] != want[string(s)] {
			t.Errorf("status %s = %d, want %d", s, r.Bookings.ByStatus[string(s)], want[string(s)])
		}
	}
	// confirmed + completed + no_show at 300.00 each; cancelled and expired and held do not count.
	if len(r.Bookings.BookedValue) != 1 || r.Bookings.BookedValue[0] != (BookedValue{"THB", 90000}) {
		t.Fatalf("booked value: %+v", r.Bookings.BookedValue)
	}
}

// @T1-AC-137
func TestDay_OpenItemsAreOnlyWhatIsStillOpen(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	other := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishTiers(t, env, testdb.OrgA, f.Venue.ID)
	publishTiers(t, env, testdb.OrgA, other.Venue.ID)
	parkedBooking(t, env, testdb.OrgA, f, "o1", 6, 7, "late_payment")    // open, 300.00
	parkedBooking(t, env, testdb.OrgA, f, "o2", 7, 9, "amount_mismatch") // open, 600.00
	resolved := parkedBooking(t, env, testdb.OrgA, f, "o3", 9, 10, "late_payment")
	if _, err := env.Owner.Exec(context.Background(), `UPDATE payment_exceptions SET status = 'resolved', resolved_at = now(), resolution = 'test' WHERE payment_id = $1`, resolved.ID); err != nil {
		t.Fatal(err)
	}
	parkedBooking(t, env, testdb.OrgA, other, "o4", 6, 7, "late_payment") // another venue: excluded

	b5, _ := paidBooking(t, env, testdb.OrgA, f, "o5", 10, 11) // refund requested: 20% of 300.00
	mustTenant(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := payment.CancelBooking(context.Background(), tx, payment.CancelInput{BookingID: b5.ID, ActorID: staff1, Reason: "x", Initiator: refund.Customer, Now: b5.Start.Add(-2 * time.Hour)})
		return err
	})
	b6, _ := paidBooking(t, env, testdb.OrgA, f, "o6", 11, 12)
	refundedBooking(t, env, testdb.OrgA, b6) // completed: not open

	r, err := day(t, env, testdb.OrgA, f.Venue.ID, "2026-12-24")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Open.Exceptions) != 2 || r.Open.Exceptions[0] != (ExceptionOpen{"amount_mismatch", 1, 60000}) || r.Open.Exceptions[1] != (ExceptionOpen{"late_payment", 1, 30000}) {
		t.Fatalf("exceptions: %+v", r.Open.Exceptions)
	}
	if len(r.Open.Refunds) != 1 || r.Open.Refunds[0] != (RefundOpen{"requested", 1, 6000}) {
		t.Fatalf("refunds: %+v", r.Open.Refunds)
	}
	// Open items do not depend on the requested date.
	r2, err := day(t, env, testdb.OrgA, f.Venue.ID, tomorrowDate())
	if err != nil || len(r2.Open.Exceptions) != 2 || len(r2.Open.Refunds) != 1 {
		t.Fatalf("other date: %+v %v", r2.Open, err)
	}
}

func TestDay_ChangesNothing(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	paidBooking(t, env, testdb.OrgA, f, "n1", 10, 11)
	parkedBooking(t, env, testdb.OrgA, f, "n2", 12, 13, "late_payment")
	tables := []string{"bookings", "booking_events", "ledger_transactions", "ledger_entries", "payment_intents", "payment_exceptions", "refunds", "audit_events", "outbox_events"}
	snapshot := func() []int {
		var out []int
		for _, tb := range tables {
			out = append(out, count(t, env, "SELECT count(*) FROM "+tb))
		}
		return out
	}
	before := snapshot()
	for i := 0; i < 2; i++ {
		if _, err := day(t, env, testdb.OrgA, f.Venue.ID, tomorrowDate()); err != nil {
			t.Fatal(err)
		}
	}
	after := snapshot()
	for i := range tables {
		if before[i] != after[i] {
			t.Errorf("%s changed: %d -> %d", tables[i], before[i], after[i])
		}
	}
}
