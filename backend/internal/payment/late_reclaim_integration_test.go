package payment

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/court"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

func sweepAt(t *testing.T, env *testdb.Env, now time.Time) {
	t.Helper()
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := booking.ExpireDue(context.Background(), tx, now); return err })
}

// assertParked checks the unchanged refund-path outcome of a late slip that cannot be re-claimed.
func assertParked(t *testing.T, env *testdb.Env, r Result, err error, b booking.Booking, in Intent, wantStatus booking.Status) {
	t.Helper()
	if err != nil || r.Outcome != "late_receipt" {
		t.Fatalf("outcome: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != wantStatus {
		t.Fatalf("booking status = %s, want %s", bookingStatus(t, env, b.ID), wantStatus)
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 ||
		count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1 AND kind = 'late_payment' AND status = 'open'", in.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1", b.ID) != 0 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("expected one receipt, one open exception, no event and no occupancy row for the booking")
	}
}

// @T1-AC-137
// @T1-AC-092
func TestPayment_LateSlipSlotFreeConfirms(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "lf", t0)
	late := t0.Add(20 * time.Minute)
	sweepAt(t, env, late)
	if bookingStatus(t, env, b.ID) != booking.Expired {
		t.Fatal("setup: the sweeper should have expired the booking")
	}
	r, err := verify(env, t, testdb.OrgA, in.ID, 60000, late)
	if err != nil || r.Outcome != "confirmed_late" || r.BookingStatus != booking.Confirmed {
		t.Fatalf("late verification: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NULL", b.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatal("expected a confirmed booking with one permanent occupancy row")
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 ||
		count(t, env, "SELECT count(*) FROM ledger_entries WHERE direction = 'debit'") != 1 {
		t.Fatal("expected exactly one balanced receipt")
	}
	if count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1 AND kind = 'late_payment' AND status = 'resolved' AND resolution = 'reclaimed'", in.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1 AND status = 'open'", in.ID) != 0 {
		t.Fatal("the late_payment exception should be resolved as reclaimed")
	}
	if outboxCount(t, env, b.ID, "booking.confirmed") != 1 ||
		count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'booking.confirmed' AND payload->>'late' = 'true'", b.ID) != 1 {
		t.Fatal("expected one booking.confirmed event flagged late")
	}
	if count(t, env, "SELECT count(*) FROM audit_events WHERE target_id = $1 AND detail->>'outcome' = 'confirmed_late'", in.ID) != 1 {
		t.Fatal("expected one audit event with outcome confirmed_late")
	}
	if r, err = verify(env, t, testdb.OrgA, in.ID, 60000, late.Add(time.Minute)); err != nil || r.Outcome != "already_verified" {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 || outboxCount(t, env, b.ID, "booking.confirmed") != 1 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatal("a repeat changed something")
	}
}

// @T1-AC-137
func TestPayment_LateSlipBookingStillAwaitingConfirmsWithoutException(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "la", t0) // no sweep: the expired hold row is still there
	r, err := verify(env, t, testdb.OrgA, in.ID, 60000, t0.Add(20*time.Minute))
	if err != nil || r.Outcome != "confirmed_late" {
		t.Fatalf("late verification: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed ||
		count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1", in.ID) != 0 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NULL", b.ID) != 1 {
		t.Fatal("expected confirmed, no exception, one permanent row")
	}
}

// @T1-AC-137
func TestPayment_LateSlipNotReclaimableKeepsTheRefundPath(t *testing.T) {
	cases := []struct {
		name   string
		policy func() court.VenuePolicy
		setup  func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time)
		at     func(b booking.Booking, late time.Time) time.Time
		want   booking.Status
	}{
		{name: "the interval has begun", at: func(b booking.Booking, _ time.Time) time.Time { return b.Start }, want: booking.Expired,
			setup: func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time) {
				sweepAt(t, env, late)
			}},
		{name: "the booking was cancelled", want: booking.Cancelled,
			setup: func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time) {
				mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
					return booking.TransitionAt(context.Background(), tx, b.ID, booking.Cancelled, nil, "customer", late)
				})
			}},
		{name: "the court is suspended", want: booking.Expired,
			setup: func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time) {
				sweepAt(t, env, late)
				mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
					return court.SetCourtStatus(context.Background(), tx, f.Court.ID, court.StatusSuspended, late)
				})
			}},
		{name: "a blackout covers the slot", want: booking.Expired,
			setup: func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time) {
				sweepAt(t, env, late)
				mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
					_, err := occupancy.ApplyBlackout(context.Background(), tx, occupancy.BlackoutInput{CourtID: f.Court.ID, Start: b.Start, End: b.End, Reason: "resurfacing", Now: late})
					return err
				})
			}},
		{name: "a neighbour's turnover buffer overlaps", want: booking.Expired,
			policy: func() court.VenuePolicy { p := testfixture.DefaultPolicy(); p.BufferMinutes = 15; return p },
			setup: func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time) {
				sweepAt(t, env, late)
				newBooking(t, env, f, "nb", user2, 15, 17, late) // 15:00-17:00 plus 15 minutes of buffer reaches 17:15
			}},
		{name: "operating hours no longer cover the slot", want: booking.Expired,
			setup: func(t *testing.T, env *testdb.Env, f testfixture.Fixture, b booking.Booking, late time.Time) {
				sweepAt(t, env, late)
				mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
					var ws []court.Window
					for d := 0; d <= 6; d++ {
						ws = append(ws, court.Window{Weekday: d, Open: "20:00", Close: "22:00"})
					}
					return court.ReplaceOperatingHours(context.Background(), tx, f.Court.ID, testdb.OrgA, ws, time.Now())
				})
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := testdb.Setup(t)
			pol := testfixture.DefaultPolicy()
			if c.policy != nil {
				pol = c.policy()
			}
			f := testfixture.New(t, env, testdb.OrgA, pol)
			t0 := time.Now()
			b, in := ready(t, env, f, "nr", t0)
			late := t0.Add(20 * time.Minute)
			c.setup(t, env, f, b, late)
			at := late.Add(time.Second)
			if c.at != nil {
				at = c.at(b, late)
			}
			r, err := verify(env, t, testdb.OrgA, in.ID, 60000, at)
			assertParked(t, env, r, err, b, in, c.want)
		})
	}
}

// @T1-AC-137
func TestPayment_LateSlipWrongAmountStillMismatch(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "lm", t0)
	r, err := verify(env, t, testdb.OrgA, in.ID, 59999, t0.Add(20*time.Minute))
	if err != nil || r.Outcome != "amount_mismatch" || bookingStatus(t, env, b.ID) == booking.Confirmed {
		t.Fatalf("%+v %v", r, err)
	}
}

// @T1-AC-262
// @T1-AC-137
func TestPayment_LateSlipParallelVerifyOneConfirmation(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "lp", t0)
	late := t0.Add(20 * time.Minute)
	sweepAt(t, env, late)
	var wg sync.WaitGroup
	outcomes := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := verify(env, t, testdb.OrgA, in.ID, 60000, late)
			if err != nil {
				t.Errorf("verify: %v", err)
				return
			}
			outcomes <- r.Outcome
		}()
	}
	wg.Wait()
	close(outcomes)
	confirmed := 0
	for o := range outcomes {
		if o == "confirmed_late" {
			confirmed++
		} else if o != "already_verified" {
			t.Errorf("unexpected outcome %s", o)
		}
	}
	if confirmed != 1 || outboxCount(t, env, b.ID, "booking.confirmed") != 1 ||
		count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatalf("confirmed=%d", confirmed)
	}
}

// @T1-AC-016
// @T1-AC-137
// The sweeper and a late verification of the same booking run together many times: no deadlock error, and the
// slot being free the booking always ends confirmed with one permanent occupancy row and one event.
func TestPayment_LateSlipRacingTheSweeperNeverDeadlocks(t *testing.T) {
	env := testdb.Setup(t)
	for round := 0; round < 25; round++ {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		t0 := time.Now()
		b := newBooking(t, env, f, fmt.Sprintf("race-%d", round), user1, 17, 19, t0)
		in := newIntent(t, env, b.ID, t0)
		if _, err := submit(t, env, b.ID, slipN(round), t0); err != nil {
			t.Fatal(err)
		}
		late := t0.Add(20 * time.Minute)
		var wg sync.WaitGroup
		var vr Result
		var verr, serr error
		wg.Add(2)
		go func() { defer wg.Done(); vr, verr = verify(env, t, testdb.OrgA, in.ID, 60000, late) }()
		go func() {
			defer wg.Done()
			serr = run(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := booking.ExpireDue(context.Background(), tx, late); return err })
		}()
		wg.Wait()
		if verr != nil || serr != nil {
			t.Fatalf("round %d: verify=%v sweep=%v", round, verr, serr)
		}
		if vr.Outcome != "confirmed_late" || bookingStatus(t, env, b.ID) != booking.Confirmed ||
			count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NULL", b.ID) != 1 ||
			outboxCount(t, env, b.ID, "booking.confirmed") != 1 {
			t.Fatalf("round %d: %+v status=%s", round, vr, bookingStatus(t, env, b.ID))
		}
	}
}
