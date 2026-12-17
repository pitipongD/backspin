package payment

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 31: closing a court can cancel the bookings inside it, as the venue, in one transaction.

var closer = testfixture.ID(962)

func closeIn(f testfixture.Fixture, startH, endH int) occupancy.BlackoutInput {
	return occupancy.BlackoutInput{CourtID: f.Court.ID, ActorID: closer, Reason: "resurfacing",
		Start: testfixture.Day(3, startH), End: testfixture.Day(3, endH), Now: time.Now()}
}

func closure(t *testing.T, env *testdb.Env, in occupancy.BlackoutInput) (ClosureResult, error) {
	t.Helper()
	var r ClosureResult
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		r, err = CloseCourtCancellingBookings(context.Background(), tx, in)
		return
	})
	return r, err
}

// heldAt creates a held booking on day 3, the day the closures in these tests cover.
func heldAt(t *testing.T, env *testdb.Env, f testfixture.Fixture, key string, startH, endH int) booking.Booking {
	t.Helper()
	var b booking.Booking
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(context.Background(), tx, booking.CreateInput{UserID: user1, CourtID: f.Court.ID, IdempotencyKey: key,
			Start: testfixture.Day(3, startH), End: testfixture.Day(3, endH), Now: time.Now()})
		return
	})
	return b
}

func blockedBy(t *testing.T, env *testdb.Env, blackoutID string) int {
	return count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_type = 'blackout' AND source_id = $1", blackoutID)
}

func TestClosure_CancelsConfirmedWithFullRefundRequestAndBlocksTheTime(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, cancellation.Tier{MinHoursBefore: 0, RefundPercent: 20})
	b := confirmedAt(t, env, f, f.Court.ID, "k1", 3, 17, 19, slipA)
	r, err := closure(t, env, closeIn(f, 16, 20))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Conflicts) != 1 || len(r.Cancelled) != 1 || len(r.Skipped) != 0 {
		t.Fatalf("%+v", r)
	}
	c := r.Cancelled[0]
	if c.BookingID != b.ID || c.RefundID == "" || c.RefundMinor != 60000 {
		t.Fatalf("cancel: %+v", c)
	}
	status, amount, percent, _, _ := refundRow(t, env, c.RefundID)
	if status != "requested" || amount != 60000 || percent != 100 {
		t.Fatalf("refund %s %d %d", status, amount, percent)
	}
	if got := count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1 AND initiator = 'venue'", b.ID); got != 1 {
		t.Fatalf("venue refunds %d", got)
	}
	if bookingStatus(t, env, b.ID) != booking.Cancelled || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("booking not cancelled or its row kept")
	}
	// The freed hour belongs to the blackout: nobody can hold it during the closure.
	err = run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "late",
			Start: testfixture.Day(3, 17), End: testfixture.Day(3, 18), Now: time.Now()})
		return err
	})
	if err == nil {
		t.Fatal("a booking on the freed time during the closure was accepted")
	}
	var reason string
	_ = env.Owner.QueryRow(context.Background(), `SELECT reason FROM booking_events WHERE booking_id = $1 AND to_status = 'cancelled'`, b.ID).Scan(&reason)
	if reason != "court closed: resurfacing" {
		t.Errorf("cancel reason %q", reason)
	}
}

func TestClosure_HeldBookingIsReleasedWithNoRefund(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b := heldAt(t, env, f, "held", 17, 18)
	r, err := closure(t, env, closeIn(f, 16, 20))
	if err != nil || len(r.Cancelled) != 1 || r.Cancelled[0].RefundID != "" || r.Cancelled[0].RefundMinor != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Cancelled || count(t, env, "SELECT count(*) FROM refunds") != 0 {
		t.Fatal("held booking not released, or a refund was made")
	}
}

func TestClosure_StartedBookingIsSkippedAndReported(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b := confirmedAt(t, env, f, f.Court.ID, "k1", 3, 17, 19, slipA)
	in := closeIn(f, 16, 20)
	in.Now = b.Start.Add(30 * time.Minute) // the booking has started
	r, err := closure(t, env, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Conflicts) != 1 || len(r.Cancelled) != 0 || len(r.Skipped) != 1 || r.Skipped[0].BookingID != b.ID || r.Skipped[0].Reason != "started" {
		t.Fatalf("%+v", r)
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed || count(t, env, "SELECT count(*) FROM refunds") != 0 {
		t.Fatal("a started booking was changed")
	}
	if blockedBy(t, env, r.Blackout.BlackoutID) == 0 {
		t.Fatal("the closure itself was not written")
	}
}

func TestClosure_OtherCourtAndOtherVenueBookingsAreUntouched(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	g := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	publishPolicy(t, env, g.Venue.ID, 100, standardTiers...)
	other := confirmedAt(t, env, g, g.Court.ID, "other", 3, 17, 19, slipA)
	outside := confirmedAt(t, env, f, f.Court.ID, "outside", 3, 12, 13, slipB)
	r, err := closure(t, env, closeIn(f, 16, 20))
	if err != nil || len(r.Conflicts) != 0 || len(r.Cancelled) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if bookingStatus(t, env, other.ID) != booking.Confirmed || bookingStatus(t, env, outside.ID) != booking.Confirmed {
		t.Fatal("a booking outside the closure was cancelled")
	}
}

func TestClosure_MoreThanTheLimitIsRefusedAndWritesNothing(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	old := maxClosureBookings
	maxClosureBookings = 2
	defer func() { maxClosureBookings = old }()
	for i, h := range []int{17, 18, 19} {
		heldAt(t, env, f, "k"+string(rune('a'+i)), h, h+1)
	}
	_, err := closure(t, env, closeIn(f, 16, 21))
	if !errors.Is(err, ErrTooManyConflicts) {
		t.Fatalf("want ErrTooManyConflicts, got %v", err)
	}
	if count(t, env, "SELECT count(*) FROM court_blackouts") != 0 || count(t, env, "SELECT count(*) FROM bookings WHERE status <> 'held'") != 0 {
		t.Fatal("a refused closure wrote something")
	}
}

func TestClosure_FailureOnTheLastBookingRollsEverythingBack(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b1 := confirmedAt(t, env, f, f.Court.ID, "k1", 3, 17, 18, slipA)
	b2 := confirmedAt(t, env, f, f.Court.ID, "k2", 3, 18, 19, slipB)
	last := b1.ID
	if b2.ID > last {
		last = b2.ID
	}
	// The booking handled last has no succeeded payment any more, so its cancel fails after the first one succeeded.
	if _, err := env.Owner.Exec(context.Background(), `ALTER TABLE payment_intents DISABLE TRIGGER USER; UPDATE payment_intents SET status = 'cancelled' WHERE booking_id = '`+last+`'; ALTER TABLE payment_intents ENABLE TRIGGER USER`); err != nil {
		t.Fatal(err)
	}
	_, err := closure(t, env, closeIn(f, 16, 20))
	if err == nil || !strings.Contains(err.Error(), "without a succeeded payment") {
		t.Fatalf("want the refusal of the booking without a payment, got %v", err)
	}
	if count(t, env, "SELECT count(*) FROM court_blackouts") != 0 || count(t, env, "SELECT count(*) FROM refunds") != 0 ||
		count(t, env, "SELECT count(*) FROM bookings WHERE status = 'confirmed'") != 2 || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_type = 'blackout'") != 0 {
		t.Fatal("a failed closure left something behind")
	}
}

func TestClosure_ParallelPlayerCancelMakesOneCancelAndOneRefund(t *testing.T) {
	for round := 0; round < 3; round++ {
		env := testdb.Setup(t)
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
		b := confirmedAt(t, env, f, f.Court.ID, "k1", 3, 17, 19, slipA)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errs[0] = closure(t, env, closeIn(f, 16, 20))
		}()
		go func() {
			defer wg.Done()
			_, errs[1] = cancel(t, env, cancelIn(b, "customer", 48*time.Hour))
		}()
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("round %d: closure %v, player %v", round, errs[0], errs[1])
		}
		if bookingStatus(t, env, b.ID) != booking.Cancelled || count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID) != 1 {
			t.Fatalf("round %d: status %s, refunds %d", round, bookingStatus(t, env, b.ID), count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID))
		}
		if count(t, env, "SELECT count(*) FROM court_blackouts") != 1 {
			t.Fatalf("round %d: the closure was not written", round)
		}
	}
}

func TestClosure_AuditHasBlackoutAndOneCancelEventPerBooking(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	confirmedAt(t, env, f, f.Court.ID, "k1", 3, 17, 18, slipA)
	confirmedAt(t, env, f, f.Court.ID, "k2", 3, 18, 19, slipB)
	r, err := closure(t, env, closeIn(f, 16, 20))
	if err != nil || len(r.Cancelled) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	if count(t, env, "SELECT count(*) FROM audit_events WHERE action = 'court.blackout' AND target_id = $1 AND detail->>'cancel_requested' = 'true'", r.Blackout.BlackoutID) != 1 ||
		count(t, env, "SELECT count(*) FROM audit_events WHERE action = 'booking.cancel' AND actor_id = $1", closer) != 2 {
		t.Fatal("audit events missing or duplicated")
	}
}
