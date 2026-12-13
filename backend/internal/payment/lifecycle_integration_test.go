package payment

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

// Test values only: the venue has not stated a check-in window (OD-3).
const (
	windowOpens  = 30 // minutes before the start
	windowCloses = 15 // minutes after the start
)

func publishWindowPolicy(t *testing.T, env *testdb.Env, venue string) cancellation.Policy {
	t.Helper()
	var p cancellation.Policy
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: testdb.OrgA,
			EffectiveFrom: time.Now().Add(-time.Hour), CustomerTiers: standardTiers, VenueCancelRefundPercent: 100,
			CheckInOpensMinutes: intp(windowOpens), CheckInClosesMinutes: intp(windowCloses)})
		return
	})
	return p
}

// slipN gives each booking in a test its own slip hash (a slip hash can be used once).
func slipN(i int) string { return fmt.Sprintf("%064x", i+1000) }

type lifeFn func(context.Context, pgx.Tx, booking.LifecycleInput) (booking.LifecycleResult, error)

func life(t *testing.T, env *testdb.Env, org string, fn lifeFn, in booking.LifecycleInput) (booking.LifecycleResult, error) {
	t.Helper()
	var r booking.LifecycleResult
	err := run(t, env, org, func(tx pgx.Tx) (err error) { r, err = fn(context.Background(), tx, in); return })
	return r, err
}

func lin(b booking.Booking, now time.Time) booking.LifecycleInput {
	return booking.LifecycleInput{BookingID: b.ID, ActorID: staff1, Reason: "front desk", Now: now}
}

func events(t *testing.T, env *testdb.Env, id, to string) int {
	t.Helper()
	return count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = $2", id, to)
}

func outboxCount(t *testing.T, env *testdb.Env, id, typ string) int {
	t.Helper()
	return count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = $2", id, typ)
}

func windowBooking(t *testing.T, env *testdb.Env, key string) (testfixture.Fixture, booking.Booking) {
	t.Helper()
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishWindowPolicy(t, env, f.Venue.ID)
	return f, confirmedAt(t, env, f, f.Court.ID, key, 3, 17, 19, slipA)
}

// @T1-AC-096 (the window part; the unauthorized-actor part waits for identity, DR-04)
func TestCheckIn_WindowEdges(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c1")
	open := b.Start.Add(-windowOpens * time.Minute)
	closeAt := b.Start.Add(windowCloses * time.Minute)
	for name, at := range map[string]time.Time{"one second before open": open.Add(-time.Second), "one second after close": closeAt.Add(time.Second)} {
		if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, at)); !errors.Is(err, booking.ErrOutsideCheckInWindow) {
			t.Errorf("%s: want ErrOutsideCheckInWindow, got %v", name, err)
		}
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed {
		t.Fatal("a refused check-in changed the booking")
	}
	if r, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, closeAt)); err != nil || !r.Changed || r.Booking.Status != booking.CheckedIn {
		t.Fatalf("check-in exactly at close must be allowed: %+v %v", r, err)
	}
	if events(t, env, b.ID, "checked_in") != 1 || outboxCount(t, env, b.ID, "booking.checked_in") != 1 {
		t.Fatal("event or outbox row missing")
	}
	if n, _ := occupied(t, env, b.ID); n != 1 {
		t.Fatal("a checked-in booking must still hold the court")
	}
}

func TestCheckIn_OpensAtBoundary(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c2")
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start.Add(-windowOpens*time.Minute))); err != nil {
		t.Fatalf("check-in exactly at open must be allowed: %v", err)
	}
}

func TestCheckIn_RepeatIsNoOp(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c3")
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); err != nil {
		t.Fatal(err)
	}
	r, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start.Add(time.Minute)))
	if err != nil || r.Changed || r.Booking.Status != booking.CheckedIn {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	if events(t, env, b.ID, "checked_in") != 1 || outboxCount(t, env, b.ID, "booking.checked_in") != 1 {
		t.Fatal("repeat wrote a second event")
	}
}

func TestCheckIn_ParallelOneTransition(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c4")
	var wg sync.WaitGroup
	changed := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start))
			if err != nil {
				t.Errorf("check-in: %v", err)
				return
			}
			changed <- r.Changed
		}()
	}
	wg.Wait()
	close(changed)
	n := 0
	for c := range changed {
		if c {
			n++
		}
	}
	if n != 1 || events(t, env, b.ID, "checked_in") != 1 || outboxCount(t, env, b.ID, "booking.checked_in") != 1 {
		t.Fatalf("changed=%d events=%d", n, events(t, env, b.ID, "checked_in"))
	}
}

func TestCheckIn_RacingCancelOneWins(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishWindowPolicy(t, env, f.Venue.ID)
	for round := 0; round < 6; round++ {
		b := confirmedAt(t, env, f, f.Court.ID, fmt.Sprintf("race%d", round), 1+round, 17, 19, slipN(round))
		var wg sync.WaitGroup
		var ciErr, cnErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, ciErr = life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start))
		}()
		go func() {
			defer wg.Done()
			_, cnErr = cancel(t, env, cancelIn(b, refund.Customer, 48*time.Hour))
		}()
		wg.Wait()
		final := bookingStatus(t, env, b.ID)
		refunds := count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID)
		switch {
		case ciErr == nil && cnErr != nil && final == booking.CheckedIn && refunds == 0 && errors.Is(cnErr, booking.ErrInvalidTransition):
		case cnErr == nil && ciErr != nil && final == booking.Cancelled && refunds == 1 && errors.Is(ciErr, booking.ErrInvalidTransition):
		default:
			t.Fatalf("round %d: check-in err=%v cancel err=%v final=%s refunds=%d", round, ciErr, cnErr, final, refunds)
		}
	}
}

func TestCheckIn_NotConfiguredRefused(t *testing.T) {
	cases := map[string]func(t *testing.T, env *testdb.Env, venue string){
		"no policy":               func(*testing.T, *testdb.Env, string) {},
		"policy without a window": func(t *testing.T, env *testdb.Env, venue string) { publishPolicy(t, env, venue, 100, standardTiers...) },
		"reschedule-only policy":  func(t *testing.T, env *testdb.Env, venue string) { publishReschedulePolicy(t, env, venue, 1, 24) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			env := testdb.Setup(t)
			f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
			setup(t, env, f.Venue.ID)
			b := confirmedAt(t, env, f, f.Court.ID, "c5", 3, 17, 19, slipA)
			if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); !errors.Is(err, booking.ErrCheckInNotConfigured) {
				t.Errorf("check-in: want ErrCheckInNotConfigured, got %v", err)
			}
			if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, b.Start.Add(time.Hour))); !errors.Is(err, booking.ErrCheckInNotConfigured) {
				t.Errorf("no-show: want ErrCheckInNotConfigured, got %v", err)
			}
		})
	}
}

func TestLifecycle_UsesSnapshotNotLivePolicy(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...) // v1: no window
	b := confirmedAt(t, env, f, f.Court.ID, "c6", 3, 17, 19, slipA)
	publishWindowPolicy(t, env, f.Venue.ID) // v2 has a window, but the booking holds v1
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); !errors.Is(err, booking.ErrCheckInNotConfigured) {
		t.Fatalf("want ErrCheckInNotConfigured from the snapshot, got %v", err)
	}
}

func TestCheckIn_WrongStatusRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishWindowPolicy(t, env, f.Venue.ID)
	held := newBooking(t, env, f, "c7", user1, 17, 19, time.Now())
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(held, held.Start)); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Errorf("held: want ErrInvalidTransition, got %v", err)
	}
	cancelled := confirmedAt(t, env, f, f.Court.ID, "c7b", 4, 17, 19, slipB)
	if _, err := cancel(t, env, cancelIn(cancelled, refund.Customer, 48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(cancelled, cancelled.Start)); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Errorf("cancelled: want ErrInvalidTransition, got %v", err)
	}
}

func TestComplete_NeedsCheckInAndEnd(t *testing.T) {
	env := testdb.Setup(t)
	f, b := windowBooking(t, env, "c8")
	if _, err := life(t, env, testdb.OrgA, booking.Complete, lin(b, b.End)); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Fatalf("from confirmed: want ErrInvalidTransition, got %v", err)
	}
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); err != nil {
		t.Fatal(err)
	}
	if _, err := life(t, env, testdb.OrgA, booking.Complete, lin(b, b.End.Add(-time.Second))); !errors.Is(err, booking.ErrNotYetEnded) {
		t.Fatalf("before the end: want ErrNotYetEnded, got %v", err)
	}
	if n, _ := occupied(t, env, b.ID); n != 1 {
		t.Fatal("court released before completion")
	}
	r, err := life(t, env, testdb.OrgA, booking.Complete, lin(b, b.End))
	if err != nil || !r.Changed || r.Booking.Status != booking.Completed {
		t.Fatalf("complete at the end: %+v %v", r, err)
	}
	if n, _ := occupied(t, env, b.ID); n != 0 {
		t.Fatal("court not released on completion")
	}
	if r, err := life(t, env, testdb.OrgA, booking.Complete, lin(b, b.End.Add(time.Hour))); err != nil || r.Changed {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	if events(t, env, b.ID, "completed") != 1 || outboxCount(t, env, b.ID, "booking.completed") != 1 {
		t.Fatal("event or outbox row wrong")
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		o, err := occupancy.FindOrphans(context.Background(), tx)
		if err != nil || len(o.OccupancyWithoutBooking)+len(o.BlockingBookingWithoutOccupancy) != 0 {
			t.Errorf("orphans: %+v %v", o, err)
		}
		return nil
	})
	_ = f
}

// @T1-AC-096 (the window part; the unauthorized-actor part waits for identity, DR-04)
func TestNoShow_NeedsClosedWindow(t *testing.T) {
	env := testdb.Setup(t)
	f, b := windowBooking(t, env, "c9")
	closeAt := b.Start.Add(windowCloses * time.Minute)
	if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, closeAt)); !errors.Is(err, booking.ErrWindowStillOpen) {
		t.Fatalf("exactly at close: want ErrWindowStillOpen, got %v", err)
	}
	ledgerBefore := count(t, env, "SELECT count(*) FROM ledger_transactions")
	r, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, closeAt.Add(time.Second)))
	if err != nil || !r.Changed || r.Booking.Status != booking.NoShow {
		t.Fatalf("no-show one second after close: %+v %v", r, err)
	}
	if n, _ := occupied(t, env, b.ID); n != 0 {
		t.Fatal("court not released")
	}
	if count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID) != 0 || count(t, env, "SELECT count(*) FROM ledger_transactions") != ledgerBefore {
		t.Fatal("a no-show must create no refund and no ledger entry")
	}
	if r, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, closeAt.Add(time.Hour))); err != nil || r.Changed {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	if events(t, env, b.ID, "no_show") != 1 || outboxCount(t, env, b.ID, "booking.no_show") != 1 {
		t.Fatal("event or outbox row wrong")
	}
	// The slot is bookable again.
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		nb, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "c9-next",
			Start: testfixture.Day(3, 17), End: testfixture.Day(3, 19), Now: time.Now()})
		if err != nil || nb.Status != booking.Held {
			t.Errorf("slot not bookable after no-show: %+v %v", nb, err)
		}
		return nil
	})
}

func TestNoShow_RefusedForCheckedInAndThenCheckInRefused(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c10")
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); err != nil {
		t.Fatal(err)
	}
	if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, b.Start.Add(time.Hour))); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Fatalf("no-show of a checked-in booking: want ErrInvalidTransition, got %v", err)
	}
	_, b2 := func() (struct{}, booking.Booking) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		publishWindowPolicy(t, env, f.Venue.ID)
		return struct{}{}, confirmedAt(t, env, f, f.Court.ID, "c10b", 3, 17, 19, slipB)
	}()
	if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b2, b2.Start.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b2, b2.Start)); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Fatalf("check-in after no-show: want ErrInvalidTransition, got %v", err)
	}
	if bookingStatus(t, env, b2.ID) != booking.NoShow {
		t.Fatal("status changed")
	}
}

func TestCancel_CheckedInRefused(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c11")
	if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); err != nil {
		t.Fatal(err)
	}
	if _, err := cancel(t, env, cancelIn(b, refund.Customer, time.Hour)); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Fatalf("want ErrInvalidTransition, got %v", err)
	}
	if count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID) != 0 || bookingStatus(t, env, b.ID) != booking.CheckedIn {
		t.Fatal("a refused cancel changed something")
	}
}

func TestLifecycle_CrossTenantFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c12")
	for name, fn := range map[string]lifeFn{"check-in": booking.CheckIn, "complete": booking.Complete, "no-show": booking.MarkNoShow} {
		if _, err := life(t, env, testdb.OrgB, fn, lin(b, b.Start.Add(time.Hour))); !errors.Is(err, booking.ErrNotFound) {
			t.Errorf("%s: want ErrNotFound, got %v", name, err)
		}
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed {
		t.Fatal("booking changed by another tenant")
	}
}

func TestLifecycle_InputsValidated(t *testing.T) {
	env := testdb.Setup(t)
	_, b := windowBooking(t, env, "c13")
	good := lin(b, b.Start)
	for name, mod := range map[string]func(in *booking.LifecycleInput){
		"booking not uuid": func(in *booking.LifecycleInput) { in.BookingID = "x" },
		"actor not uuid":   func(in *booking.LifecycleInput) { in.ActorID = "x" },
	} {
		for fname, fn := range map[string]lifeFn{"check-in": booking.CheckIn, "complete": booking.Complete, "no-show": booking.MarkNoShow} {
			in := good
			mod(&in)
			if _, err := life(t, env, testdb.OrgA, fn, in); !errors.Is(err, booking.ErrInvalidInput) {
				t.Errorf("%s/%s: want ErrInvalidInput, got %v", fname, name, err)
			}
		}
	}
	blank := good
	blank.Reason = "  "
	if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, blank); !errors.Is(err, booking.ErrInvalidInput) {
		t.Errorf("no-show without a reason: want ErrInvalidInput, got %v", err)
	}
}
